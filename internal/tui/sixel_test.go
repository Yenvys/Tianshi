package tui

import (
	"image"
	"image/color"
	"strings"
	"testing"

	decoder "github.com/charmbracelet/x/ansi/sixel"
)

func TestSixel(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 50, 20)) // tingginya sengaja bukan kelipatan enam
	for i := range 50 * 20 {
		x, y := i%50, i/50
		img.SetNRGBA(x, y, color.NRGBA{uint8(x * 5), uint8(y * 12), 128, 255})
	}
	_, body, _ := strings.Cut(sixel(img), "q")
	if !strings.HasPrefix(body, `"1;1;50;20#`) { // tanpa ini Windows Terminal menggambarnya dua kali lebih tinggi
		t.Fatalf("rasio pikselnya tidak ditulis: %.20q", body)
	}
	got, err := new(decoder.Decoder).Decode(strings.NewReader(strings.TrimSuffix(body, "\x1b\\")))
	if err != nil {
		t.Fatal(err)
	}
	// Tiap blok 4x4 rata-ratanya harus mendekati warna asli.
	for y := 0; y < 20; y += 4 {
		for x := 0; x+4 <= 50; x += 4 {
			var a, b [3]int
			for i := range 16 {
				p, q := img.NRGBAAt(x+i%4, y+i/4), color.NRGBAModel.Convert(got.At(x+i%4, y+i/4)).(color.NRGBA)
				if q.A != 255 {
					t.Fatalf("piksel %d,%d bolong", x+i%4, y+i/4)
				}
				a[0], a[1], a[2] = a[0]+int(p.R), a[1]+int(p.G), a[2]+int(p.B)
				b[0], b[1], b[2] = b[0]+int(q.R), b[1]+int(q.G), b[2]+int(q.B)
			}
			for i := range a {
				if d := (a[i] - b[i]) / 16; d < -12 || d > 12 {
					t.Fatalf("blok %d,%d warna ke-%d meleset %d", x, y, i, d)
				}
			}
		}
	}
}
