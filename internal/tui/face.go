package tui

import (
	"context"
	"fmt"
	"image"
	"image/color"
	"maps"
	"math"
	"os"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/Yenvys/tianshi/internal/store"
)

const (
	faceCols, faceRows = 4, 2 // tempat foto profil di daftar
	faceSide           = 48   // disimpan sekecil ini, karena bisa ratusan orang
	maxFaces           = 100  // grup bisa berisi ribuan orang
	maxTiles           = 64   // batas tile gambar avatar yang disimpan di RAM
)

// face adalah foto profil satu orang atau grup.
type face struct {
	img    *image.NRGBA // nil kalau tidak punya foto
	failed bool         // dicoba lagi di menit berikutnya
}

type faceMsg struct {
	jid string
	img *image.NRGBA
	err error
}

// photoMsg adalah foto profil besar untuk halaman detail.
type photoMsg struct {
	who        string
	shot       shot
	cols, rows int
}

// loadFace mengambil satu foto profil untuk baris yang kelihatan. Satu per satu, supaya server tidak dibanjiri.
func (m *model) loadFace() tea.Cmd {
	if m.facing || !m.showFaces() {
		return nil
	}
	if len(m.faces) > maxFaces { // yang kelihatan diambil lagi dari disk
		clear(m.faces)
		clear(m.tiles)
	}
	for _, jid := range m.onScreen() {
		if jid == "" || m.faces[jid] != nil {
			continue
		}
		m.facing = true
		return func() tea.Msg {
			r := faceMsg{jid: jid}
			path, err := m.Avatar(context.Background(), jid, false)
			if err != nil || path == "" {
				r.err = err
				return r
			}
			raw, err := os.ReadFile(path)
			if err != nil {
				r.err = err
				return r
			}
			if img, err := decode(raw); err == nil { // yang rusak dianggap tidak punya foto
				r.img = shrink(img, faceSide)
			}
			return r
		}
	}
	return nil
}

// showFaces: terminalnya bisa menampilkan foto.
func (m *model) showFaces() bool { return !m.Lite && !m.textual() }

// listFaces: daftarnya kelihatan dan barisnya cukup tinggi untuk foto.
func (m *model) listFaces() bool {
	return m.pitch() > 1 && (m.wide() || m.focus == onList) && m.listW() > 12
}

// who adalah orang atau grup di judul isi chat, kosong kalau fotonya tidak perlu.
func (m *model) who() string {
	if m.searching || m.asking() || m.about != nil && m.about.page != "" || !m.wide() && m.focus == onList || m.paneW() < 12 {
		return ""
	}
	return strings.TrimPrefix(m.chat, store.Story)
}

// onScreen adalah semua yang fotonya sedang dibutuhkan.
func (m *model) onScreen() []string {
	out := []string{m.who()}
	if m.listFaces() {
		for i := m.listTop; i < min(m.listTop+m.listN(), len(m.rows)); i++ {
			out = append(out, m.rows[i].face)
		}
	}
	if m.paneShown() {
		for i := max(m.top, 0); i < min(m.top+m.bodyH(), len(m.lines)); i++ {
			out = append(out, m.lines[i].face)
		}
	} else if a := m.about; a != nil && !m.searching {
		for i := a.top; i < min(a.top+m.h-2, len(a.rows)); i++ {
			out = append(out, a.rows[i].face)
		}
	}
	return out
}

// badge adalah foto profil di sebelah nama: tempat kosong kalau gambarnya bisa dipasang, inisial atau ikon kalau tidak.
func (m *model) badge(r row, base lipgloss.Style) (top, bottom string) {
	if (r.face != "" || r.id == rowArsip || r.id == rowPrivasi) && m.showFaces() { // digambar di sini, lihat pictures
		return base.Render("    "), base.Render("    ")
	}
	if r.id == rowArsip || r.id == rowPrivasi {
		return base.Foreground(cRing).Render(m.initials(r)), base.Render("    ")
	}
	return lipgloss.NewStyle().Background(cTile).Foreground(cBright).Render(m.initials(r)), base.Foreground(cTile).Render("▀▀▀▀")
}

func (m *model) gotFace(r faceMsg) {
	m.facing = false
	m.setFace(r.jid, &face{r.img, r.err != nil})
}

func (m *model) retryFaces() {
	maps.DeleteFunc(m.faces, func(_ string, f *face) bool { return f.failed })
}

// setFace mengganti foto yang tersimpan. nil berarti diambil ulang.
func (m *model) setFace(jid string, f *face) {
	if m.faces[jid] = f; f == nil {
		delete(m.faces, jid)
	}
	for key := range m.tiles {
		if strings.HasPrefix(key, jid+"|") {
			delete(m.tiles, key)
		}
	}
}

func shrink(img image.Image, side int) *image.NRGBA {
	out := image.NewNRGBA(image.Rect(0, 0, side, side))
	n := float64(side)
	for y := range side {
		for x := range side {
			c := average(img, float64(x)/n, float64(y)/n, float64(x+1)/n, float64(y+1)/n)
			out.SetNRGBA(x, y, color.NRGBA{uint8(c[0]), uint8(c[1]), uint8(c[2]), 255})
		}
	}
	return out
}

// tile adalah foto profil bulat sebesar cols x rows huruf, dengan sudut luar tetap transparan penuh (A=0).
// Hasilnya disimpan, karena Bubble Tea mengenali gambar dari alamatnya.
func (m *model) tile(r row, cols, rows int) image.Image {
	w, h := cols*m.cellW, rows*m.cellH
	key := fmt.Sprint(r.face, "|", w, "x", h, "|", r.ring, "|", min(r.unread, r.ring))
	if len(m.tiles) > maxTiles {
		clear(m.tiles)
	}
	img := m.tiles[key]
	if img == nil {
		var photo *image.NRGBA
		if f := m.faces[r.face]; f != nil {
			photo = f.img
		}
		img = drawFace(photo, strings.HasSuffix(r.face, "@g.us"), w, h, r.ring, min(r.unread, r.ring))
		m.tiles[key] = img
	}
	return img
}

// drawFace menggambar foto di dalam lingkaran, atau siluet kalau photo nil. ring adalah jumlah status di cincinnya,
// dan sebanyak fresh yang terakhir berwarna terang karena belum dilihat.
func drawFace(photo *image.NRGBA, group bool, w, h, ring, fresh int) *image.NRGBA {
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	rgb := func(c color.Color) [3]float64 {
		r, g, b, _ := c.RGBA()
		return [3]float64{float64(r >> 8), float64(g >> 8), float64(b >> 8)}
	}
	// Sisakan ruang 1.5 px supaya tepi lingkaran dan cincin status tidak terpotong rata di sisi kiri/kanan.
	cx, cy, outer := float64(w)/2, float64(h)/2, max(1.0, float64(min(w, h))/2-1.5)
	inner, thick := outer, max(1.6, outer*0.12)
	if ring > 0 {
		inner = outer - thick - max(1.2, outer*0.08)
	}
	put := func(at int, c [3]float64, a float64) {
		if a = min(max(a, 0), 1); a > 0 {
			out.Pix[at], out.Pix[at+1], out.Pix[at+2], out.Pix[at+3] = uint8(c[0]), uint8(c[1]), uint8(c[2]), uint8(a*255)
		}
	}
	body := func(u, v, x, size float64) bool { // kepala dan bahu
		return math.Hypot(u-x, v+0.22*size) < 0.3*size || math.Hypot((u-x)/1.25, v-0.75*size) < 0.5*size
	}
	// Siluet grup dibuat melayang rapi di dalam lingkaran supaya bahu dan kepalanya tidak terpotong tepi.
	bust := func(u, v, x, y, size float64, pad float64) bool {
		if math.Hypot(u-x, v-(y-0.22*size)) < 0.24*size+pad {
			return true
		}
		rx, ry := 0.42*size+pad, 0.28*size+pad
		return v <= y+0.39*size+pad && math.Hypot((u-x)/rx, (v-(y+0.39*size))/ry) < 1
	}
	for y := range h {
		for x := range w {
			at := y*out.Stride + x*4
			dx, dy := float64(x)+0.5-cx, float64(y)+0.5-cy
			d := math.Hypot(dx, dy)
			if ring > 0 && d > outer-thick-1 {
				turn := math.Mod(math.Atan2(dx, -dy)/(2*math.Pi)+1, 1) * float64(ring) // searah jarum jam dari atas
				gap := 0.0
				if ring > 1 {
					gap = min(0.3, float64(ring)*0.045)
				}
				if part := math.Mod(turn, 1); part < gap/2 || part > 1-gap/2 {
					continue
				}
				c := rgb(cEdge)
				if int(turn) >= ring-fresh {
					c = rgb(cRing)
				}
				put(at, c, min(outer-d, d-(outer-thick))+0.5)
				continue
			}
			u, v := dx/inner, dy/inner
			c := rgb(cTile)
			switch {
			case photo != nil:
				side := float64(photo.Rect.Dx())
				px := photo.NRGBAAt(min(max(int((u+1)/2*side), 0), photo.Rect.Dx()-1), min(max(int((v+1)/2*side), 0), photo.Rect.Dy()-1))
				c = [3]float64{float64(px.R), float64(px.G), float64(px.B)}
			case !group && body(u, v, 0, 1):
				c = rgb(cFace)
			case group && bust(u, v, 0, 0.08, 0.88, 0):
				c = rgb(cFace)
			case group && !bust(u, v, 0, 0.08, 0.88, 0.06) && (bust(u, v, -0.45, 0.03, 0.66, 0) || bust(u, v, 0.45, 0.03, 0.66, 0)):
				c = rgb(cAccent)
			}
			put(at, c, inner-d+0.5)
		}
	}
	return out
}

// iconTile menggambar ikon bulat (arsip/privasi) seukuran foto profil agar sejajar rapi di daftar.
func (m *model) iconTile(kind string, cols, rows int) image.Image {
	w, h := cols*m.cellW, rows*m.cellH
	key := fmt.Sprint("icon:", kind, "|", w, "x", h)
	if len(m.tiles) > maxTiles {
		clear(m.tiles)
	}
	img := m.tiles[key]
	if img == nil {
		img = drawBadgeIcon(kind, w, h)
		m.tiles[key] = img
	}
	return img
}

// drawBadgeIcon menggambar lingkaran cTile berlatar luar transparan dengan ikon arsip atau gembok di tengah.
func drawBadgeIcon(kind string, w, h int) *image.NRGBA {
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	rgb := func(c color.Color) [3]float64 {
		r, g, b, _ := c.RGBA()
		return [3]float64{float64(r >> 8), float64(g >> 8), float64(b >> 8)}
	}
	cx, cy, outer := float64(w)/2, float64(h)/2, max(1.0, float64(min(w, h))/2-1.5)
	put := func(at int, c [3]float64, a float64) {
		if a = min(max(a, 0), 1); a > 0 {
			out.Pix[at], out.Pix[at+1], out.Pix[at+2], out.Pix[at+3] = uint8(c[0]), uint8(c[1]), uint8(c[2]), uint8(a*255)
		}
	}
	glyph := func(u, v float64) bool {
		if kind == rowArsip {
			// Tutup kotak arsip di atas, badan kotak dengan lubang pegangan di tengah.
			lid := math.Abs(u) <= 0.46 && v >= -0.34 && v <= -0.14
			body := math.Abs(u) <= 0.39 && v > -0.10 && v <= 0.34
			slot := math.Abs(u) <= 0.16 && v >= 0.01 && v <= 0.10
			return lid || (body && !slot)
		}
		// Gembok: lengkung atas berlubang, badan kotak membulat, dan lubang kunci kecil.
		arch := math.Hypot(u, v+0.12) <= 0.25 && math.Hypot(u, v+0.12) >= 0.14 && v <= -0.02
		legs := math.Abs(math.Abs(u)-0.195) <= 0.055 && v >= -0.12 && v <= 0.02
		body := math.Abs(u) <= 0.33 && v >= -0.01 && v <= 0.36
		hole := math.Hypot(u, v-0.14) <= 0.065 || (math.Abs(u) <= 0.032 && v >= 0.14 && v <= 0.25)
		return arch || legs || (body && !hole)
	}
	tileC, iconC := rgb(cTile), rgb(cFace)
	for y := range h {
		for x := range w {
			at := y*out.Stride + x*4
			dx, dy := float64(x)+0.5-cx, float64(y)+0.5-cy
			d := math.Hypot(dx, dy)
			c := tileC
			if glyph(dx/outer, dy/outer) {
				c = iconC
			}
			put(at, c, outer-d+0.5)
		}
	}
	return out
}

// subject adalah orang atau grup di halaman yang sedang terbuka.
func (m *model) subject() string {
	if m.about.page != "" {
		return m.Me
	}
	return m.chat
}

// loadPhoto menyiapkan foto besar di halaman detail atau profil: siluetnya dulu, fotonya menyusul di tempat yang sama.
func (m *model) loadPhoto() tea.Cmd {
	defer m.layoutAbout()
	a := m.about
	if m.Lite || a.page == rowPrivasi || a.page == rowPilih {
		a.photo = nil
		return nil
	}
	who, text, frames := m.subject(), m.textual(), m.frames
	rows := min(10, (m.h-2)/3)
	if a.photo = nil; rows < 4 || m.paneW() < 20 {
		return nil
	}
	cols, rows := m.fitBox(store.Media{W: 1, H: 1}, "image", m.paneW()-2, rows)
	w, h := m.pixels(cols, rows)
	a.photo = &pic{shot: develop(drawFace(nil, strings.HasSuffix(who, "@g.us"), w, h, 0, 0), rows, w, h, text), cols: cols, rows: rows}
	return func() tea.Msg {
		r := photoMsg{who: who, cols: cols, rows: rows}
		if path, err := m.Avatar(context.Background(), who, true); err == nil && path != "" { // tanpa foto pun halamannya tetap berguna
			frames(context.Background(), path, 0, w, h, func(img *image.NRGBA) { r.shot = develop(round(img), rows, w, h, text) })
		}
		return r
	}
}

// round membuang bagian gambar di luar lingkaran.
func round(img *image.NRGBA) *image.NRGBA {
	b := img.Rect
	cx, cy, r := float64(b.Min.X+b.Max.X)/2, float64(b.Min.Y+b.Max.Y)/2, float64(min(b.Dx(), b.Dy()))/2
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if math.Hypot(float64(x)+0.5-cx, float64(y)+0.5-cy) > r {
				img.SetNRGBA(x, y, color.NRGBA{})
			}
		}
	}
	return img
}

func (m *model) gotPhoto(r photoMsg) {
	if m.about == nil || r.who != m.subject() || len(r.shot.strips)+len(r.shot.text) == 0 {
		return
	}
	if p := m.about.photo; p != nil && p.cols == r.cols && p.rows == r.rows {
		p.shot = r.shot
	}
}
