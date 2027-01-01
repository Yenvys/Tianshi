package tui

import (
	"context"
	"errors"
	"fmt"
	"image"
	"maps"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/Yenvys/Tianshi/internal/store"
)

// withStories menambah dua status Budi dan satu status Ani.
func withStories(t *testing.T) *fake {
	f := start(t, 120, 24)
	now := time.Now().Unix()
	for i, x := range []store.Message{{Sender: budi, ID: "S1", Kind: "text", Text: "liburan"}, {Sender: budi, ID: "S2", Kind: "image", Text: "pantai"}, {Sender: ani, ID: "S3", Kind: "text", Text: "kerja"}} {
		x.Chat, x.TS, x.ExpiresTS = store.Story+x.Sender, now-60+int64(i), now+3600
		if err := f.DB.Save(x); err != nil {
			t.Fatal(err)
		}
	}
	f.do(reloadMsg{})
	return f
}

// tick menjalankan satu detak sebanyak n kali.
func (f *fake) tick(n int) {
	for range n {
		f.do(tickMsg{})
	}
}

func TestLihatStatus(t *testing.T) {
	f := withStories(t)
	f.want("daftar chat", true, "(3)", "Keluarga")
	f.want("status tidak bocor", false, "liburan", "Status Budi")
	f.click("Status", tea.MouseLeft)
	f.want("halaman status", true, "Status saya", "Budi", "2 status, 2 baru", pill(2), "~Ani", pill(1))
	f.want("halaman status", false, "Keluarga")
	if len(f.read) != 0 {
		t.Fatal("dianggap dilihat cuma karena membuka daftarnya")
	}
	f.click("Budi", tea.MouseLeft)
	f.want("satu per satu, mulai dari yang belum dilihat", true, "Status Budi", "liburan", "1 dari 2")
	f.want("satu per satu", false, "pantai", "kerja")
	if fmt.Sprint(f.seen) != "[S1]" || len(f.quiet) != 0 || f.unread() != 1 {
		t.Fatalf("ditandai sampai %v, diam-diam = %v, sisa %d", f.seen, f.quiet, f.unread())
	}
	f.keys("right")
	f.want("yang kedua", true, "pantai", "2 dari 2")
	f.want("yang kedua", false, "liburan")
	if fmt.Sprint(f.seen) != "[S1 S2]" || f.unread() != 0 {
		t.Fatalf("ditandai sampai %v, sisa %d", f.seen, f.unread())
	}
	f.keys("left")
	f.want("mundur", true, "liburan")
	f.keys("right", "right")
	f.want("lanjut ke orang berikutnya", true, "Status ~Ani", "kerja", "1 dari 1")
	f.keys("right")
	if f.chat != "" || f.focus != onList {
		t.Fatalf("setelah semua dilihat masih di %q", f.chat)
	}
	f.want("yang sudah dilihat", true, "sudah dilihat")
	f.click("Budi", tea.MouseLeft)
	f.want("dilihat ulang dari awal", true, "liburan")
	f.keys("esc")
	if f.chat != "" {
		t.Fatal("Esc tidak menutup status")
	}
	f.keys("esc")
	f.want("kembali", true, "Keluarga")
}

func TestStatusJalanSendiri(t *testing.T) {
	f := withStories(t)
	f.click("Status", tea.MouseLeft)
	f.click("Budi", tea.MouseLeft)
	f.tick(20)
	f.want("belum waktunya", true, "liburan")
	f.keys(" ")
	f.want("dijeda", true, "dijeda")
	f.tick(100)
	f.want("dijeda tetap di situ", true, "liburan")
	f.keys(" ")
	f.do(tea.BlurMsg{})
	f.tick(100)
	f.want("jendelanya tidak dilihat", true, "liburan")
	f.do(tea.FocusMsg{})
	f.tick(21)
	f.want("pindah sendiri setelah 5 detik", true, "pantai")

	// Klik di kiri mundur, di kanan maju.
	y := f.sy(8)
	at := func(x int) {
		f.do(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
		f.do(tea.MouseReleaseMsg{X: x, Y: y, Button: tea.MouseLeft})
	}
	at(f.paneX() + 3)
	f.want("klik kiri", true, "liburan")
	at(f.paneX() + f.paneW() - 3)
	f.want("klik kanan", true, "pantai")
}

func TestStatusVideo(t *testing.T) {
	f := withStories(t)
	now := time.Now().Unix()
	f.files = map[string]store.Media{"V": {W: 90, H: 160, Secs: 7}}
	f.DB.Save(store.Message{Chat: store.Story + ani, Sender: ani, ID: "V", Kind: "video", TS: now, ExpiresTS: now + 3600})
	f.do(reloadMsg{})
	played := 0
	f.frames = func(_ context.Context, _ string, fps, w, h int, show func(*image.NRGBA)) error {
		if fps > 0 {
			played++
		}
		show(image.NewNRGBA(image.Rect(0, 0, w, h)))
		return nil
	}
	f.sound = func(context.Context, string) error { return nil }
	f.click("Status", tea.MouseLeft)
	f.click("~Ani", tea.MouseLeft)
	f.keys("right")
	f.want("videonya", true, "2 dari 2")
	f.tick(1)
	if played != 1 || f.chat == store.Story+ani { // habis, jadi lanjut ke Budi
		t.Fatalf("video diputar %d kali, sekarang di %q", played, f.chat)
	}
}

func TestDaftarStatus(t *testing.T) {
	f := withStories(t)
	f.DB.SetUnread(store.Story+ani, 0)
	f.do(reloadMsg{})
	f.click("Status", tea.MouseLeft)
	if got := fmt.Sprint(f.rows[0].id == store.Story+gw, f.rows[1].face, f.rows[1].ring, f.rows[1].unread, f.rows[2].face, f.rows[2].unread, f.rows[3].id); got != fmt.Sprint(true, budi, 2, 2, ani, 0, rowPrivasi) {
		t.Fatalf("urutan: sendiri, belum dilihat, sudah dilihat, lalu setelan. Dapat %s", got)
	}
}

func TestLihatStatusDiamDiam(t *testing.T) {
	f := withStories(t)
	f.click("Status", tea.MouseLeft)
	f.click("Privasi status", tea.MouseLeft)
	f.click("Lihat status diam-diam", tea.MouseLeft)
	f.wantDid("seen false")
	f.click("Budi", tea.MouseLeft)
	if fmt.Sprint(f.quiet) != "["+store.Story+budi+"]" {
		t.Fatalf("diam-diam = %v", f.quiet)
	}
	// Centang biru di chat biasa tidak ikut berubah.
	f.keys("esc", "esc")
	f.click("Keluarga", tea.MouseLeft)
	if len(f.quiet) != 1 || f.read[len(f.read)-1] != grup {
		t.Fatalf("read = %v, diam-diam = %v", f.read, f.quiet)
	}
}

func TestSiapaYangBisaMelihatStatus(t *testing.T) {
	names := map[string]string{budi: "Budi", ani: "Ani", gw: "Anda", "62833@s.whatsapp.net": "~Orang Lain"}
	f := start(t, 120, 45)
	f.Names = func() (map[string]string, error) { return maps.Clone(names), nil }
	f.audience = store.Audience{Mode: store.AudienceExcept, List: []string{ani}}
	f.do(reloadMsg{})
	f.click("Status", tea.MouseLeft)
	f.click("Privasi status", tea.MouseLeft)
	f.want("yang sekarang", true, "● Semua kontak kecuali", "1 orang", "○ Hanya kontak tertentu")

	f.tap("Hanya kontak tertentu")
	f.want("kontak tersimpan saja, tanpa diri sendiri", true, "0 dipilih", "○ Ani", "○ Budi")
	f.want("kontak tersimpan saja, tanpa diri sendiri", false, "○ Gw", "Orang Lain")
	f.tap("Simpan")
	f.want("kosong", true, "Pilih minimal satu orang")
	f.wantDid()
	f.keys("/")
	f.want("pencarian di halaman ini", true, "Cari kontak:")
	f.keys("bud", "enter")
	f.want("tersaring", true, "○ Budi")
	f.want("tersaring", false, "○ Ani")
	f.tap("○ Budi")
	f.want("dipilih", true, "● Budi", "1 dipilih")
	f.err = errors.New("ditolak server")
	f.tap("Simpan")
	f.want("gagal: pilihannya tidak hilang", true, "ditolak server", "● Budi")
	f.err = nil
	f.tap("Simpan")
	f.wantDid(fmt.Sprint("audience ", f.audience), fmt.Sprint("audience ", store.Audience{Mode: store.AudienceOnly, List: []string{budi}}))
	f.want("kembali ke privasi", true, "● Hanya kontak tertentu", "1 orang")

	// Membuka untuk semua kontak ditanya dulu.
	f.tap("○ Semua kontak ")
	f.keys("enter")
	f.wantDid()
	f.tap("○ Semua kontak ")
	f.click("Ya, bagikan ke semua kontak", tea.MouseLeft)
	f.wantDid(fmt.Sprint("audience ", store.Audience{Mode: store.AudienceAll}))
	f.want("berubah", true, "● Semua kontak ")
}

func TestStatusOrangCumaBisaDilihat(t *testing.T) {
	f := withStories(t)
	f.click("Status", tea.MouseLeft)
	f.click("Budi", tea.MouseLeft)
	f.keys("i", "halo", "enter")
	if len(f.sent) != 0 || f.focus == onInput || f.input.Value() != "" {
		t.Fatalf("bisa menulis di status orang: %q", f.sent)
	}
	f.keys("esc", "right")
	f.want("petunjuk", true, "hanya dapat dilihat")
	f.menu("pantai")
	f.want("menu", true, "Info pesan", "Salin", "Simpan ke Downloads")
	f.want("menu", false, "Buka", "Balas", "React", "Teruskan", "Sematkan", "Bintang", "Hapus", "Edit")
}

func TestPasangStatus(t *testing.T) {
	f := withStories(t)
	f.click("Status", tea.MouseLeft)
	f.click("Status saya", tea.MouseLeft)
	f.keys("i")
	f.setInput(strings.Repeat("x", maxStory+1))
	f.keys("enter")
	f.want("kepanjangan", true, "maksimal 700")
	f.setInput("")
	f.keys("halo semua", "enter")
	if len(f.sent) != 0 {
		t.Fatal("status terpasang tanpa konfirmasi")
	}
	f.want("teksnya masih kelihatan saat ditanya", true, "Publikasikan ke kontak", "> halo semua")
	f.click("Batal", tea.MouseLeft)
	if len(f.sent) != 0 || f.input.Value() != "halo semua" {
		t.Fatalf("setelah batal: sent = %q, isi kotak = %q", f.sent, f.input.Value())
	}
	f.keys("enter", "enter")
	if want := store.Story + gw + "|halo semua|"; fmt.Sprint(f.sent) != "["+want+"]" || f.input.Value() != "" {
		t.Fatalf("sent = %q, mau %q", f.sent, want)
	}

	now := time.Now().Unix()
	f.DB.Save(store.Message{Chat: store.Story + gw, Sender: gw, FromMe: true, ID: "M", TS: now, ExpiresTS: now + 60, Kind: "text", Text: "punya gw", Status: store.StatusSent})
	f.do(reloadMsg{})
	f.keys("esc")
	f.menu("punya gw")
	f.want("menu", false, "Edit", "Teruskan")
	f.click("Hapus", tea.MouseLeft)
	f.click("Hapus untuk semua orang", tea.MouseLeft)
	f.wantDid("delete M true")
}

func TestTeruskanBukanKeStatus(t *testing.T) {
	f := withStories(t)
	f.click("Budi", tea.MouseLeft)
	f.click("Status", tea.MouseLeft) // isi chat Budi masih di kanan
	f.menu("pesan ke-245", "Teruskan")
	f.want("pilih tujuan", true, "pilih tujuan", "Keluarga")
	f.click("Status", tea.MouseLeft)
	f.want("tetap di daftar chat", true, "Keluarga", "tidak bisa diteruskan ke status")
}
