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

	"whatsli/internal/store"
)

const (
	faceCols, faceRows = 4, 2 // tempat foto profil di daftar
	faceSide           = 48   // disimpan sekecil ini, karena bisa ratusan orang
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
	chat       string
	shot       shot
	cols, rows int
}

// loadFace mengambil satu foto profil untuk baris yang kelihatan. Satu per satu, supaya server tidak dibanjiri.
func (m *model) loadFace() tea.Cmd {
	if m.facing || !m.showFaces() {
		return nil
	}
	for i := m.listTop; i < min(m.listTop+m.listN(), len(m.rows)); i++ {
		jid := m.rows[i].face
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

func (m *model) showFaces() bool {
	return !m.textual() && m.pitch() > 1 && (m.wide() || m.focus == onList)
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

// tile adalah foto profil bulat untuk satu baris. Hasilnya disimpan, karena Bubble Tea mengenali gambar dari alamatnya.
func (m *model) tile(r row) image.Image {
	w, h := faceCols*m.cellW, faceRows*m.cellH
	key := fmt.Sprint(r.face, "|", w, "x", h, "|", r.ring, "|", min(r.unread, r.ring))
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
	cx, cy, outer := float64(w)/2, float64(h)/2, float64(min(w, h))/2-0.5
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
			case group && body(u, v-0.08, 0, 0.8), !group && body(u, v, 0, 1):
				c = rgb(cFace)
			case group && (body(u, v+0.02, -0.52, 0.6) || body(u, v+0.02, 0.52, 0.6)):
				c = rgb(cAccent)
			}
			put(at, c, inner-d+0.5)
		}
	}
	return out
}

// loadPhoto mengambil foto profil besar untuk halaman detail yang sedang terbuka.
func (m *model) loadPhoto() tea.Cmd {
	chat, text, frames := m.chat, m.textual(), m.frames
	cols, rows := m.fitBox(store.Media{W: 1, H: 1}, "image", min(m.paneW()-2, 30), max(4, min(14, (m.h-2)/2)))
	w, h := m.pixels(cols, rows)
	return func() tea.Msg {
		r := photoMsg{chat: chat, cols: cols, rows: rows}
		if path, err := m.Avatar(context.Background(), chat, true); err == nil && path != "" { // tanpa foto pun halamannya tetap berguna
			frames(context.Background(), path, 0, w, h, func(img *image.NRGBA) { r.shot = develop(img, rows, w, h, text) })
		}
		return r
	}
}

func (m *model) gotPhoto(r photoMsg) {
	if m.about == nil || r.chat != m.chat {
		return
	}
	if m.about.photo = nil; len(r.shot.strips)+len(r.shot.text) > 0 {
		m.about.photo = &pic{shot: r.shot, cols: r.cols, rows: r.rows}
	}
	m.layoutAbout()
}
