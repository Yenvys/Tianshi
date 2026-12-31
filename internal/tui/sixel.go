package tui

import (
	"fmt"
	"image"
	"strconv"
	"strings"
)

// Palet tetap 6 merah x 7 hijau x 6 biru. Menghitung palet untuk tiap gambar video terlalu mahal.
const reds, greens, blues = 6, 7, 6

var sixelPalette = func() string {
	var s strings.Builder
	for i := range reds * greens * blues {
		fmt.Fprintf(&s, "#%d;2;%d;%d;%d", i, i/(greens*blues)*100/(reds-1), i/blues%greens*100/(greens-1), i%blues*100/(blues-1))
	}
	return s.String()
}()

// bayer menyebar selisih warna supaya gradasi tidak bergaris. Polanya tetap, jadi bagian yang diam tidak berkedip.
var bayer = [4][4]int{{0, 8, 2, 10}, {12, 4, 14, 6}, {3, 11, 1, 9}, {15, 7, 13, 5}}

func level(v uint8, n, x, y int) int {
	return (int(v)*(n-1)*16 + (2*bayer[y&3][x&3]+1)*255/2) / (255 * 16)
}

// sixel mengubah gambar jadi perintah Sixel. Sekitar 20 kali lebih cepat daripada tea.Image, yang dibuat untuk gambar diam.
func sixel(img *image.NRGBA) string {
	w, h := img.Rect.Dx(), img.Rect.Dy()
	out := make([]byte, 0, len(sixelPalette)+w*h)
	// "1;1 berarti pikselnya persegi. Bawaan Sixel dua kali lebih tinggi daripada lebarnya.
	out = fmt.Appendf(out, "\x1bP0;1;0q\"1;1;%d;%d%s", w, h, sixelPalette)
	masks := make([]byte, reds*greens*blues*w) // enam piksel ke bawah untuk tiap warna dan kolom
	var span [reds * greens * blues]struct{ from, to int }
	for top := 0; top < h; top += 6 {
		for i := range span {
			span[i].from, span[i].to = w, 0
		}
		for y := top; y < min(top+6, h); y++ {
			row := img.Pix[img.PixOffset(img.Rect.Min.X, img.Rect.Min.Y+y):]
			for x := range w {
				p := row[x*4 : x*4+3 : x*4+3]
				c := (level(p[0], reds, x, y)*greens+level(p[1], greens, x, y))*blues + level(p[2], blues, x, y)
				masks[c*w+x] |= 1 << (y - top)
				span[c].from, span[c].to = min(span[c].from, x), max(span[c].to, x+1)
			}
		}
		for c, s := range span {
			if s.from >= s.to {
				continue
			}
			out = strconv.AppendInt(append(out, '#'), int64(c), 10)
			out = repeat(out, '?', s.from)
			line := masks[c*w+s.from : c*w+s.to]
			for i := 0; i < len(line); {
				n := i + 1
				for n < len(line) && line[n] == line[i] {
					n++
				}
				out = repeat(out, line[i]+'?', n-i)
				i = n
			}
			clear(line)
			out = append(out, '$')
		}
		out = append(out, '-')
	}
	return string(append(out, "\x1b\\"...))
}

func repeat(out []byte, b byte, n int) []byte {
	if n > 3 {
		return append(strconv.AppendInt(append(out, '!'), int64(n), 10), b)
	}
	for range n {
		out = append(out, b)
	}
	return out
}
