package tui

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"whatsli/internal/store"
)

func TestBingkai(t *testing.T) {
	for _, size := range [][2]int{{200, 60}, {160, 34}, {120, 30}, {110, 28}, {100, 24}, {80, 24}, {60, 20}, {50, 16}, {49, 30}, {120, 15}, {20, 6}, {1, 1}} {
		f := start(t, size[0], size[1])
		framed := size[0] >= 50 && size[1] >= 16
		for _, step := range [][]string{nil, {"tab"}, {"tab", "tab"}, {"esc", "enter"}, {"d"}, {"esc", "i", "teks panjang sekali supaya terbungkus ke baris berikutnya"}, {"esc", "/"}} {
			f.keys(step...)
			lines := strings.Split(f.View().Content, "\n")
			if len(lines) != size[1] {
				t.Fatalf("%v langkah %v: %d baris", size, step, len(lines))
			}
			edges := 0
			for _, l := range lines {
				w := ansi.StringWidth(l)
				if w > size[0] {
					t.Fatalf("%v langkah %v: lebar %d\n%q", size, step, w, ansi.Strip(l))
				}
				if s := ansi.Strip(l); w == size[0] && (strings.HasSuffix(s, "│") || strings.HasSuffix(s, "╮") || strings.HasSuffix(s, "┤") || strings.HasSuffix(s, "╯")) {
					edges++
				}
			}
			if framed && edges < size[1]-7 || !framed && edges > 0 {
				t.Fatalf("%v langkah %v: %d baris berbingkai\n%s", size, step, edges, f.screen())
			}
		}
	}
}

func TestMenuKiri(t *testing.T) {
	f := start(t, 120, 30)
	f.want("menu", true, "Chat", "Status", "Grup", "Kontak", "Setelan", "Tentang", "Keluar", "(251)", pill(1))
	f.want("isi arsip tidak bocor", false, "halo dari arsip")
	f.click("Arsip", tea.MouseLeft)
	f.want("arsip", true, "~Ani", "halo dari arsip")
	f.want("arsip", false, "Keluarga")
	f.click("Grup", tea.MouseLeft)
	f.want("grup", true, "Keluarga")
	f.want("grup", false, "Budi", "~Ani ")
	f.click("Kontak", tea.MouseLeft)
	f.want("kontak tersimpan saja", true, "Budi", "+62811", "Gw")
	f.want("kontak tersimpan saja", false, "Keluarga", "Ani")
	f.click("+62811", tea.MouseLeft) // baris kedua dari satu orang tetap orang itu
	if f.chat != budi {
		t.Fatalf("yang terbuka %q", f.chat)
	}
	f.keys("esc", "esc")
	f.want("Esc kembali ke daftar chat", true, "Keluarga")
	f.keys("tab", "tab")
	f.want("Tab pindah halaman", true, "Keluarga")
	f.want("Tab pindah halaman", false, "+62811")
	f.do(tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift})
	f.want("Shift+Tab mundur", true, "Status gw")
}

func TestMenuIkon(t *testing.T) { // layar sedang: menunya tinggal ikon
	f := start(t, 100, 24)
	f.want("cuma ikon", false, "Setelan", "Tentang")
	f.want("ikonnya utuh", true, pages[0].icon+" •", pages[4].icon, pages[6].icon) // titik: ada yang belum dibaca
	f.click("Arsip", tea.MouseLeft)
	f.want("arsip", true, "halo dari arsip")
	f = start(t, 60, 20)
	f.click("Arsip", tea.MouseLeft)
	f.click("halo dari arsip", tea.MouseLeft)
	f.want("layar sempit: chat menutupi daftar", true, "~Ani", "ketik pesan")
	f.want("layar sempit: chat menutupi daftar", false, pages[2].icon)
}

func TestIsiDaftar(t *testing.T) {
	f := start(t, 120, 30)
	f.want("belum dibaca", true, "pesan ke-249", pill(250))
	f.DB.Save(store.Message{Chat: budi, Sender: gw, ID: "K", FromMe: true, TS: time.Now().Unix(), Kind: "image", Text: "liat\nini"})
	f.do(reloadMsg{})
	f.want("pesan terakhir", true, "~Ani: rapat jam 8", "Gw: [foto] liat ini")
	f.click("Gw: [foto]", tea.MouseLeft)
	if f.chat != budi {
		t.Fatalf("yang terbuka %q", f.chat)
	}
}

func TestSetelan(t *testing.T) {
	f := start(t, 120, 30)
	f.click("Setelan", tea.MouseLeft)
	f.want("awal", true, "Centang biru: nyala", "orang tahu gw sudah baca", "Kalau gw lihat: ketahuan", "orang tahu gw melihat")
	f.err = errors.New("disk penuh")
	f.click("Centang biru", tea.MouseLeft)
	f.want("gagal disimpan", true, "Centang biru: nyala", "disk penuh")
	f.err = nil
	f.click("Centang biru", tea.MouseLeft)
	f.want("dimatikan", true, "Centang biru: mati")
	f.wantDid("receipts false", "receipts false")
	f.click("Chat", tea.MouseLeft)
	f.click("Budi", tea.MouseLeft)
	if fmt.Sprint(f.quiet) != "["+budi+"]" {
		t.Fatalf("centang biru masih terkirim: %v", f.quiet)
	}
}

func TestTentangDanKeluar(t *testing.T) {
	f := start(t, 120, 30)
	f.click("Tentang", tea.MouseLeft)
	f.want("tentang", true, "+62800", "252 pesan")
	f.keys("esc")
	x, y := f.at("Keluar ")
	_, cmd := f.Update(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
	if !quits(cmd) {
		t.Fatal("tidak keluar")
	}

	// Pesan yang belum terkirim: sekali klik cuma memperingatkan.
	f = start(t, 120, 30)
	f.outbox = []sentMsg{{}}
	for i, want := range []bool{false, true} {
		if _, cmd = f.Update(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft}); quits(cmd) != want {
			t.Fatalf("klik ke-%d: keluar = %v", i+1, !want)
		}
	}
}

func quits(cmd tea.Cmd) bool {
	if cmd == nil {
		return false
	}
	switch m := cmd().(type) {
	case tea.QuitMsg:
		return true
	case tea.BatchMsg:
		for _, c := range m {
			if quits(c) {
				return true
			}
		}
	}
	return false
}

func TestJam(t *testing.T) {
	f := start(t, 120, 30)
	f.want("kepala", true, "Tianshi v9.9", "Tersambung", time.Now().Format("15:04"))
	if _, cmd := f.Update(clockMsg{}); cmd == nil {
		t.Fatal("jamnya berhenti")
	}
}

func TestKompas(t *testing.T) {
	art := func(f *fake) bool {
		return strings.ContainsFunc(f.pane(), func(r rune) bool { return r > 0x2800 && r <= 0x28ff })
	}
	f := start(t, 120, 30)
	f.want("belum ada chat", true, "Pilih chat")
	if !art(f) {
		t.Fatal("kompasnya tidak ada")
	}
	f.click("Budi", tea.MouseLeft)
	f.want("chat terbuka", false, "Pilih chat")
	if art(f) {
		t.Fatal("kompasnya menutupi chat")
	}
	if f = start(t, 80, 20); art(f) {
		t.Fatalf("dipaksakan di layar kecil\n%s", f.screen())
	}
}
