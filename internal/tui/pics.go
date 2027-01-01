package tui

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"math"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/Yenvys/tianshi/internal/store"
)

const (
	maxLoads = 2        // unduhan sekaligus. Tiap video dan foto juga menjalankan satu ffmpeg
	maxAuto  = 16 << 20 // yang lebih besar dari ini cuma diunduh kalau diklik
)

// shot adalah gambar yang siap ditampilkan, satu potong untuk tiap baris huruf. Dipotong supaya menggulir tidak
// menghitung ulang: menulis satu foto Sixel butuh puluhan milidetik, dan Bubble Tea menyimpan hasilnya per potong.
type shot struct {
	strips []image.Image
	text   []string // blok warna, untuk terminal tanpa dukungan gambar
}

// pic adalah foto, stiker, atau video yang langsung tampil di pesannya. rows 0 berarti tidak ada gambarnya.
type pic struct {
	store.Media
	shot
	kind       string
	cols, rows int
	state      picState
}

type picState int

const (
	waiting picState = iota // masih buram
	loading                 // masih buram, filenya sedang diambil
	sharp
	lost // filenya tidak bisa diambil
)

type picMsg struct {
	p    *pic
	shot shot
	cols int
	rows int
	err  error
}

func (p *pic) empty() bool { return len(p.strips) == 0 && len(p.text) == 0 }

// auto: boleh diunduh tanpa diklik.
func (p *pic) auto() bool { return p.rows > 0 && p.Size <= maxAuto }

// textual: terminalnya tidak bisa menampilkan gambar, jadi dipakai blok warna.
func (m *model) textual() bool { return m.protocol == tea.ImageProtocolHalfBlocks }

// fitBox adalah ukuran gambar dalam huruf, sebesar mungkin di dalam cols x rows.
func (m *model) fitBox(p store.Media, kind string, cols, rows int) (int, int) {
	w, h := float64(p.W), float64(p.H)
	if w <= 0 || h <= 0 {
		if w, h = 4, 3; kind == "sticker" {
			w, h = 1, 1
		}
	}
	cw, ch := float64(m.cellW), float64(m.cellH)
	scale := min(float64(cols)*cw/w, float64(rows)*ch/h)
	return min(max(int(math.Round(w*scale/cw)), 1), max(cols, 1)), min(max(int(math.Round(h*scale/ch)), 1), max(rows, 1))
}

// pixels adalah ukuran gambar untuk kotak itu. Blok warna cuma punya dua titik per huruf.
func (m *model) pixels(cols, rows int) (w, h int) {
	if m.textual() {
		return cols, rows * 2
	}
	return cols * m.cellW, rows * m.cellH
}

// picFor mengembalikan gambar untuk satu pesan, atau nil kalau pesannya tidak punya file yang bisa dibuka.
func (m *model) picFor(x store.Message, cols, rows int) *pic {
	if !opens(x.Kind) || x.Revoked {
		return nil
	}
	p := m.pics[x.ID]
	if p == nil {
		info, err := m.Media(x.Chat, x.ID)
		m.fail(err)
		info.Thumb = nil // diambil lagi saat perlu, supaya tidak menumpuk
		p = &pic{Media: info, kind: x.Kind}
		m.pics[x.ID] = p
	}
	if x.Kind == "audio" {
		return p
	}
	if m.Lite {
		p.cols, p.rows, p.shot = 0, 0, shot{}
		return p
	}
	if x.Kind == "sticker" {
		cols, rows = min(cols, 16), min(rows, 8)
	} else if p.Round {
		cols, rows = min(cols, 20), min(rows, 10)
	}
	if p.Round {
		p.W, p.H = 1, 1
	}
	if cols, rows = m.fitBox(p.Media, x.Kind, cols, rows); cols != p.cols || rows != p.rows {
		p.cols, p.rows, p.shot = cols, rows, shot{}
		if p.state == sharp {
			p.state = waiting
		}
	}
	return p
}

// load menyiapkan gambar untuk pesan yang kelihatan, dan membuang yang sudah jauh dari layar.
func (m *model) load() tea.Cmd {
	if m.Lite || m.chat == "" || m.searching || m.about != nil {
		return nil
	}
	h := m.bodyH()
	near := map[*pic]bool{}
	var cmds []tea.Cmd
	for i := max(0, m.top-h); i < min(len(m.lines), m.top+2*h); i++ {
		l := m.lines[i]
		if l.pic == nil || l.msg < 0 {
			continue
		}
		x := m.msgs[l.msg]
		p := m.pics[x.ID] // kalau sedang diputar, l.pic milik player
		if p == nil {
			continue
		}
		near[p] = true
		if i < m.top || i >= m.top+h || !m.paneShown() {
			continue
		}
		if p.empty() {
			info, _ := m.Media(x.Chat, x.ID)
			w, h := m.pixels(p.cols, p.rows)
			img := fog(x.ID, info.Thumb, w, h)
			if p.Round {
				img = round(img)
			}
			p.shot = develop(img, p.rows, w, h, m.textual())
		}
		if p.state == waiting && p.auto() && m.loading < maxLoads && m.online {
			cmds = append(cmds, m.loadPic(p, x))
		}
	}
	for _, p := range m.pics {
		if !near[p] && !p.empty() {
			p.shot = shot{}
			if p.state == sharp {
				p.state = waiting
			}
		}
	}
	return tea.Batch(cmds...)
}

func (m *model) loadPic(p *pic, x store.Message) tea.Cmd {
	p.state = loading
	m.loading++
	ctx, cols, rows, text, isRound, fetch, frames := m.picCtx, p.cols, p.rows, m.textual(), p.Round, m.Fetch, m.frames
	w, h := m.pixels(cols, rows)
	out := make(chan picMsg, 1)
	m.loaders.Go(func() {
		r := picMsg{p: p, cols: cols, rows: rows}
		path, err := fetch(ctx, x.Chat, x.ID, false)
		if err == nil {
			err = frames(ctx, path, 0, w, h, func(img *image.NRGBA) {
				if isRound {
					img = round(img)
				}
				r.shot = develop(img, rows, w, h, text)
			})
		}
		r.err = err
		out <- r
	})
	return func() tea.Msg { return <-out }
}

func (m *model) loaded(r picMsg) {
	m.loading--
	switch p := r.p; {
	case errors.Is(r.err, context.Canceled) || r.err == nil && (r.cols != p.cols || r.rows != p.rows):
		p.state = waiting
	case r.err != nil: // gambarnya tetap buram, dengan keterangan di bawahnya
		if p.state = lost; !m.selecting() {
			m.layout(m.anchor(m.top))
		}
	default:
		p.shot, p.state = r.shot, sharp
	}
}

// forgetPics dipanggil waktu pindah chat. Unduhan yang belum selesai dibatalkan.
func (m *model) forgetPics() {
	if m.stopPics != nil {
		m.stopPics()
	}
	m.picCtx, m.stopPics = context.WithCancel(context.Background())
	m.pics = map[string]*pic{}
	m.bodyMemo = nil
}

// caption adalah keterangan di bawah gambar, kosong kalau tidak perlu.
func (p *pic) caption() string {
	length := ""
	if p.Secs > 0 {
		length = fmt.Sprintf(" %d:%02d", p.Secs/60, p.Secs%60)
	}
	switch {
	case p.kind == "audio":
		label := "▶ Audio"
		if p.Voice {
			label = "▶ Pesan suara"
		}
		if w := waveBars(p.Wave, 18); w != "" {
			label += " " + w
		}
		return label + length
	case p.state == lost:
		return "Gagal dimuat, klik untuk coba lagi"
	case p.kind == "video" && p.Round && !p.auto():
		return fmt.Sprintf("◯ Catatan video%s  %d MB, klik untuk memutar", length, p.Size>>20)
	case p.kind == "video" && p.Round:
		return "◯ Catatan video" + length
	case p.kind == "image" && p.rows == 0:
		return "[foto] klik untuk membuka"
	case p.kind == "sticker" && p.rows == 0 && p.HasAudio:
		return "[stiker bersuara]" + length + " klik untuk memutar"
	case p.kind == "sticker" && p.rows == 0:
		return "[stiker] klik untuk membuka"
	case p.kind == "sticker" && p.HasAudio:
		return "♪ stiker audio" + length
	case p.kind == "video" && !p.auto():
		return fmt.Sprintf("▶%s  %d MB, klik untuk memutar", length, p.Size>>20)
	case p.kind == "video":
		return "▶" + length
	}
	return ""
}

// --- mengolah gambar

// develop menaruh gambar di tengah kanvas w x h piksel, lalu memotongnya jadi rows baris.
func develop(img *image.NRGBA, rows, w, h int, text bool) (s shot) {
	flat := pack(img, w, h)
	for y := range rows {
		if text {
			s.text = append(s.text, blocks(flat, y*2))
		} else {
			s.strips = append(s.strips, flat.SubImage(image.Rect(0, y*h/rows, w, (y+1)*h/rows)))
		}
	}
	return s
}

// pack mengubah gambar jadi paling banyak 256 warna di tengah kanvas w x h. Nomor 0 berarti tembus pandang.
func pack(img *image.NRGBA, w, h int) *image.Paletted {
	out := image.NewPaletted(image.Rect(0, 0, w, h), color.Palette{color.NRGBA{}})
	size := img.Rect.Size()
	dx, dy := (w-size.X)/2, (h-size.Y)/2
	seen := map[color.NRGBA]uint8{}
	each := func(paint func(c color.NRGBA, x, y int) bool) bool {
		for y := max(0, -dy); y < min(size.Y, h-dy); y++ {
			for x := max(0, -dx); x < min(size.X, w-dx); x++ {
				c := img.NRGBAAt(img.Rect.Min.X+x, img.Rect.Min.Y+y)
				if c.A < 128 {
					continue
				}
				if c.A = 255; !paint(c, x+dx, y+dy) {
					return false
				}
			}
		}
		return true
	}
	if each(func(c color.NRGBA, x, y int) bool {
		i, ok := seen[c]
		if !ok {
			if len(out.Palette) == 256 {
				return false
			}
			i = uint8(len(out.Palette))
			seen[c], out.Palette = i, append(out.Palette, c)
		}
		out.Pix[y*out.Stride+x] = i
		return true
	}) {
		return out
	}

	// Terlalu banyak warna: bagi rata rentang yang memang dipakai, lalu selisihnya disebar supaya tidak bergaris.
	lo, hi := [3]uint8{255, 255, 255}, [3]uint8{}
	each(func(c color.NRGBA, _, _ int) bool {
		for i, v := range [3]uint8{c.R, c.G, c.B} {
			lo[i], hi[i] = min(lo[i], v), max(hi[i], v)
		}
		return true
	})
	steps := [3]int{reds, greens, blues}
	out.Palette = out.Palette[:1]
	tone := func(i, n int) uint8 { return lo[i] + uint8(int(hi[i]-lo[i])*n/(steps[i]-1)) }
	for i := range reds * greens * blues {
		out.Palette = append(out.Palette, color.NRGBA{tone(0, i/(greens*blues)), tone(1, i/blues%greens), tone(2, i%blues), 255})
	}
	each(func(c color.NRGBA, x, y int) bool {
		at := 0
		for i, v := range [3]uint8{c.R, c.G, c.B} {
			n := 0
			if hi[i] > lo[i] {
				n = level(uint8(int(v-lo[i])*255/int(hi[i]-lo[i])), steps[i], x, y)
			}
			at = at*steps[i] + n
		}
		out.Pix[y*out.Stride+x] = uint8(1 + at)
		return true
	})
	return out
}

// blocks menggambar dua baris piksel mulai dari y sebagai satu baris huruf.
func blocks(img *image.Paletted, y int) string {
	var s strings.Builder
	at := func(x, y int) color.NRGBA {
		c := img.Palette[img.ColorIndexAt(x, y)].(color.NRGBA)
		if c.A == 0 {
			r, g, b, _ := cBack.RGBA()
			return color.NRGBA{uint8(r >> 8), uint8(g >> 8), uint8(b >> 8), 255}
		}
		return c
	}
	for x := range img.Rect.Dx() {
		a, b := at(x, y), at(x, y+1)
		fmt.Fprintf(&s, "\x1b[38;2;%d;%d;%d;48;2;%d;%d;%dm▀", a.R, a.G, a.B, b.R, b.G, b.B)
	}
	return s.String() + "\x1b[m"
}

// decode membaca JPEG kecil dari orang lain. Ukurannya dibatasi, karena beberapa byte saja bisa mengaku sebesar 65535 x 65535.
func decode(raw []byte) (image.Image, error) {
	size, err := jpeg.DecodeConfig(bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	if size.Width < 1 || size.Height < 1 || size.Width*size.Height > 1<<20 {
		return nil, fmt.Errorf("gambar %dx%d terlalu besar", size.Width, size.Height)
	}
	return jpeg.Decode(bytes.NewReader(raw))
}

// average adalah warna rata-rata satu bagian gambar, dari 4 x 4 titik. Letaknya dalam bagian dari lebar dan tinggi, 0 sampai 1.
func average(img image.Image, x0, y0, x1, y1 float64) (out [3]float64) {
	b := img.Bounds()
	const n = 4
	for i := range n * n {
		u, v := x0+(x1-x0)*(float64(i%n)+0.5)/n, y0+(y1-y0)*(float64(i/n)+0.5)/n
		r, g, bl, _ := img.At(b.Min.X+min(int(u*float64(b.Dx())), b.Dx()-1), b.Min.Y+min(int(v*float64(b.Dy())), b.Dy()-1)).RGBA()
		out[0], out[1], out[2] = out[0]+float64(r>>8)/(n*n), out[1]+float64(g>>8)/(n*n), out[2]+float64(bl>>8)/(n*n)
	}
	return out
}

// fog adalah gambar buram sementara: dari thumbnail pengirimnya kalau ada, kalau tidak kabut ungu yang tetap untuk id itu.
func fog(id string, thumb []byte, w, h int) *image.NRGBA {
	small, err := decode(thumb)
	gw := 9
	if err != nil {
		gw = 4
	}
	gh := min(max(gw*h/max(w, 1), 3), 16)
	seed := sha256.Sum256([]byte(id))
	grid := make([][3]float64, gw*gh)
	for i := range grid {
		x, y := float64(i%gw), float64(i/gw)
		if err == nil {
			grid[i] = average(small, x/float64(gw), y/float64(gh), (x+1)/float64(gw), (y+1)/float64(gh))
			continue
		}
		k := float64(seed[(i*5+i/gw)%len(seed)]) / 255
		grid[i] = [3]float64{16 + 66*k, 12 + 52*k, 34 + 104*k}
	}
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	split := func(at, n, cells int) (i int, f float64) { // sel di kiri titik itu dan jaraknya, dihaluskan
		p := min(max((float64(at)+0.5)/float64(n)*float64(cells)-0.5, 0), float64(cells-1))
		i = min(int(p), max(cells-2, 0))
		f = p - float64(i)
		return i, f * f * (3 - 2*f)
	}
	for y := range h {
		j, fy := split(y, h, gh)
		for x := range w {
			i, fx := split(x, w, gw)
			a, b, c, d := grid[j*gw+i], grid[j*gw+i+1], grid[(j+1)*gw+i], grid[(j+1)*gw+i+1]
			at := y*out.Stride + x*4
			for k := range 3 {
				out.Pix[at+k] = uint8((a[k]*(1-fx)+b[k]*fx)*(1-fy) + (c[k]*(1-fx)+d[k]*fx)*fy)
			}
			out.Pix[at+3] = 255
		}
	}
	return out
}
