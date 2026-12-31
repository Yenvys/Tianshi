package tui

import (
	"slices"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func TestOrnamen(t *testing.T) {
	for _, size := range [][2]int{{110, 30}, {64, 18}, {44, 13}, {20, 9}, {20, 14}, {17, 3}, {3, 1}} {
		for name := range arts {
			seen := map[string]bool{}
			for i := range artLoop {
				got := art(name, size[0], size[1], i)
				if len(got) != size[1] {
					t.Fatalf("%s %v: %d baris", name, size, len(got))
				}
				all := ""
				for _, s := range got {
					if w := ansi.StringWidth(s); w > size[0] {
						t.Fatalf("%s %v: lebar %d", name, size, w)
					}
					all += s + "\n"
				}
				seen[all] = true
			}
			if size[0] >= 17 && len(seen) < artLoop/4 {
				t.Errorf("%s %v: cuma %d gambar berbeda, kelihatan patah-patah", name, size, len(seen))
			}
			if !slices.Equal(drawArt(name, size[0], size[1], 0), drawArt(name, size[0], size[1], artLoop)) {
				t.Errorf("%s %v: gerakannya meloncat waktu mengulang", name, size)
			}
		}
	}
}
