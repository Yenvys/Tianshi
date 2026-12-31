package tui

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"whatsli/internal/store"
)

// withStories menambah dua status Budi dan satu status Ani.
func withStories(t *testing.T) *fake {
	f := start(t, 100, 24)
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

func TestLihatStatus(t *testing.T) {
	f := withStories(t)
	f.want("daftar chat", true, "Status (3)", "Keluarga")
	f.want("status tidak bocor", false, "liburan", "Status Budi")
	f.click("Status (3)", tea.MouseLeft)
	f.want("halaman status", true, "Kembali", "Status gw", " Budi (2)", " ~Ani (1)")
	f.want("halaman status", false, "Keluarga", "Arsip")
	if len(f.read) != 0 {
		t.Fatal("dianggap dilihat cuma karena membuka daftarnya")
	}
	f.click("Budi (2)", tea.MouseLeft)
	f.want("status Budi", true, "Status Budi", "liburan", "[foto] pantai", "~Ani (1)")
	f.want("status Budi", false, "Budi (2)", "kerja")
	if fmt.Sprint(f.read) != "["+store.Story+budi+"]" || len(f.quiet) != 0 {
		t.Fatalf("read = %v, diam-diam = %v", f.read, f.quiet)
	}
	f.keys("esc", "esc")
	f.want("kembali", true, "Keluarga", "Status (1)")
}

func TestLihatStatusDiamDiam(t *testing.T) {
	f := withStories(t)
	f.click("Status (3)", tea.MouseLeft)
	f.err = errors.New("disk penuh")
	f.click("Kalau gw lihat: ketahuan", tea.MouseLeft)
	f.want("gagal disimpan", true, "Kalau gw lihat: ketahuan", "disk penuh")
	f.err = nil
	f.click("Kalau gw lihat: ketahuan", tea.MouseLeft)
	f.want("dimatikan", true, "Kalau gw lihat: diam-diam")
	f.wantDid("seen false", "seen false")
	f.click("Budi (2)", tea.MouseLeft)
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

func TestStatusOrangCumaBisaDilihat(t *testing.T) {
	f := withStories(t)
	f.click("Status (3)", tea.MouseLeft)
	f.click("Budi (2)", tea.MouseLeft)
	f.keys("i", "halo", "enter")
	if len(f.sent) != 0 || f.focus == onInput || f.input.Value() != "" {
		t.Fatalf("bisa menulis di status orang: %q", f.sent)
	}
	f.want("petunjuk", true, "cuma bisa dilihat")
	f.menu("pantai")
	f.want("menu", true, "Buka", "Info pesan", "Salin", "Simpan ke Downloads")
	f.want("menu", false, "Balas", "React", "Teruskan", "Sematkan", "Bintang", "Hapus", "Edit")
}

func TestPasangStatus(t *testing.T) {
	f := withStories(t)
	f.click("Status (3)", tea.MouseLeft)
	f.click("Status gw", tea.MouseLeft)
	f.keys("i")
	f.setInput(strings.Repeat("x", maxStory+1))
	f.keys("enter")
	f.want("kepanjangan", true, "maksimal 700")
	f.setInput("")
	f.keys("halo semua", "enter")
	if len(f.sent) != 0 {
		t.Fatal("status terpasang tanpa konfirmasi")
	}
	f.want("teksnya masih kelihatan saat ditanya", true, "Pasang, kelihatan ke kontak", "> halo semua")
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
	f.keys("esc", "pgup", "enter") // halaman status terbuka, tapi isi chat Budi masih di kanan
	f.menu("pesan ke-245", "Teruskan")
	f.want("pilih tujuan", true, "Pilih tujuan", "Keluarga")
	f.click("Status (3)", tea.MouseLeft)
	f.want("tetap di daftar chat", true, "Keluarga", "tidak bisa diteruskan ke status")
}
