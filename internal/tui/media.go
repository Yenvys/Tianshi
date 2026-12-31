package tui

import (
	"context"
	"fmt"
	"image"
	"slices"
	"strings"
	"sync"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"whatsli/internal/book"
	"whatsli/internal/store"
)

const (
	picX     = 6  // gambar sejajar dengan nama pengirim
	fps      = 10 // video dan stiker bergerak
	sharpFPS = 15 // video dengan Sixel
)

// player adalah foto, video, atau suara yang sedang dibuka. Cuma satu sekaligus, supaya hemat RAM.
type player struct {
	id         string
	box        box
	note       string
	text       bool // digambar sebagai blok warna
	live       bool // video yang sedang jalan, ditulis langsung ke terminal oleh paint
	img        *image.NRGBA
	cols, rows int // ukuran img di layar
	stop       context.CancelFunc
	out        chan playMsg // ditutup setelah semua prosesnya berhenti
}

type playMsg struct {
	p    *player
	img  *image.NRGBA
	note string
	err  error
	over bool
}

// box adalah ruang untuk gambar, dalam kotak huruf dan dalam piksel.
type box struct{ cols, rows, w, h int }

func opens(kind string) bool {
	return kind == "image" || kind == "sticker" || kind == "video" || kind == "audio"
}

// toggle membuka file di satu pesan, atau menutupnya kalau sedang terbuka.
func (m *model) toggle(x store.Message) tea.Cmd {
	old := m.player
	m.stopPlayer()
	if old != nil && old.id == x.ID {
		m.layout(m.anchor(m.top))
		return nil
	}
	b := box{cols: min(m.paneW()-2-picX, 100), rows: m.bodyH() * 3 / 4}
	if x.Kind == "sticker" {
		b.cols, b.rows = min(b.cols, 24), min(b.rows, 12)
	}
	b.cols, b.rows = max(b.cols, 1), max(b.rows, 1)
	live := x.Kind == "video" && m.protocol == tea.ImageProtocolSixel
	text := m.protocol == tea.ImageProtocolHalfBlocks || x.Kind == "video" && !live
	b.w, b.h = b.cols*m.cellW, b.rows*m.cellH
	if text { // blok warna cuma punya dua titik per huruf
		b.w, b.h = b.cols, b.rows*2
	}
	ctx, cancel := context.WithCancel(context.Background())
	p := &player{id: x.ID, box: b, text: text, live: live, note: "mengunduh…", stop: cancel, out: make(chan playMsg)}
	m.player = p
	m.grow()
	go m.play(ctx, p, x)
	return p.next
}

func (m *model) stopPlayer() {
	if m.player != nil {
		m.player.stop()
		m.player = nil
	}
}

func (p *player) next() tea.Msg {
	if msg, ok := <-p.out; ok {
		return msg
	}
	return nil
}

// play jalan di belakang layar sampai filenya habis atau ctx selesai.
func (m *model) play(ctx context.Context, p *player, x store.Message) {
	defer close(p.out)
	send := func(r playMsg) {
		r.p = p
		select {
		case p.out <- r:
		case <-ctx.Done():
		}
	}
	path, err := m.Fetch(ctx, x.Chat, x.ID)
	if err != nil {
		send(playMsg{err: err})
		return
	}
	if x.Kind == "audio" {
		send(playMsg{note: "▶ diputar, klik untuk berhenti"})
		send(playMsg{err: m.sound(ctx, path), over: true})
		return
	}
	var wg sync.WaitGroup
	defer wg.Wait()
	rate := 0
	if x.Kind != "image" {
		rate = fps
	}
	if p.live { // cuma dibaca di sini, sebelum gambar pertama dikirim
		rate = sharpFPS
	}
	if x.Kind == "video" {
		wg.Go(func() { m.sound(ctx, path) }) // gagal berarti videonya memang tanpa suara
	}
	err = m.frames(ctx, path, rate, p.box.w, p.box.h, func(img *image.NRGBA) { send(playMsg{img: img}) })
	send(playMsg{err: err, over: true})
}

func (m *model) played(r playMsg) tea.Cmd {
	p := r.p
	if p != m.player { // sudah ditutup atau diganti
		return nil
	}
	first := p.img == nil && r.img != nil
	if r.img != nil {
		p.img = r.img
		size, b := p.img.Bounds(), p.box
		p.cols, p.rows = (size.Dx()*b.cols+b.w-1)/b.w, (size.Dy()*b.rows+b.h-1)/b.h
	}
	if r.err != nil || r.over && p.img == nil {
		m.stopPlayer()
		m.fail(r.err)
		m.layout(m.anchor(m.top))
		return nil
	}
	if first || r.note != p.note {
		p.note = r.note
		m.grow()
	} else if p.text && r.img != nil {
		if at := slices.IndexFunc(m.lines, func(l line) bool { return l.pic }); at >= 0 {
			for i, l := range p.slot() {
				m.lines[at+i].text = l.text
			}
		}
	}
	if r.over {
		p.live, m.painted = false, image.Rectangle{} // gambar terakhirnya diteruskan oleh pictures di tempat yang sama
		return nil
	}
	return tea.Batch(m.paint(), p.next)
}

// place adalah tempat video yang sedang jalan di layar, dan baris pertama gambarnya, yang bisa ada di atas layar.
func (m *model) place() (r image.Rectangle, top int) {
	p := m.player
	if p == nil || !p.live || p.img == nil || m.popup != nil || !m.paneShown() {
		return r, 0
	}
	x := m.paneX() + 1 + picX
	top = 1 + slices.IndexFunc(m.lines, func(l line) bool { return l.pic }) - m.top
	return image.Rect(x, top, x+p.cols, top+p.rows).Intersect(image.Rect(0, 1, m.w, 1+m.bodyH())), top
}

// paint menulis satu gambar video langsung ke terminal. tea.Image menghapus dan menghitung ulang semuanya
// tiap gambar, yang untuk video menghabiskan lebih dari satu inti CPU.
func (m *model) paint() tea.Cmd {
	r, top := m.place()
	if r.Empty() {
		return nil
	}
	m.painted = r
	part := m.player.img.SubImage(image.Rect(0, (r.Min.Y-top)*m.cellH, r.Dx()*m.cellW, (r.Max.Y-top)*m.cellH)).(*image.NRGBA)
	return tea.Raw(ansi.SaveCursor + ansi.CursorPosition(r.Min.X+1, r.Min.Y+1) + sixel(part) + ansi.RestoreCursor)
}

// wipe membersihkan sisa video dari layar kalau tempatnya berubah, karena Bubble Tea tidak tahu ada gambar di sana.
func (m *model) wipe() tea.Cmd {
	if r, _ := m.place(); m.painted.Empty() || r == m.painted {
		return nil
	}
	m.painted = image.Rectangle{}
	return tea.ClearScreen
}

// grow menyusun ulang baris, lalu menggulir supaya file yang baru dibuka tetap kelihatan.
func (m *model) grow() {
	at := slices.IndexFunc(m.msgs, func(x store.Message) bool { return x.ID == m.player.id })
	first, _ := m.span(at)
	seen := first >= m.top && first < m.top+m.bodyH()
	m.layout(m.anchor(m.top))
	if seen {
		m.see(at)
	}
}

// slot adalah baris kosong di bawah pesan, tempat gambarnya ditaruh.
func (p *player) slot() (out []line) {
	if p.note != "" {
		out = append(out, line{pad: picX, text: strings.Repeat(" ", picX) + faint.Render(p.note)})
	}
	if p.img == nil {
		return out
	}
	for y := range p.rows {
		l := line{pad: picX, pic: true}
		if p.text {
			l.text = strings.Repeat(" ", picX) + blocks(p.img, y*2)
		}
		out = append(out, l)
	}
	return out
}

// blocks menggambar dua baris piksel mulai dari y sebagai satu baris huruf.
func blocks(img *image.NRGBA, y int) string {
	var s strings.Builder
	for x := range img.Rect.Dx() {
		c := img.NRGBAAt(x, y)
		fmt.Fprintf(&s, "\x1b[38;2;%d;%d;%d", c.R, c.G, c.B)
		if y+1 < img.Rect.Dy() {
			c = img.NRGBAAt(x, y+1)
			fmt.Fprintf(&s, ";48;2;%d;%d;%d", c.R, c.G, c.B)
		}
		s.WriteString("m▀")
	}
	return s.String() + "\x1b[0m"
}

func (m *model) pictures() []tea.Image {
	p := m.player
	if p == nil || p.img == nil || p.text || p.live || m.popup != nil || !m.paneShown() { // gambar selalu menutupi teks, termasuk menu
		return nil
	}
	at := slices.IndexFunc(m.lines, func(l line) bool { return l.pic })
	if at < 0 {
		return nil
	}
	clip := image.Rect(m.paneX()+1, 1, m.w, 1+m.bodyH())
	return []tea.Image{{Image: p.img, X: m.paneX() + 1 + picX, Y: 1 + at - m.top, Width: p.cols, Height: p.rows, Clip: &clip}}
}

func (m *model) save(x store.Message) tea.Cmd {
	m.notice = "Menyimpan…"
	return func() tea.Msg {
		path, err := m.SaveFile(x.Chat, x.ID)
		return doneMsg{err: err, note: "Disimpan di " + path}
	}
}

// notify memberi tahu pesan baru lewat Windows, cuma kalau jendela whatsli sedang tidak dilihat.
func (m *model) notify(x store.Message) {
	if !m.blurred {
		return
	}
	m.reload() // pengirimnya bisa saja baru, namanya belum termuat
	title, body := m.book.Name(x.Chat), book.Body(x)
	if who := m.book.Sender(x); who != title {
		body = who + ": " + body
	}
	m.Notify(title, body)
}
