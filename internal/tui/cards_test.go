package tui

import (
	"context"
	"fmt"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/Yenvys/Tianshi/internal/store"
)

func TestIkonArsipTanpaLatar(t *testing.T) {
	f := start(t, 120, 30)
	top, bottom := f.badge(row{id: rowArsip, name: "Arsip"}, faint)
	if strings.Contains(top, "48;2;47;43;86") || strings.Contains(bottom, "▀") {
		t.Fatalf("ikon arsip masih punya kotak latar: %q %q", top, bottom)
	}
	topP, bottomP := f.badge(row{id: rowPrivasi, name: "Privasi"}, faint)
	if strings.Contains(topP, "48;2;47;43;86") || strings.Contains(bottomP, "▀") {
		t.Fatalf("ikon privasi masih punya kotak latar: %q %q", topP, bottomP)
	}
}

func TestSiluetGrupDiDalamLingkaran(t *testing.T) {
	img := drawFace(nil, true, 120, 120, 0, 0)
	r, g, b, _ := cTile.RGBA()
	tile := color.NRGBA{uint8(r >> 8), uint8(g >> 8), uint8(b >> 8), 255}
	for _, pt := range [][2]int{{12, 60}, {108, 60}, {60, 108}, {24, 96}, {96, 96}} {
		if got := img.NRGBAAt(pt[0], pt[1]); got != tile {
			t.Errorf("siluet grup meluap ke tepi (%d,%d): %v, mau %v", pt[0], pt[1], got, tile)
		}
	}
	if got := img.NRGBAAt(60, 52); got == tile || got.A == 0 {
		t.Errorf("kepala tengah grup tidak tergambar: %v", got)
	}
	if got := img.NRGBAAt(33, 55); got == tile || got.A == 0 {
		t.Errorf("kepala kiri grup tidak tergambar: %v", got)
	}
	if got := img.NRGBAAt(87, 55); got == tile || got.A == 0 {
		t.Errorf("kepala kanan grup tidak tergambar: %v", got)
	}
}

func TestDaftarPesanDisematkan(t *testing.T) {
	f := start(t, 120, 34)
	until := time.Now().Add(time.Hour).Unix()
	if err := f.DB.Pin(budi, "B10", until); err != nil {
		t.Fatal(err)
	}
	if err := f.DB.Pin(budi, "B20", until); err != nil {
		t.Fatal(err)
	}
	f.click("Budi", tea.MouseLeft)
	if f.pinH() != 2 {
		t.Fatalf("pinH = %d, mau 2", f.pinH())
	}
	f.want("daftar sematan", true, "pesan ke-20", "pesan ke-10")
	// Klik baris sematan pertama (y=1) untuk lompat ke B20.
	f.Update(tea.MouseClickMsg{X: f.paneX() + 4, Y: f.sy(1), Button: tea.MouseLeft})
	if f.sel != "B20" {
		t.Fatalf("sel setelah klik sematan = %q, mau B20", f.sel)
	}
}

func TestKartuDanMedia(t *testing.T) {
	f := start(t, 120, 40)
	now := time.Now().Unix()
	f.files = map[string]store.Media{
		"D1": {Name: "laporan.pdf", Size: 1_500_000, Pages: 12},
		"A1": {Voice: true, Secs: 9, Wave: []byte{10, 50, 90, 40, 80, 20}},
		"V1": {Round: true, Secs: 6, W: 320, H: 320},
	}
	voted := ""
	f.Vote = func(chat, id string, option int) error {
		voted = fmt.Sprintf("%s %d", id, option)
		return nil
	}
	f.save(
		store.Message{Chat: budi, Sender: budi, ID: "D1", TS: now, Kind: "doc", Text: "laporan.pdf"},
		store.Message{Chat: budi, Sender: budi, ID: "A1", TS: now + 1, Kind: "audio"},
		store.Message{Chat: budi, Sender: budi, ID: "V1", TS: now + 2, Kind: "video"},
		store.Message{Chat: budi, Sender: budi, ID: "P1", TS: now + 3, Kind: "poll", Text: "Makan apa?\nBakso\nSoto"},
		store.Message{Chat: budi, Sender: budi, ID: "C1", TS: now + 4, Kind: "contact", Text: "Siti\n+62899"},
		store.Message{Chat: budi, Sender: budi, ID: "L1", TS: now + 5, Kind: "location", Text: "Monas\nJakarta"},
	)
	f.DB.Vote(budi, store.Reaction{ID: "P1", Sender: budi, Emoji: "1", TS: now * 1000})
	f.visit(budi)
	f.want("kartu bawah", true, "Catatan video", "Polling", "Makan apa?", "Bakso", "Soto", "Kontak", "Siti", "Lokasi", "Monas")
	f.jumpTo(store.Message{Chat: budi, ID: "D1", TS: now})
	f.want("dokumen dan suara", true, "PDF", "laporan.pdf", "1,5 MB", "12 hal.", "Pesan suara")
	f.jumpTo(store.Message{Chat: budi, ID: "P1", TS: now + 3})
	f.menu("Makan apa?", "Pilih opsi")
	f.click("Soto", tea.MouseLeft)
	if voted != "P1 1" {
		t.Fatalf("voted = %q, mau P1 1", voted)
	}
}

func TestTempelGambarDanChannel(t *testing.T) {
	f := start(t, 120, 34)
	imgPath := filepath.Join(t.TempDir(), "shot.png")
	if err := os.WriteFile(imgPath, make([]byte, 1200), 0o600); err != nil {
		t.Fatal(err)
	}
	f.HasImage = func() bool { return true }
	f.PasteImage = func() (string, error) { return imgPath, nil }
	f.click("Budi", tea.MouseLeft)
	f.keys("i")
	f.do(tea.KeyPressMsg{Code: 'v', Mod: tea.ModCtrl})
	f.want("lampiran clipboard", true, "shot.png", "ke Budi")

	// Channel: daftar muncul, read-only, dan memanggil sinkronisasi.
	news := "120363@newsletter"
	if err := f.DB.SetChannels(map[string]string{news: "Info Tech"}); err != nil {
		t.Fatal(err)
	}
	if err := f.DB.Save(store.Message{Chat: news, Sender: news, ID: "N1", TS: time.Now().Unix(), Kind: "text", Text: "rilis baru"}); err != nil {
		t.Fatal(err)
	}
	synced := 0
	f.SyncChannels = func() error { synced++; return nil }
	f.SyncPosts = func(chat string) error { synced++; return nil }
	f.click("Channel", tea.MouseLeft)
	f.want("daftar channel", true, "Info Tech", "rilis baru")
	f.click("Info Tech", tea.MouseLeft)
	f.want("isi channel", true, "rilis baru", "hanya dapat dibaca")
	f.want("tanpa tombol kirim file", false, "[+ File]")
	if synced < 2 {
		t.Fatalf("sinkronisasi channel cuma %d kali", synced)
	}
}

func TestKirimAudio(t *testing.T) {
	f := start(t, 100, 24)
	f.pick = newFile(t, "rekaman.ogg")
	f.click("Budi", tea.MouseLeft)
	f.keys("f", "enter")
	f.want("pilihan audio", true, "Kirim pesan suara", "Kirim audio", "Sebagai dokumen")
	f.keys("enter")
	if len(f.sent) != 1 || !strings.Contains(f.sent[0], "|audio ") {
		t.Fatalf("sent = %v", f.sent)
	}
}

func TestDashboardSearchDanStats(t *testing.T) {
	f := start(t, 160, 45)
	head := strings.Join(strings.Split(f.screen(), "\n")[:f.headH()], "\n")
	if strings.Contains(head, "● Online") {
		t.Fatalf("kotak statistik header harusnya sudah dihapus\n%s", head)
	}
	f.want("welcome dashboard dan cari daftar", true, "Selamat datang di Tianshi", "Cari chat atau pesan", "✦ 3")
	f.want("tanpa pill aktif", false, "aktif")
	f.click("Cari chat atau pesan", tea.MouseLeft)
	f.query.SetValue("keluarga")
	f.keys("enter")
	f.want("daftar tersaring", true, "Keluarga")
	f.want("yang tidak cocok hilang", false, "Arsip")
	f.keys("esc")
	f.want("saringan dibersihkan", true, "Budi", "Arsip")
}

func TestWallpaperTidakMelubangiGelembung(t *testing.T) {
	f := start(t, 120, 40)
	f.detail = store.About{Count: 12}
	f.save(store.Message{Chat: grup, Sender: ani, ID: "W1", Kind: "text", Text: "baris atas\n\nbaris bawah"})
	f.click("Keluarga", tea.MouseLeft)
	f.want("jumlah anggota grup di judul", true, "12 anggota")
	// Baris kosong di dalam gelembung tidak boleh berubah jadi titik wallpaper.
	pane := strings.Split(f.pane(), "\n")
	for i, l := range pane {
		if strings.Contains(l, "baris atas") && i+1 < len(pane) {
			at := ansi.StringWidth(l[:strings.Index(l, "baris atas")])
			inside := ansi.Cut(pane[i+1], at, at+10)
			if strings.ContainsFunc(inside, func(r rune) bool { return r >= 0x2800 && r <= 0x28ff }) {
				t.Fatalf("wallpaper masuk ke baris kosong dalam gelembung: %q (full: %q)", inside, pane[i+1])
			}
		}
	}
}

func TestHapusAdminGrup(t *testing.T) {
	f := start(t, 120, 34)
	f.detail = store.About{Count: 3, Admin: true}
	f.click("Keluarga", tea.MouseLeft)
	f.menu("rapat jam 8", "Hapus")
	f.want("opsi admin", true, "Hapus untuk semua (admin)", "Hapus untuk saya", "Batal")
	f.click("Hapus untuk semua (admin)", tea.MouseLeft)
	f.wantDid("delete G1 true")
}

func TestAvatarTransparanDanCincinUtuh(t *testing.T) {
	img := drawFace(nil, false, 40, 40, 3, 1)
	if a := img.NRGBAAt(0, 0).A; a != 0 {
		t.Fatalf("sudut avatar tidak transparan: alpha=%d", a)
	}
	if a := img.NRGBAAt(0, 20).A; a != 0 {
		t.Fatalf("cincin status menempel/terpotong di tepi kiri: alpha=%d", a)
	}
	for _, kind := range []string{rowArsip, rowPrivasi} {
		icon := drawBadgeIcon(kind, 40, 40)
		if icon.NRGBAAt(0, 0).A != 0 {
			t.Fatalf("sudut ikon %s tidak transparan", kind)
		}
		if icon.NRGBAAt(20, 20).A == 0 {
			t.Fatalf("ikon %s kosong di tengah", kind)
		}
	}
}

func TestModeLite(t *testing.T) {
	clear(artCache)
	clear(wallCache)
	f := start(t, 150, 40)
	f.Lite = true
	f.resize(150, 40)
	f.protocol = tea.ImageProtocolSixel
	if f.ornate() || f.headH() != 1 || f.artH() != 0 || f.compassW() != 0 || f.showFaces() {
		t.Fatalf("mode lite masih menyalakan fitur berat: ornate=%v headH=%d artH=%d compassW=%d faces=%v",
			f.ornate(), f.headH(), f.artH(), f.compassW(), f.showFaces())
	}
	v := f.View()
	if !strings.Contains(v.WindowTitle, "Lite") || len(v.Images) != 0 {
		t.Fatalf("judul=%q images=%d", v.WindowTitle, len(v.Images))
	}
	f.click("Budi", tea.MouseLeft)
	f.View()
	f.click("Setelan", tea.MouseLeft)
	f.View()
	if len(artCache) != 0 || len(wallCache) != 0 || len(f.faces) != 0 || len(f.tiles) != 0 {
		t.Fatalf("cache masih terisi di mode lite: art=%d wall=%d faces=%d tiles=%d",
			len(artCache), len(wallCache), len(f.faces), len(f.tiles))
	}
}

func TestStikerAudio(t *testing.T) {
	f := start(t, 120, 34)
	f.save(store.Message{Chat: budi, Sender: budi, ID: "SA1", Kind: "sticker"})
	f.Media = func(_, id string) (store.Media, error) {
		if id == "SA1" {
			return store.Media{W: 512, H: 512, HasAudio: true, Secs: 4}, nil
		}
		return store.Media{}, nil
	}
	var fetched, played atomic.Int32
	f.Fetch = func(context.Context, string, string, bool) (string, error) { return "stiker.webp", nil }
	f.FetchAudio = func(_ context.Context, _, id string, _ bool) (string, error) {
		if id == "SA1" {
			fetched.Add(1)
		}
		return "suara.ogg", nil
	}
	f.frames = func(_ context.Context, _ string, _, _, _ int, _ func(*image.NRGBA)) error { return nil }
	f.sound = func(_ context.Context, path string) error {
		if path == "suara.ogg" {
			played.Add(1)
		}
		return nil
	}
	f.click("Budi", tea.MouseLeft)
	f.want("penanda stiker audio", true, "♪ stiker audio 0:04")

	// Mode lite tetap menampilkan info stiker bersuara.
	f.Lite = true
	f.layout(anchor{})
	f.want("penanda lite stiker audio", true, "[stiker bersuara] 0:04 klik untuk memutar")

	// Saat dibuka, audio stiker ikut diunduh dan diputar.
	f.Lite = false
	f.layout(anchor{})
	x := f.msgs[len(f.msgs)-1]
	f.toggle(x)
	p := f.player
	for range p.out {
	}
	if fetched.Load() != 1 || played.Load() != 1 {
		t.Fatalf("audio stiker tidak diputar: fetched=%d played=%d", fetched.Load(), played.Load())
	}
}

func TestWallpaperDiSampingMedia(t *testing.T) {
	w := 80
	wall := wallpaper(w, 12)
	// Cari satu baris wallpaper yang punya titik braille di sisi kanan (kolom >= 30).
	bg := ""
	for _, s := range wall {
		if strings.ContainsFunc(ansi.Cut(ansi.Strip(s), 30, w), func(r rune) bool { return r >= 0x2800 && r <= 0x28ff }) {
			bg = s
			break
		}
	}
	if bg == "" {
		t.Fatal("wallpaper tidak punya titik braille di sisi kanan")
	}
	p := &pic{cols: 16, rows: 6}
	l := line{msg: 0, pad: 6, pic: p}
	out := overWallpaper(strings.Repeat(" ", w), bg, w, l, false)
	plain := ansi.Strip(out)
	// Di dalam area stiker + halo tidak boleh ada titik wallpaper.
	if strings.ContainsFunc(ansi.Cut(plain, 5, 25), func(r rune) bool { return r >= 0x2800 && r <= 0x28ff }) {
		t.Fatalf("wallpaper masuk ke area stiker: %q", ansi.Cut(plain, 5, 25))
	}
	// Di ruang kosong sebelah kanan stiker wallpaper harus tetap muncul.
	if !strings.ContainsFunc(ansi.Cut(plain, 30, w), func(r rune) bool { return r >= 0x2800 && r <= 0x28ff }) {
		t.Fatalf("wallpaper hilang di samping stiker: %q", ansi.Cut(plain, 30, w))
	}
	// Baris tepat di bawah avatar grup harus menjaga sisi kiri (0..faceCols+3) tetap bersih.
	outFace := overWallpaper(strings.Repeat(" ", w), bg, w, l, true)
	if strings.ContainsFunc(ansi.Cut(ansi.Strip(outFace), 0, faceCols+3), func(r rune) bool { return r >= 0x2800 && r <= 0x28ff }) {
		t.Fatalf("wallpaper masuk ke bawah avatar: %q", ansi.Cut(ansi.Strip(outFace), 0, faceCols+3))
	}
	// Baris timestamp stiker (non-bubble, l.right == 0) juga tetap menampilkan wallpaper di sisi kanan.
	tsLine := line{msg: 0, left: 6, end: 18}
	outTS := overWallpaper("       19:09", bg, w, tsLine, false)
	if !strings.ContainsFunc(ansi.Cut(ansi.Strip(outTS), 30, w), func(r rune) bool { return r >= 0x2800 && r <= 0x28ff }) {
		t.Fatalf("wallpaper hilang di baris jam stiker: %q", ansi.Cut(ansi.Strip(outTS), 30, w))
	}

	// Pesan yang sedang dipilih (m.sel) tetap menampilkan wallpaper di luar gelembungnya.
	f := start(t, 120, 40)
	f.save(store.Message{Chat: budi, Sender: budi, ID: "SEL1", Kind: "audio"})
	for i := range 6 {
		f.save(store.Message{Chat: budi, Sender: budi, ID: fmt.Sprintf("TAIL%d", i), TS: time.Now().Unix() + int64(i+1), Kind: "text", Text: "bawah"})
	}
	f.Media = func(_, id string) (store.Media, error) {
		return store.Media{Secs: 272, Size: 9_100_000}, nil
	}
	f.click("Budi", tea.MouseLeft)
	f.sel = "SEL1"
	pane := f.viewContent()
	wall = wallpaper(f.paneW(), f.bodyH())
	checked := false
	for y := range f.bodyH() {
		at := f.top + y
		if at < len(f.lines) && f.lines[at].msg >= 0 && f.msgs[f.lines[at].msg].ID == "SEL1" {
			row := ansi.Strip(pane[y+1+f.pinH()])
			if strings.Contains(row, "Audio") {
				checked = true
				wrow := ansi.Strip(wall[y])
				if !strings.ContainsFunc(ansi.Cut(wrow, f.lines[at].right+3, f.paneW()), func(r rune) bool { return r >= 0x2800 && r <= 0x28ff }) {
					t.Fatalf("baris uji y=%d tidak punya titik wallpaper di kanan: %q", y, wrow)
				}
				if !strings.ContainsFunc(row, func(r rune) bool { return r >= 0x2800 && r <= 0x28ff }) {
					t.Fatalf("wallpaper hilang pada pesan audio yang dipilih: %q", row)
				}
			}
		}
	}
	if !checked {
		t.Fatal("baris SEL1 Audio tidak ditemukan")
	}

	// waveBars menormalisasi puncak agar tetap kontras walau semua sampel tinggi.
	wave := waveBars([]byte{60, 70, 80, 95, 65}, 5)
	if !strings.ContainsRune(wave, '▁') || !strings.ContainsRune(wave, '█') {
		t.Fatalf("gelombang kurang kontras: %q", wave)
	}
	// Saat audio diputar, ikon, durasi, dan ukuran tetap tampil.
	line := ansi.Strip(f.audioLine(&pic{Media: store.Media{Secs: 272, Size: 9_100_000}}, "diputar", faint, 60))
	for _, want := range []string{"■", "Audio", "diputar", "4:32", "9,1 MB"} {
		if !strings.Contains(line, want) {
			t.Fatalf("audioLine diputar kurang %q: %q", want, line)
		}
	}
}
