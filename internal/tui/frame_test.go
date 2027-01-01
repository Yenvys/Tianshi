package tui

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/Yenvys/tianshi/internal/store"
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
				if s := ansi.Strip(l); w == size[0] && (strings.HasSuffix(s, "║") || strings.HasSuffix(s, "╗") || strings.HasSuffix(s, "╣") || strings.HasSuffix(s, "╝")) {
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
	f.want("menu", true, "Chat", "Status", "Grup", "Kontak", "Setelan", "Keluar", "(251)", pill(1))
	f.want("isi arsip tidak bocor", false, "halo dari arsip")
	f.click("Arsip", tea.MouseLeft)
	f.want("arsip", true, "~Ani", "halo dari arsip")
	f.want("arsip", false, "Keluarga")
	f.click("Grup", tea.MouseLeft)
	f.want("grup", true, "Keluarga")
	f.want("grup", false, "Budi", "~Ani ")
	f.click("Kontak", tea.MouseLeft)
	f.want("kontak tersimpan saja", true, "Budi", "+62811", "Anda")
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
	f.want("Shift+Tab mundur", true, "Status saya")
}

func TestMenuIkon(t *testing.T) { // layar sedang: menunya tinggal ikon
	f := start(t, 100, 24)
	f.want("cuma ikon", false, "Setelan", "Keluar ")
	f.want("ikonnya utuh", true, pages[0].icon+" •", pages[5].icon, pages[6].icon) // titik: ada yang belum dibaca
	f.click("Arsip", tea.MouseLeft)
	f.want("arsip", true, "halo dari arsip")
	f = start(t, 60, 20)
	f.click("Arsip", tea.MouseLeft)
	f.click("halo dari arsip", tea.MouseLeft)
	f.want("layar sempit: chat menutupi daftar", true, "~Ani", "Ketik pesan")
	f.want("layar sempit: chat menutupi daftar", false, pages[2].icon)
}

func TestIsiDaftar(t *testing.T) {
	f := start(t, 120, 30)
	f.want("belum dibaca", true, "pesan ke-249", pill(250))
	f.DB.Save(store.Message{Chat: budi, Sender: gw, ID: "K", FromMe: true, TS: time.Now().Unix(), Kind: "image", Text: "liat\nini"})
	f.do(reloadMsg{})
	f.want("pesan terakhir", true, "~Ani: rapat jam 8", "Anda: [foto] liat ini")
	f.click("Anda: [foto]", tea.MouseLeft)
	if f.chat != budi {
		t.Fatalf("yang terbuka %q", f.chat)
	}
}

func TestSetelan(t *testing.T) {
	f := start(t, 120, 40)
	f.detail = store.About{Name: "Alfa", Text: "sibuk"}
	f.click("Setelan", tea.MouseLeft)
	f.want("profil di daftar dan langsung terbuka di kanan", true, "Alfa", "sibuk", "Privasi", "Nomor", "+62800")
	f.click("Privasi", tea.MouseLeft)
	f.want("privasi", true, "Centang biru", "Lihat status diam-diam", "Pemirsa status saya")
	f.err = errors.New("disk penuh")
	f.click("Centang biru", tea.MouseLeft)
	f.want("gagal disimpan", true, "disk penuh")
	if !f.Receipts {
		t.Fatal("berubah padahal gagal disimpan")
	}
	f.err = nil
	f.click("Centang biru", tea.MouseLeft)
	f.wantDid("receipts false", "receipts false")
	f.click("Lihat status diam-diam", tea.MouseLeft)
	f.wantDid("seen false")
	if f.Receipts || f.Seen {
		t.Fatal("tidak berubah")
	}
	f.click("Chat", tea.MouseLeft)
	f.want("halamannya ikut tertutup", false, "Lihat status diam-diam")
	f.click("Budi", tea.MouseLeft)
	if fmt.Sprint(f.quiet) != "["+budi+"]" {
		t.Fatalf("centang biru masih terkirim: %v", f.quiet)
	}

	// Lewat keyboard: pindah baris mengganti halamannya, Enter masuk, Esc keluar lagi.
	f.keys("esc", "s")
	f.want("profil", true, "Nomor")
	f.keys("j")
	f.want("privasi", true, "Centang biru")
	f.keys("enter", "enter")
	f.wantDid("receipts true")
	f.keys("esc", "k")
	f.want("kembali ke daftar", true, "Nomor")

	// Layar sempit cuma muat satu: daftarnya, atau halamannya.
	f = start(t, 60, 30)
	f.keys("s")
	f.want("daftar", false, "Nomor")
	f.keys("j", "enter")
	f.want("halaman", true, "Centang biru")
	f.click("Kembali", tea.MouseLeft)
	f.want("daftar lagi", false, "Centang biru")
	f.want("daftar lagi", true, "Privasi")
}

// Isi halaman Tentang yang dulu sekarang ada di samping judul.
func TestKepalaDanKeluar(t *testing.T) {
	f := start(t, 160, 45)
	head := strings.Join(strings.Split(f.screen(), "\n")[:f.headH()], "\n")
	for _, s := range []string{"WhatsApp Terminal Client", "Versi 9.9", "252 pesan"} {
		if !strings.Contains(head, s) {
			t.Fatalf("%q tidak ada di samping judul\n%s", s, head)
		}
	}
	if strings.Contains(head, "+62800") {
		t.Fatalf("nomor telepon seharusnya disembunyikan dari header\n%s", head)
	}
	f.want("sudah tidak perlu halamannya", false, "Tentang")
	x, y := f.at("Keluar ")
	_, cmd := f.Update(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
	if !quits(cmd) {
		t.Fatal("tidak keluar")
	}

	// Pesan yang belum terkirim: sekali klik cuma memperingatkan.
	f = start(t, 160, 45)
	f.outbox = []sentMsg{{}}
	for i, want := range []bool{false, true} {
		if _, cmd = f.Update(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft}); quits(cmd) != want {
			t.Fatalf("klik ke-%d: keluar = %v", i+1, !want)
		}
	}
}

func TestKeluarLogout(t *testing.T) {
	calls := 0
	var outErr error
	f := start(t, 160, 45)
	f.Logout = func() error {
		calls++
		return outErr
	}

	x, y := f.at("Keluar ")
	f.Update(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
	f.want("pilihan keluar", true, "Tutup aplikasi", "Logout (ganti sesi)", "Batal")

	// Tutup aplikasi tidak memanggil Logout.
	f.click("Tutup aplikasi", tea.MouseLeft)
	if calls != 0 {
		t.Fatalf("Logout terpanggil saat Tutup aplikasi: %d", calls)
	}

	// Gagal logout: tampilkan error, tetap terbuka.
	outErr = errors.New("offline")
	f.Update(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
	f.click("Logout (ganti sesi)", tea.MouseLeft)
	f.want("konfirmasi logout", true, "Ya, keluar & hapus sesi", "Batal")
	_, cmd := f.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if calls != 0 || f.popup != nil {
		t.Fatalf("Enter harusnya memilih Batal (calls=%d)", calls)
	}
	f.Update(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
	f.click("Logout (ganti sesi)", tea.MouseLeft)
	px, py := f.at("Ya, keluar & hapus sesi")
	_, cmd = f.Update(tea.MouseClickMsg{X: px, Y: py, Button: tea.MouseLeft})
	if cmd == nil {
		t.Fatal("logout tidak mengembalikan perintah")
	}
	if _, q := f.Update(cmd()); quits(q) || calls != 1 || f.loggingOut {
		t.Fatalf("gagal logout seharusnya tidak keluar (calls=%d, loggingOut=%v)", calls, f.loggingOut)
	}
	f.want("pesan gagal", true, "offline")

	// Berhasil logout: keluar dari TUI.
	outErr = nil
	f.Update(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
	f.click("Logout (ganti sesi)", tea.MouseLeft)
	px, py = f.at("Ya, keluar & hapus sesi")
	_, cmd = f.Update(tea.MouseClickMsg{X: px, Y: py, Button: tea.MouseLeft})
	_, q := f.Update(cmd())
	if !quits(q) || calls != 2 {
		t.Fatalf("logout berhasil seharusnya keluar (quits=%v, calls=%d)", quits(q), calls)
	}
}

func TestMenuKlikKananChat(t *testing.T) {
	f := start(t, 160, 45)
	var log []string
	f.PinChat = func(chat string, on bool) error {
		log = append(log, fmt.Sprintf("pin %s %v", chat, on))
		return f.DB.SetPinned(chat, on)
	}
	f.ArchiveChat = func(chat string, on bool) error {
		log = append(log, fmt.Sprintf("archive %s %v", chat, on))
		if err := f.DB.SetArchived(chat, on); err != nil {
			return err
		}
		if on {
			return f.DB.SetPinned(chat, false)
		}
		return nil
	}
	f.DeleteChat = func(chat string) error {
		log = append(log, "delete "+chat)
		return f.DB.DeleteChat(chat)
	}
	f.Blocked = func() (map[string]bool, error) {
		return map[string]bool{budi: true}, nil
	}
	f.SetBlocked = func(chat string, on bool) error {
		log = append(log, fmt.Sprintf("block %s %v", chat, on))
		return nil
	}

	// Baris Arsip tidak punya menu klik kanan.
	f.click("Arsip", tea.MouseRight)
	if f.popup != nil {
		t.Fatal("baris Arsip tidak seharusnya membuka menu")
	}

	// Klik kanan Budi: harus tampil Lihat kontak, Sematkan, Arsipkan chat, Blokir (lalu Buka blokir setelah blocklist masuk), Hapus chat.
	f.do(blockedMsg{list: map[string]bool{budi: true}})
	f.blockLoaded = true
	f.click("Budi", tea.MouseRight)
	f.want("menu kontak", true, "Lihat kontak", "Sematkan", "Arsipkan chat", "Buka blokir", "Hapus chat")

	// Sematkan chat
	px, py := f.at("Sematkan")
	_, cmd := f.Update(tea.MouseClickMsg{X: px, Y: py, Button: tea.MouseLeft})
	f.Update(cmd())
	f.want("disematkan", true, "Chat disematkan")

	// Sekarang berubah jadi Lepas sematan; coba Buka blokir
	f.click("Budi", tea.MouseRight)
	f.want("sudah disematkan", true, "Lepas sematan")
	px, py = f.at("Buka blokir")
	_, cmd = f.Update(tea.MouseClickMsg{X: px, Y: py, Button: tea.MouseLeft})
	f.Update(cmd())
	f.want("buka blokir", true, "Blokir dibuka")

	// Blokir lagi butuh konfirmasi, default Batal
	f.click("Budi", tea.MouseRight)
	f.click("Blokir", tea.MouseLeft)
	f.want("konfirmasi blokir", true, "Ya, blokir", "Batal")
	f.keys("enter")
	if f.popup != nil {
		t.Fatal("Enter seharusnya memilih Batal")
	}

	// Klik kanan grup: Info grup, tanpa opsi Blokir
	f.click("Keluarga", tea.MouseRight)
	f.want("menu grup", true, "Info grup", "Sematkan", "Arsipkan chat", "Hapus chat")
	f.want("grup tidak bisa diblokir", false, "Blokir", "Buka blokir")

	// Buka Budi lalu Hapus chat lewat konfirmasi
	f.click("Budi", tea.MouseLeft)
	f.click("Budi", tea.MouseRight)
	f.click("Hapus chat", tea.MouseLeft)
	f.want("konfirmasi hapus chat", true, "Ya, hapus chat", "Batal")
	px, py = f.at("Ya, hapus chat")
	_, cmd = f.Update(tea.MouseClickMsg{X: px, Y: py, Button: tea.MouseLeft})
	f.Update(cmd())
	f.want("chat terhapus", true, "Chat dihapus")
	if f.chat != "" {
		t.Fatalf("chat yang dihapus masih terbuka: %q", f.chat)
	}
	if got := strings.Join(log, "\n"); got != "pin "+budi+" true\nblock "+budi+" false\ndelete "+budi {
		t.Fatalf("aksi = %q", got)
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
	hasBraille := func(f *fake) bool {
		return strings.ContainsFunc(f.pane(), func(r rune) bool { return r > 0x2800 && r <= 0x28ff })
	}
	f := start(t, 120, 30)
	f.want("belum ada chat", true, "Selamat datang di Tianshi", "Pilih chat")
	if !hasBraille(f) {
		t.Fatal("kompasnya tidak ada")
	}
	f.click("Budi", tea.MouseLeft)
	f.want("chat terbuka", false, "Pilih chat")
	// Wallpaper tetap ada tapi hanya dengan nada redup (wallTones), tidak memakai nada terang.
	pane := f.pane()
	for _, bright := range tones[4:] {
		if strings.Contains(pane, bright) {
			t.Fatalf("ornamen terang %q masih muncul di area chat", bright)
		}
	}
	if f = start(t, 80, 20); hasBraille(f) {
		t.Fatalf("dipaksakan di layar kecil\n%s", f.screen())
	}
}

// Terminal lama menghitung emoji gabungan per bagian: 🙏🏻 jadi 4 kolom, bukan 2. Baris yang memuatnya tidak boleh bergeser.
func TestLebarEmojiGabungan(t *testing.T) {
	f := start(t, 120, 40)
	all := "❤️ 🙏🏻 👨‍👩‍👧 ❤️‍🔥 👁️‍🗨️ 1️⃣ 🇮🇩 🤷🏻‍♂️ 😀 selesai"
	f.DB.Save(store.Message{Chat: budi, Sender: budi, ID: "E", TS: time.Now().Unix(), Kind: "text", Text: all})
	f.do(reloadMsg{})
	f.click("Budi", tea.MouseLeft)
	for i, s := range strings.Split(f.View().Content, "\n") {
		if a, b := ansi.StringWidth(s), ansi.StringWidthWc(s); a != b {
			t.Errorf("baris %d: %d kolom, di terminal lama %d: %q", i, a, b, ansi.Strip(s))
		}
	}
	f.want("tetap terbaca", true, "🙏", "👨", "selesai")
	f.do(tea.ModeReportMsg{Mode: ansi.ModeUnicodeCore, Value: ansi.ModeReset})
	f.want("terminal baru menampilkan apa adanya", true, all)
}
