package tui

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"whatsli/internal/store"
)

const budi, ani, grup = "62811@s.whatsapp.net", "62822@s.whatsapp.net", "1@g.us"

type fake struct {
	*model
	t    *testing.T
	sent []string
	read []string
	err  error
}

func start(t *testing.T, w, h int) *fake {
	t.Helper()
	db, err := store.Open(filepath.Join(t.TempDir(), "messages.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	now := time.Now().Unix()
	add := func(chat, sender, id, text string, ts int64) {
		if err := db.Save(store.Message{Chat: chat, Sender: sender, ID: id, TS: ts, Kind: "text", Text: text}); err != nil {
			t.Fatal(err)
		}
	}
	for i := range 250 {
		add(budi, budi, fmt.Sprintf("B%d", i), fmt.Sprintf("pesan ke-%d", i), now-1000+int64(i))
	}
	add(grup, ani, "G1", "rapat jam 8", now-10)
	add(ani, ani, "A1", "halo dari arsip", now-5)
	db.SetName(grup, "Keluarga")
	db.SetArchived(ani, true)

	f := &fake{t: t}
	f.model, err = newModel(Backend{
		DB:    db,
		Names: func() (map[string]string, error) { return map[string]string{budi: "Budi", ani: "~Ani"}, nil },
		Send: func(chat, text, reply string) error {
			f.sent = append(f.sent, chat+"|"+text+"|"+reply)
			return f.err
		},
		MarkRead: func(chat string) error { f.read = append(f.read, chat); return db.MarkRead(chat) },
		Online:   func() bool { return true },
	})
	if err != nil {
		t.Fatal(err)
	}
	f.shift = func() bool { return false } // jangan bergantung pada keyboard asli
	f.do(tea.WindowSizeMsg{Width: w, Height: h})
	return f
}

// do menjalankan satu kejadian beserta perintah yang dihasilkannya.
func (f *fake) do(msg tea.Msg) {
	_, cmd := f.Update(msg)
	f.run(cmd)
}

func (f *fake) run(cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	switch m := cmd().(type) {
	case tea.BatchMsg:
		for _, c := range m {
			f.run(c)
		}
	case sentMsg, markedMsg:
		f.do(m)
	}
}

func (f *fake) keys(keys ...string) {
	for _, k := range keys {
		switch k {
		case "enter":
			f.do(tea.KeyPressMsg{Code: tea.KeyEnter})
		case "shift+enter":
			f.do(tea.KeyPressMsg{Code: tea.KeyEnter, Mod: tea.ModShift})
		case "esc":
			f.do(tea.KeyPressMsg{Code: tea.KeyEscape})
		case "pgup":
			f.do(tea.KeyPressMsg{Code: tea.KeyPgUp})
		case "pgdown":
			f.do(tea.KeyPressMsg{Code: tea.KeyPgDown})
		default:
			for _, r := range k {
				f.do(tea.KeyPressMsg{Code: r, Text: string(r)})
			}
		}
	}
}

func (f *fake) screen() string { return ansi.Strip(f.View().Content) }

func (f *fake) want(what string, on bool, texts ...string) {
	f.t.Helper()
	for _, s := range texts {
		if strings.Contains(f.screen(), s) != on {
			f.t.Fatalf("%s: %q ada=%v, mau %v\n%s", what, s, !on, on, f.screen())
		}
	}
}

// at mencari posisi teks di layar.
func (f *fake) at(text string) (x, y int) {
	f.t.Helper()
	for y, l := range strings.Split(f.screen(), "\n") {
		if i := strings.Index(l, text); i >= 0 {
			return ansi.StringWidth(l[:i]), y
		}
	}
	f.t.Fatalf("%q tidak ada di layar\n%s", text, f.screen())
	return 0, 0
}

func (f *fake) click(text string, b tea.MouseButton) {
	f.t.Helper()
	x, y := f.at(text)
	f.do(tea.MouseClickMsg{X: x, Y: y, Button: b})
}

func TestUkuranLayar(t *testing.T) {
	for _, size := range [][2]int{{120, 30}, {80, 24}, {60, 20}, {20, 6}, {5, 3}, {1, 1}} {
		f := start(t, size[0], size[1])
		for _, step := range [][]string{nil, {"j", "enter"}, {"i", "teks panjang sekali supaya terbungkus ke baris berikutnya"}, {"esc", "m"}} {
			f.keys(step...)
			lines := strings.Split(f.View().Content, "\n")
			if len(lines) != size[1] {
				t.Fatalf("%v langkah %v: %d baris", size, step, len(lines))
			}
			for _, l := range lines {
				if w := ansi.StringWidth(l); w > size[0] {
					t.Fatalf("%v langkah %v: lebar %d\n%q", size, step, w, ansi.Strip(l))
				}
			}
		}
	}
}

func TestDaftarDanArsip(t *testing.T) {
	f := start(t, 100, 20)
	f.want("awal", true, "Arsip (1)", "Keluarga", "Budi")
	f.want("isi arsip tidak bocor", false, "Ani")
	f.click("Arsip", tea.MouseLeft)
	f.want("di arsip", true, "Ani (1)", "Kembali")
	f.want("di arsip", false, "Keluarga")
	f.keys("esc")
	f.want("kembali", true, "Keluarga")
}

func TestBacaDanCentangBiru(t *testing.T) {
	f := start(t, 100, 20)
	f.keys("j", "j", "k")
	if len(f.read) != 0 {
		t.Fatalf("centang biru terkirim cuma karena lewat: %v", f.read)
	}
	f.click("Budi", tea.MouseLeft)
	f.want("chat terbuka", true, "pesan ke-249")
	if fmt.Sprint(f.read) != "["+budi+"]" {
		t.Fatalf("read = %v", f.read)
	}

	// Pesan baru saat jendela tidak dilihat: belum dibaca sampai fokus lagi.
	f.do(tea.BlurMsg{})
	f.DB.Save(store.Message{Chat: budi, Sender: budi, ID: "X", TS: time.Now().Unix(), Kind: "text", Text: "baru datang"})
	f.do(reloadMsg{})
	f.want("pesan baru", true, "baru datang")
	if len(f.read) != 1 {
		t.Fatal("ditandai dibaca padahal jendelanya tidak dilihat")
	}
	f.do(tea.FocusMsg{})
	if len(f.read) != 2 {
		t.Fatal("tidak ditandai dibaca setelah dilihat")
	}
}

func TestScroll(t *testing.T) {
	f := start(t, 100, 20)
	f.click("Budi", tea.MouseLeft)
	for range 40 {
		f.keys("pgup")
	}
	f.want("paling lama", true, "pesan ke-0")
	if len(f.msgs) > page {
		t.Fatalf("%d pesan di memori, maksimal %d", len(f.msgs), page)
	}
	// Pesan baru tidak menggeser posisi baca.
	before := f.screen()
	f.DB.Save(store.Message{Chat: budi, Sender: budi, ID: "X", TS: time.Now().Unix(), Kind: "text", Text: "baru\ndua baris"})
	f.do(reloadMsg{})
	if cut := func(s string) string { return strings.Join(strings.Split(s, "\n")[3:15], "\n")[40:] }; cut(before) != cut(f.screen()) {
		t.Fatalf("posisi bergeser\n%s\n---\n%s", before, f.screen())
	}
	f.keys("G")
	f.want("ke bawah lagi", true, "dua baris")
	if len(f.msgs) != page {
		t.Fatalf("setelah ke bawah masih memuat %d pesan", len(f.msgs))
	}
}

func TestTulis(t *testing.T) {
	f := start(t, 100, 20)
	f.click("Budi", tea.MouseLeft)
	f.keys("i", "halo q j", "shift+enter", "baris dua")
	if len(f.sent) != 0 {
		t.Fatalf("Shift+Enter mengirim: %q", f.sent)
	}
	f.keys("enter")
	if fmt.Sprintf("%q", f.sent) != fmt.Sprintf("%q", []string{budi + "|halo q j\nbaris dua|"}) {
		t.Fatalf("sent = %q", f.sent)
	}
	f.keys("enter", "   ", "enter")
	if len(f.sent) != 1 {
		t.Fatalf("pesan kosong terkirim: %q", f.sent)
	}
	f.keys("esc") // draf tetap ada saat pindah chat
	f.input.SetValue("draf budi")
	f.click("Keluarga", tea.MouseLeft)
	f.want("draf tidak ikut", false, "draf budi")
	f.click("Budi", tea.MouseLeft)
	f.want("draf kembali", true, "draf budi")

	// Gagal kirim: teksnya kembali ke kotak tulis.
	f.err = errors.New("tidak bisa tersambung")
	f.keys("i", "enter")
	f.want("gagal", true, "tidak bisa tersambung", "draf budi")
}

func TestMenuKlikKanan(t *testing.T) {
	f := start(t, 100, 20)
	f.click("Budi", tea.MouseLeft)
	f.click("pesan ke-245", tea.MouseRight)
	f.want("menu", true, "Balas", "Salin", "Info pesan")
	f.want("teks di belakang menu", false, "…┌", "…│")
	f.click("Balas", tea.MouseLeft)
	f.want("menu tertutup", false, "Info pesan")
	f.want("yang dibalas kelihatan", true, "Balas Budi")
	f.keys("oke", "enter")
	if f.sent[0] != budi+"|oke|B245" {
		t.Fatalf("sent = %q", f.sent)
	}
	f.click("pesan ke-244", tea.MouseRight)
	f.click("Info pesan", tea.MouseLeft)
	f.want("info", true, "62811", "B244")
	f.keys("esc")
	f.want("info tertutup", false, "B244")
	f.click("pesan ke-243", tea.MouseRight)
	f.keys("esc")
	f.want("Esc menutup menu", false, "Info pesan")
}

func TestCariDanLompat(t *testing.T) {
	f := start(t, 100, 20)
	f.keys("/", "ke-7", "enter")
	f.want("hasil", true, "pesan ke-7")
	f.click("pesan ke-75", tea.MouseLeft)
	f.want("melompat", true, "pesan ke-74", "pesan ke-75", "pesan ke-76")
	if f.sel != "B75" || len(f.msgs) > page {
		t.Fatalf("sel = %q, termuat %d", f.sel, len(f.msgs))
	}
	if len(f.read) != 0 {
		t.Fatal("pesan terbaru belum kelihatan, tapi sudah ditandai dibaca")
	}
	for range 40 {
		f.keys("pgdown")
	}
	f.want("scroll sampai terbaru", true, "pesan ke-249")
	f.keys("/", "zzzqqq", "enter")
	f.want("kosong", true, "tidak ketemu")
}

func TestIsiPesanTidakBisaMerusakLayar(t *testing.T) {
	f := start(t, 100, 20)
	f.DB.Save(store.Message{Chat: budi, Sender: budi, ID: "X", TS: time.Now().Unix(), Kind: "text", Text: "awal\x1b[2J\x1b]0;judul\x07akhir"})
	f.do(reloadMsg{})
	f.click("Budi", tea.MouseLeft)
	if raw := f.View().Content; strings.Contains(raw, "\x1b[2J") || strings.Contains(raw, "\x1b]0;") {
		t.Fatal("perintah terminal dari isi pesan ikut tercetak")
	}
	f.want("teksnya tetap ada", true, "awal", "akhir")
}

func TestSalinDanKutipan(t *testing.T) {
	f := start(t, 100, 20)
	var copied string
	f.copy = func(s string) error { copied = s; return nil }
	f.DB.Save(store.Message{Chat: budi, Sender: budi, ID: "Q", TS: time.Now().Unix(), Kind: "text", Text: "*tebal*\nbaris dua", QuotedID: "B3"})
	f.do(reloadMsg{})
	f.click("Budi", tea.MouseLeft)
	f.want("kutipan dari luar halaman yang dimuat", true, "┃ Budi: pesan ke-3")
	f.keys("k", "m", "j", "enter")
	if copied != "*tebal*\nbaris dua" {
		t.Fatalf("tersalin %q", copied)
	}
	f.want("kabar", true, "Disalin")
}

func TestAntreanKirim(t *testing.T) {
	f := start(t, 100, 20)
	f.click("Budi", tea.MouseLeft)
	f.startWriting()
	submit := func(s string) tea.Cmd {
		f.setInput(s)
		_, cmd := f.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
		return cmd
	}
	first := submit("satu")
	if submit("dua") != nil {
		t.Fatal("pesan kedua dikirim sebelum yang pertama selesai, urutannya bisa tertukar")
	}
	f.keys("esc", "q")
	f.want("peringatan keluar", true, "2 pesan belum terkirim")
	f.run(first)
	if fmt.Sprint(f.sent) != fmt.Sprint([]string{budi + "|satu|", budi + "|dua|"}) || len(f.outbox) != 0 {
		t.Fatalf("sent = %q", f.sent)
	}
}

func TestTempelTeksPanjang(t *testing.T) {
	f := start(t, 100, 20)
	f.click("Budi", tea.MouseLeft)
	f.keys("i")
	text := strings.TrimSpace(strings.Repeat("baris\n", 300))
	f.do(tea.PasteMsg{Content: text})
	if len(f.sent) != 0 {
		t.Fatal("tempelan langsung terkirim")
	}
	f.want("ujungnya kelihatan", true, "baris")
	f.keys("enter")
	if f.sent[0] != budi+"|"+text+"|" {
		t.Fatalf("terkirim %d huruf, mau %d", len(f.sent[0]), len(text))
	}
}

// Banyak terminal Windows mengirim Shift+Enter sebagai Enter biasa, dan Ctrl+Shift+C sebagai Ctrl+C.
func TestShiftYangHilang(t *testing.T) {
	f := start(t, 100, 20)
	f.click("Budi", tea.MouseLeft)
	f.shift = func() bool { return true }
	f.keys("i", "satu", "enter", "dua")
	if len(f.sent) != 0 || f.input.Value() != "satu\ndua" {
		t.Fatalf("sent = %q, isi kotak = %q", f.sent, f.input.Value())
	}
	if _, cmd := f.Update(tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl}); cmd != nil {
		t.Fatal("Ctrl+Shift+C menutup aplikasi")
	}
	f.want("petunjuk", true, "Blok teksnya dulu")
	f.shift = func() bool { return false }
	if _, cmd := f.Update(tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl}); cmd == nil {
		t.Fatal("Ctrl+C biasa tidak menutup aplikasi")
	}
}

// VS Code yang diatur untuk Shift+Enter mengirim ESC lalu Enter, yang terbaca sebagai Alt+Enter.
func TestShiftEnterVSCode(t *testing.T) {
	f := start(t, 100, 20)
	f.click("Budi", tea.MouseLeft)
	f.keys("i", "satu")
	f.do(tea.KeyPressMsg{Code: tea.KeyEnter, Mod: tea.ModAlt})
	f.keys("dua")
	if len(f.sent) != 0 || f.input.Value() != "satu\ndua" {
		t.Fatalf("sent = %q, isi kotak = %q", f.sent, f.input.Value())
	}
}

func TestAngkaPesanBaru(t *testing.T) {
	f := start(t, 100, 20)
	check := func(title, badge string) {
		t.Helper()
		if v := f.View(); v.WindowTitle != title || !strings.Contains(v.Content, green.Bold(true).Render(badge)) {
			t.Fatalf("judul = %q, mau %q dan angka %q\n%s", v.WindowTitle, title, badge, f.screen())
		}
	}
	check("(252) whatsli", " (250)") // termasuk yang di arsip
	f.click("Budi", tea.MouseLeft)
	check("(2) whatsli", " (1)")
	f.DB.Save(store.Message{Chat: grup, Sender: ani, ID: "G2", TS: time.Now().Unix(), Kind: "text", Text: "lagi"})
	f.do(reloadMsg{})
	check("(3) whatsli", " (2)")
}

func TestBlokPakaiMouse(t *testing.T) {
	f := start(t, 100, 20)
	copied := ""
	f.copy = func(s string) error { copied = s; return nil }
	long := "kalimat panjang " + strings.Repeat("kata ", 12) + "ujungnya"
	f.DB.Save(store.Message{Chat: budi, Sender: budi, ID: "L", TS: time.Now().Unix(), Kind: "text", Text: long})
	f.do(reloadMsg{})
	f.click("Budi", tea.MouseLeft)
	drag := func(x, y, x2, y2 int) {
		f.do(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
		f.do(tea.MouseMotionMsg{X: x2, Y: y2, Button: tea.MouseLeft})
		f.do(tea.MouseReleaseMsg{X: x2, Y: y2, Button: tea.MouseLeft})
	}
	ctrlC := tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl}

	x, y := f.at("pesan ke-249")
	drag(x+6, y, x+11, y)
	if !strings.Contains(f.View().Content, reverse.Render("ke-249")) {
		t.Fatal("yang diblok tidak kelihatan")
	}
	// Pesan baru datang saat masih memblok.
	f.DB.Save(store.Message{Chat: budi, Sender: budi, ID: "N", TS: time.Now().Unix() + 1, Kind: "text", Text: "menyela"})
	f.do(reloadMsg{})
	f.do(ctrlC)
	if copied != "ke-249" {
		t.Fatalf("tersalin %q", copied)
	}
	f.want("pesan yang tertahan muncul", true, "menyela", "Disalin")

	// Beberapa baris, ditarik dari bawah ke atas. Indentasi dan daftar chat tidak ikut.
	x, y = f.at("kalimat")
	x2, y2 := f.at("ujungnya")
	drag(x2+7, y2, x, y)
	f.do(ctrlC)
	if strings.ReplaceAll(copied, "\n", " ") != long {
		t.Fatalf("tersalin %q", copied)
	}
	if _, cmd := f.Update(ctrlC); cmd == nil {
		t.Fatal("setelah menyalin, Ctrl+C harus menutup lagi")
	}
}
