package tui

import (
	"context"
	"image"
	"slices"
	"sync"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"whatsli/internal/book"
	"whatsli/internal/store"
)

const (
	fps      = 10 // video dan stiker bergerak
	sharpFPS = 15 // video dengan Sixel
)

// player adalah foto yang diperbesar, atau stiker, video, dan suara yang sedang diputar. Cuma satu sekaligus.
type player struct {
	*pic // tempatnya di layar
	id   string
	note string
	live bool         // video yang ditulis langsung ke terminal oleh paint
	img  *image.NRGBA // gambar terakhir
	stop context.CancelFunc
	out  chan playMsg // ditutup setelah semua prosesnya berhenti
}

type playMsg struct {
	p    *player
	img  *image.NRGBA
	note string
	err  error
	over bool
}

func opens(kind string) bool {
	return kind == "image" || kind == "sticker" || kind == "video" || kind == "audio"
}

// toggle memperbesar atau memutar file di satu pesan, atau menutupnya kalau sedang terbuka.
func (m *model) toggle(x store.Message) tea.Cmd {
	old := m.player
	m.stopPlayer()
	if old != nil && old.id == x.ID {
		m.layout(m.anchor(m.top))
		return nil
	}
	info, err := m.Media(x.Chat, x.ID)
	m.fail(err)
	small, show := m.pics[x.ID], &pic{Media: info, kind: x.Kind}
	switch {
	case x.Kind == "audio":
	case small != nil && (m.isStory() || x.Kind == "sticker"): // sudah sebesar mungkin
		show.cols, show.rows, show.shot = small.cols, small.rows, small.shot
	default:
		show.cols, show.rows = m.fitBox(info, x.Kind, min(m.paneW()-4, 100), max(m.bodyH()*3/4, 1))
	}
	w, h := m.pixels(show.cols, show.rows)
	ctx, cancel := context.WithCancel(context.Background())
	p := &player{pic: show, id: x.ID, live: x.Kind == "video" && m.protocol == tea.ImageProtocolSixel, note: "mengunduh…", stop: cancel, out: make(chan playMsg)}
	m.player = p
	at := slices.IndexFunc(m.msgs, func(x store.Message) bool { return x.ID == p.id })
	first, _ := m.span(at)
	seen := first >= m.top && first < m.top+m.bodyH()
	m.layout(m.anchor(m.top))
	if seen && !m.isStory() {
		m.see(at)
	}
	go m.play(ctx, p, x, w, h)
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
func (m *model) play(ctx context.Context, p *player, x store.Message, w, h int) {
	defer close(p.out)
	send := func(r playMsg) {
		r.p = p
		select {
		case p.out <- r:
		case <-ctx.Done():
		}
	}
	path, err := m.Fetch(ctx, x.Chat, x.ID, true)
	if err != nil {
		send(playMsg{err: err})
		return
	}
	if x.Kind == "audio" {
		send(playMsg{note: "diputar, klik untuk berhenti"})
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
	err = m.frames(ctx, path, rate, w, h, func(img *image.NRGBA) { send(playMsg{img: img}) })
	send(playMsg{err: err, over: true})
}

func (m *model) played(r playMsg) tea.Cmd {
	p := r.p
	if p != m.player { // sudah ditutup atau diganti
		return nil
	}
	if small := m.pics[p.id]; r.err == nil && small != nil && small.state == lost {
		small.state = waiting // HP barusan mengunggahnya lagi
	}
	if r.img != nil {
		p.img = r.img
		p.shot = shot{}
		if w, h := m.pixels(p.cols, p.rows); !p.live {
			p.shot = develop(p.img, p.rows, w, h, m.textual())
		}
	}
	if r.over && r.err == nil && p.kind == "image" && p.img != nil {
		return nil // tetap besar sampai diklik lagi
	}
	if r.err != nil || r.over {
		if small := m.pics[p.id]; r.err != nil && small != nil && (small.state == waiting || m.isStory()) {
			small.state = lost
		}
		m.stopPlayer()
		m.fail(r.err)
		m.layout(m.anchor(m.top))
		if r.err == nil && m.playing() {
			return m.turnStory(1)
		}
		return nil
	}
	if r.note != p.note {
		p.note = r.note
		m.layout(m.anchor(m.top))
	}
	return tea.Batch(m.paint(), p.next)
}

// place adalah tempat video yang sedang jalan di layar, dan baris pertama gambarnya, yang bisa ada di atas layar.
func (m *model) place() (r image.Rectangle, top int) {
	p := m.player
	if p == nil || !p.live || p.img == nil || m.popup != nil || !m.paneShown() {
		return r, 0
	}
	at := slices.IndexFunc(m.lines, func(l line) bool { return l.pic == p.pic })
	if at < 0 {
		return r, 0
	}
	x := m.paneX() + 1 + m.lines[at].pad
	top = m.sy(1) + at - m.top
	return image.Rect(x, top, x+p.cols, top+p.rows).Intersect(m.bodyBox()), top
}

// bodyBox adalah tempat isi chat di layar. Gambar tidak boleh keluar dari sini.
func (m *model) bodyBox() image.Rectangle {
	return image.Rect(m.paneX()+1, m.sy(1), m.paneX()+m.paneW(), m.sy(1)+m.bodyH())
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

// pictures adalah semua gambar di layar. Yang tertutup menu dilewati, karena gambar selalu menutupi teks.
func (m *model) pictures() (out []tea.Image) {
	if m.textual() {
		return nil
	}
	menu := image.Rectangle{}
	if p := m.popup; p != nil {
		menu = image.Rect(p.x, p.y, p.x+p.width(), p.y+len(p.items)+2)
	}
	add := func(img image.Image, x, y, cols, rows int) {
		if !image.Rect(x, y, x+cols, y+rows).Overlaps(menu) {
			out = append(out, tea.Image{Image: img, X: x, Y: y, Width: cols, Height: rows, Fit: tea.FitStretch})
		}
	}
	if m.showFaces() && m.listW() > 12 {
		for i := range m.listN() {
			if at := m.listTop + i; at < len(m.rows) && m.rows[at].face != "" && m.rowAt(i)+1 < m.h-1 {
				add(m.tile(m.rows[at]), m.listX()+1, m.sy(m.rowAt(i)), faceCols, faceRows)
			}
		}
	}
	strip := func(p *pic, row, pad, y int) {
		if p != nil && row < len(p.strips) {
			add(p.strips[row], m.paneX()+1+pad, m.sy(y), p.cols, 1)
		}
	}
	switch {
	case m.paneShown():
		for y := range m.bodyH() {
			if at := m.top + y; at < len(m.lines) {
				strip(m.lines[at].pic, m.lines[at].row, m.lines[at].pad, y+1)
			}
		}
	case m.focus != onList || m.wide():
		if a := m.about; a != nil && !m.searching {
			for y := 1; y < m.h-1 && a.top+y-1 < len(a.rows); y++ {
				strip(a.rows[a.top+y-1].pic, a.rows[a.top+y-1].row, 0, y)
			}
		}
	}
	return out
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
