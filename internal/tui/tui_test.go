package tui

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/Yenvys/Tianshi/internal/store"
)

const budi, ani, grup, gw = "62811@s.whatsapp.net", "62822@s.whatsapp.net", "1@g.us", "62800@s.whatsapp.net"

type fake struct {
	*model
	t     *testing.T
	sent  []string
	read  []string
	quiet []string // dibaca tanpa memberi tahu pengirimnya
	did   []string
	raw   []string // yang ditulis langsung ke terminal
	err   error
	pick  string // file yang dipilih di jendela Windows
	photo string // file foto profil, sama untuk semua orang
	files map[string]store.Media

	detail store.About
	asked  int      // berapa kali detail diambil
	gone   error    // jawaban saat mengambil detail
	seen   []string // sampai pesan mana ditandai dibaca
	faces  []string // foto profil yang diminta
	ticks  int      // berapa kali detak berikutnya dipesan

	audience store.Audience // siapa yang bisa melihat status kita, menurut server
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
	var many []store.Message
	for i := range 250 {
		many = append(many, store.Message{Chat: budi, Sender: budi, ID: fmt.Sprintf("B%d", i), TS: now - 1000 + int64(i), Kind: "text", Text: fmt.Sprintf("pesan ke-%d", i)})
	}
	if err := db.SaveHistory(store.Chat{JID: budi, Unread: 250}, many, nil); err != nil {
		t.Fatal(err)
	}
	add(grup, ani, "G1", "rapat jam 8", now-10)
	add(ani, ani, "A1", "halo dari arsip", now-5)
	db.SetName(grup, "Keluarga")
	db.SetArchived(ani, true)

	f := &fake{t: t, audience: store.Audience{Mode: store.AudienceAll}}
	f.model, err = newModel(Backend{
		DB:    db,
		Names: func() (map[string]string, error) { return map[string]string{budi: "Budi", ani: "~Ani", gw: "Anda"}, nil },
		Alias: func(user string) string {
			if user == "777000" {
				return ani
			}
			return user + "@lid"
		},
		Audience: func() (store.Audience, error) { return f.audience, f.err },
		SetAudience: func(a store.Audience) error {
			f.did = append(f.did, fmt.Sprint("audience ", a))
			if f.err == nil {
				f.audience = a
			}
			return f.err
		},
		Send: func(chat, text, reply string) error {
			f.sent = append(f.sent, chat+"|"+text+"|"+reply)
			return f.err
		},
		MarkRead: func(chat, upto string, notify bool) error {
			if f.seen = append(f.seen, upto); upto != "" {
				newer := 0
				list, _ := db.Unread(chat)
				for i, x := range list {
					if x.ID == upto {
						newer = len(list) - 1 - i
					}
				}
				f.read = append(f.read, chat)
				if !notify {
					f.quiet = append(f.quiet, chat)
				}
				return db.SetUnread(chat, newer)
			}
			if !notify {
				f.quiet = append(f.quiet, chat)
			}
			f.read = append(f.read, chat)
			return db.MarkRead(chat)
		},
		Receipts:    true,
		Seen:        true,
		SetSeen:     func(on bool) error { f.did = append(f.did, fmt.Sprint("seen ", on)); return f.err },
		SetReceipts: func(on bool) error { f.did = append(f.did, fmt.Sprint("receipts ", on)); return f.err },
		Version:     "9.9",
		Online:      func() bool { return true },
		Me:          gw,
		React: func(chat, id, emoji string) error {
			f.did = append(f.did, "react "+id+" "+emoji)
			return db.React(chat, store.Reaction{ID: id, Sender: gw, Emoji: emoji, TS: time.Now().UnixMilli()})
		},
		Pin: func(chat, id string, d time.Duration) error {
			f.did = append(f.did, fmt.Sprint("pin ", id, " ", d))
			return db.Pin(chat, id, int64(d))
		},
		Star: func(chat, id string, on bool) error {
			f.did = append(f.did, fmt.Sprint("star ", id, " ", on))
			return db.Star(chat, id, on)
		},
		Edit: func(chat, id, text string) error { f.did = append(f.did, "edit "+id+" "+text); return f.err },
		Delete: func(chat, id string, all bool) error {
			f.did = append(f.did, fmt.Sprint("delete ", id, " ", all))
			return db.Delete(chat, id)
		},
		SendFile: func(chat, reply string, o Outgoing) error {
			f.sent = append(f.sent, fmt.Sprintf("%s|%s|%s %q asli=%v sekali=%v|%s", chat, filepath.Base(o.Path), o.Kind, o.Caption, o.Full, o.Once, reply))
			return f.err
		},
		PickFile: func() (string, error) { return f.pick, nil },
		About: func(string) (store.About, error) {
			f.asked++
			return f.detail, errors.Join(f.err, f.gone)
		},
		Rename: func(chat, name string) error {
			f.did = append(f.did, "rename "+chat+" "+name)
			return db.SetName(chat, name)
		},
		SetMember: func(chat, who string, in bool) error {
			f.did = append(f.did, fmt.Sprint("member ", chat, " ", who, " ", in))
			return f.err
		},
		Media: func(chat, id string) (store.Media, error) { return f.files[id], nil },
		Fetch: func(_ context.Context, chat, id string, ask bool) (string, error) { return "file-" + id, f.err },
		Avatar: func(_ context.Context, jid string, full bool) (string, error) {
			f.faces = append(f.faces, fmt.Sprint(jid, " ", full))
			return f.photo, f.err
		},
		SetName:  func(s string) error { f.did = append(f.did, "nama "+s); return f.err },
		SetInfo:  func(s string, d time.Duration) error { f.did = append(f.did, fmt.Sprintf("info %s %s", s, d)); return f.err },
		SetPhoto: func(s string) error { f.did = append(f.did, "foto "+filepath.Base(s)); return f.err },
		Leave:    func(chat string) error { f.did = append(f.did, "leave "+chat); return f.err },
		Forward:  func(chat, id, to string) error { f.did = append(f.did, "forward "+id+" "+to); return nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	f.shift, f.vscode = func() bool { return false }, false // jangan bergantung pada keyboard dan terminal asli
	f.after = func(time.Duration, func(time.Time) tea.Msg) tea.Cmd { f.ticks++; return nil }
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
	case sentMsg, markedMsg, doneMsg, playMsg, pickedMsg, aboutMsg, picMsg, faceMsg, photoMsg, selfMsg, audienceMsg, photoPickedMsg:
		f.do(m)
	case tea.RawMsg:
		f.raw = append(f.raw, fmt.Sprint(m.Msg))
	default:
		if m == tea.ClearScreen() {
			f.raw = append(f.raw, "bersihkan")
		}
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
		case "left":
			f.do(tea.KeyPressMsg{Code: tea.KeyLeft})
		case "right":
			f.do(tea.KeyPressMsg{Code: tea.KeyRight})
		case "tab":
			f.do(tea.KeyPressMsg{Code: tea.KeyTab})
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

// pane adalah isi chat saja, tanpa daftar yang memuat pesan yang sama.
func (f *fake) pane() string {
	var out []string
	lines := strings.Split(f.screen(), "\n")
	for y := range f.h - 1 {
		out = append(out, ansi.Cut(lines[f.sy(y)], f.paneX(), f.paneX()+f.paneW()))
	}
	return strings.Join(out, "\n")
}

// atPane seperti at, tapi cuma mencari di isi chat.
func (f *fake) atPane(text string) (x, y int) {
	f.t.Helper()
	for y, l := range strings.Split(f.pane(), "\n") {
		if i := strings.Index(l, text); i >= 0 {
			return f.paneX() + ansi.StringWidth(l[:i]), f.sy(y)
		}
	}
	f.t.Fatalf("%q tidak ada di isi chat\n%s", text, f.screen())
	return 0, 0
}

// pill adalah angka belum dibaca di daftar.
func pill(n int) string { return fmt.Sprintf("\ue0b6%d\ue0b4", n) }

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
	f := start(t, 120, 20)
	f.want("awal", true, pill(1), "Keluarga", "Budi", "1 chat")
	f.want("isi arsip tidak bocor", false, "halo dari arsip")
	if f.cur == rowArsip {
		t.Fatal("yang tersorot pertama harus chat, bukan arsip")
	}
	f.click("Arsip", tea.MouseLeft)
	f.want("di arsip", true, "~Ani", pill(1))
	f.want("di arsip", false, "Keluarga")
	f.keys("esc")
	f.want("kembali", true, "Keluarga")
	f.click("Arsip", tea.MouseLeft)
	f.click("← Arsip", tea.MouseLeft)
	f.want("kembali lewat judulnya", true, "Keluarga")
	f.DB.SetArchived(ani, false)
	f.do(reloadMsg{})
	f.want("arsip kosong tidak perlu baris", false, "Arsip")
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
	before := f.pane()
	f.DB.Save(store.Message{Chat: budi, Sender: budi, ID: "X", TS: time.Now().Unix(), Kind: "text", Text: "baru\ndua baris"})
	f.do(reloadMsg{})
	body := func(s string) string { return fmt.Sprint(strings.Split(s, "\n")[:1+f.bodyH()]) }
	if body(before) != body(f.pane()) {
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
	f.want("kutipan dari luar halaman yang dimuat", true, "▎Budi", "▎pesan ke-3")
	f.keys("k", "m", "j", "j", "enter")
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
	f.want("petunjuk", true, "Sorot teks dengan mouse")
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
		if v := f.View(); v.WindowTitle != title || !strings.Contains(f.screen(), badge) {
			t.Fatalf("judul = %q, mau %q dan angka %q\n%s", v.WindowTitle, title, badge, f.screen())
		}
	}
	check("(252) Tianshi", pill(250)) // termasuk yang di arsip
	f.click("Budi", tea.MouseLeft)
	check("(2) Tianshi", pill(1))
	f.DB.Save(store.Message{Chat: grup, Sender: ani, ID: "G2", TS: time.Now().Unix(), Kind: "text", Text: "lagi"})
	f.do(reloadMsg{})
	check("(3) Tianshi", pill(2))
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
	if !strings.Contains(f.View().Content, pick.Render("ke-249")) {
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

// menu membuka menu klik kanan sebuah pesan lalu memilih isinya satu per satu.
func (f *fake) menu(text string, picks ...string) {
	f.t.Helper()
	x, y := f.atPane(text)
	f.do(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseRight})
	for _, p := range picks {
		f.click(p, tea.MouseLeft)
	}
}

func (f *fake) wantDid(want ...string) {
	f.t.Helper()
	if fmt.Sprint(f.did) != fmt.Sprint(want) {
		f.t.Fatalf("did = %q, mau %q\n%s", f.did, want, f.screen())
	}
	f.did = nil
}

func TestReaksi(t *testing.T) {
	f := start(t, 100, 24)
	f.click("Budi", tea.MouseLeft)
	f.DB.React(budi, store.Reaction{ID: "B245", Sender: budi, Emoji: "👍", TS: 1})
	f.menu("pesan ke-245", "React")
	f.want("belum ada yang bisa dicabut", false, "Cabut reaksi")
	f.click("👍", tea.MouseLeft)
	f.wantDid("react B245 👍")
	f.want("jumlahnya digabung", true, "👍 2")
	f.menu("pesan ke-245", "Info pesan")
	f.want("siapa saja", true, "👍 Budi", "👍 Anda")
	f.keys("esc")
	f.menu("pesan ke-245", "React", "Cabut reaksi")
	f.wantDid("react B245 ")
}

func TestBintangDanSematan(t *testing.T) {
	f := start(t, 100, 24)
	f.click("Budi", tea.MouseLeft)
	f.menu("pesan ke-245", "Bintang")
	f.want("tanda bintang", true, "pesan ke-245  ★")
	f.menu("pesan ke-245", "Hapus bintang")
	f.menu("pesan ke-246", "Sematkan", "7 hari")
	f.want("tanda sematan", true, "pesan ke-246  [disematkan]")
	f.menu("pesan ke-246", "Lepas sematan")
	f.want("tanda sematan hilang", false, "[disematkan]")
	f.wantDid("star B245 true", "star B245 false", "pin B246 168h0m0s", "pin B246 0s")
}

func TestHapus(t *testing.T) {
	f := start(t, 100, 24)
	now := time.Now().Unix()
	f.DB.Save(store.Message{Chat: budi, Sender: gw, FromMe: true, ID: "M1", TS: now, Kind: "text", Text: "punya gw", Status: store.StatusSent})
	f.DB.Save(store.Message{Chat: budi, Sender: gw, FromMe: true, ID: "M2", TS: now - 7*86400, Kind: "text", Text: "minggu lalu", Status: store.StatusSent})
	f.click("Budi", tea.MouseLeft)
	f.menu("pesan ke-245", "Hapus")
	f.want("pesan orang lain", false, "semua orang")
	f.keys("enter") // yang tersorot Batal, jadi Enter dua kali tidak menghapus apa pun
	f.wantDid()
	f.menu("pesan ke-245", "Hapus", "Hapus untuk saya")
	f.want("hilang dari layar", false, "pesan ke-245")
	f.menu("punya gw", "Hapus", "Hapus untuk semua orang")
	f.wantDid("delete B245 false", "delete M1 true")
}

func TestTeruskan(t *testing.T) {
	f := start(t, 100, 24)
	f.click("Budi", tea.MouseLeft)
	f.read = nil
	f.menu("pesan ke-245", "Teruskan")
	f.want("petunjuk", true, "pilih tujuan")
	f.click("Keluarga", tea.MouseLeft)
	f.wantDid() // harus dikonfirmasi dulu
	f.click("Teruskan ke Keluarga", tea.MouseLeft)
	f.wantDid("forward B245 " + grup)
	if f.chat != budi || len(f.read) != 0 {
		t.Fatal("chat tujuan ikut terbuka")
	}
	f.menu("pesan ke-245", "Teruskan")
	f.keys("esc")
	f.click("Keluarga", tea.MouseLeft)
	if f.wantDid(); f.chat != grup {
		t.Fatal("setelah dibatalkan, klik harus membuka chat lagi")
	}
}

func TestEdit(t *testing.T) {
	f := start(t, 100, 24)
	now := time.Now().Unix()
	own := func(chat, id, text string, ts int64, status int) {
		f.DB.Save(store.Message{Chat: chat, Sender: gw, FromMe: true, ID: id, TS: ts, Kind: "text", Text: text, Status: status})
	}
	own(budi, "M1", "salah ketik", now, store.StatusSent)
	own(grup, "M2", "sudah lama", now-16*60, store.StatusSent)
	own(budi, "M3", "gagal ini", now, store.StatusFailed)
	for _, text := range []string{"sudah lama", "pesan ke-249", "gagal ini"} {
		chat := budi
		if text == "sudah lama" {
			chat = grup
		}
		f.open(chat)
		f.menu(text)
		f.want(text, false, "Edit")
		f.keys("esc")
	}
	f.keys("i", "draf", "esc")
	f.menu("salah ketik", "Edit")
	if f.input.Value() != "salah ketik" {
		t.Fatalf("isi kotak = %q", f.input.Value())
	}
	f.keys("!", "enter")
	f.wantDid("edit M1 salah ketik!")
	if f.input.Value() != "draf" || len(f.sent) != 0 {
		t.Fatalf("draf = %q, sent = %q", f.input.Value(), f.sent)
	}
	f.menu("salah ketik", "Edit")
	f.keys("esc")
	if f.wantDid(); f.input.Value() != "draf" {
		t.Fatalf("setelah batal, draf = %q", f.input.Value())
	}
	f.err = errors.New("ditolak server")
	f.menu("salah ketik", "Edit")
	f.keys("?", "enter")
	f.want("gagal", true, "ditolak server")
	if f.input.Value() != "salah ketik?\ndraf" {
		t.Fatalf("teks yang gagal hilang, isi kotak = %q", f.input.Value())
	}
}

// Pesan sendiri menempel di kanan, orang lain di kiri.
func TestGelembungKiriKanan(t *testing.T) {
	f := start(t, 120, 30)
	f.DB.Save(store.Message{Chat: budi, Sender: gw, FromMe: true, ID: "M", TS: time.Now().Unix(), Kind: "text", Text: "dari gw", Status: store.StatusRead})
	f.click("Budi", tea.MouseLeft)
	left, _ := f.atPane("pesan ke-249")
	right, y := f.atPane("dari gw")
	if left > f.paneX()+3 || right < f.paneX()+f.paneW()/2 {
		t.Fatalf("orang lain di kolom %d, gw di kolom %d\n%s", left, right, f.screen())
	}
	line := strings.TrimRight(ansi.Cut(strings.Split(f.screen(), "\n")[y], f.paneX(), f.paneX()+f.paneW()), " ▘") // ▘ ekornya
	if !strings.HasSuffix(line, "✓✓") || ansi.StringWidth(line) < f.paneW()-4 {
		t.Fatalf("centangnya tidak di ujung kanan: %q", line)
	}
	f.want("chat pribadi tidak perlu nama", false, "Budi  pesan")
	f.click("Keluarga", tea.MouseLeft)
	_, name := f.atPane("~Ani")
	if _, text := f.atPane("rapat jam 8"); text != name+1 {
		t.Fatalf("nama pengirim di grup ada di baris %d, isinya di %d", name, text)
	}
}

func TestSalinBeberapaGelembung(t *testing.T) {
	f := start(t, 120, 30)
	copied := ""
	f.copy = func(s string) error { copied = s; return nil }
	f.click("Budi", tea.MouseLeft)
	x, y := f.atPane("pesan ke-247")
	x2, y2 := f.atPane("pesan ke-249")
	f.do(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
	f.do(tea.MouseMotionMsg{X: x2 + 11, Y: y2, Button: tea.MouseLeft})
	f.do(tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl})
	if copied != "pesan ke-247\npesan ke-248\npesan ke-249" {
		t.Fatalf("tersalin %q", copied) // jam dan jarak antargelembung tidak ikut
	}
}

// Ujung gelembung dibulatkan dengan setengah baris di atas dan bawahnya, kecuali di layar pendek.
func TestUjungGelembung(t *testing.T) {
	for _, tc := range []struct {
		h     int
		round bool
	}{{40, true}, {20, false}} {
		f := start(t, 120, tc.h)
		f.click("Budi", tea.MouseLeft)
		x, y := f.atPane("pesan ke-248")
		lines := strings.Split(f.screen(), "\n")
		above, below := ansi.Cut(lines[y-1], x, x+5), ansi.Cut(lines[y+1], x, x+5)
		if (above == "▄▄▄▄▄" && below == "▀▀▀▀▀") != tc.round {
			t.Errorf("tinggi %d: atas %q bawah %q\n%s", tc.h, above, below, f.screen())
		}
		f.do(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
		f.do(tea.MouseReleaseMsg{X: x, Y: y, Button: tea.MouseLeft})
		if s := strings.Split(f.screen(), "\n")[y]; ansi.Cut(s, x-2, x-1) != "▐" {
			t.Errorf("tinggi %d: yang dipilih tidak ditandai: %q", tc.h, s)
		}
	}
}

func TestTagJadiNama(t *testing.T) {
	f := start(t, 120, 40)
	copied := ""
	f.copy = func(s string) error { copied = s; return nil }
	f.DB.Save(store.Message{Chat: grup, Sender: ani, ID: "T", TS: time.Now().Unix(), Kind: "text", Text: "@62811 sama @777000 jangan lupa"})
	f.do(reloadMsg{})
	f.want("di daftar", true, "~Ani: @Budi sama")
	f.click("Keluarga", tea.MouseLeft)
	f.atPane("@Budi sama @~Ani jangan lupa")
	if !strings.Contains(f.View().Content, tagS.Render("@Budi")) {
		t.Fatal("tagnya tidak berwarna")
	}
	f.menu("jangan lupa", "Salin")
	if copied != "@Budi sama @~Ani jangan lupa" {
		t.Fatalf("tersalin %q", copied)
	}
}
