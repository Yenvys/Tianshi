package tui

import (
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"math"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/Yenvys/tianshi/internal/store"
)

// withFiles menaruh satu pesan untuk tiap jenis file di chat Budi, dan mengganti ffmpeg dengan yang palsu.
func withFiles(t *testing.T) *fake {
	f := start(t, 100, 64)
	now := time.Now().Unix()
	for i, kind := range []string{"image", "video", "audio", "doc"} {
		if err := f.DB.Save(store.Message{Chat: budi, Sender: budi, ID: kind, TS: now + int64(i), Kind: kind, Text: "ini " + kind}); err != nil {
			t.Fatal(err)
		}
	}
	f.SaveFile = func(chat, id string) (string, error) { return `C:\Downloads\` + id, nil }
	f.Notify = func(title, body string) { f.did = append(f.did, title+"|"+body) }
	f.frames = func(ctx context.Context, path string, fps, w, h int, show func(*image.NRGBA)) error {
		for range 1 + fps/5 {
			show(image.NewNRGBA(image.Rect(0, 0, w, h/2)))
		}
		return nil
	}
	f.sound = func(context.Context, string) error { return nil }
	f.click("Budi", tea.MouseLeft)
	return f
}

// tap menekan lalu melepas tombol kiri di teks itu.
func (f *fake) tap(text string) {
	f.t.Helper()
	x, y := f.atPane(text)
	f.do(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
	f.do(tea.MouseReleaseMsg{X: x, Y: y, Button: tea.MouseLeft})
}

// sixelOn membuat terminalnya bisa menampilkan gambar.
func (f *fake) sixelOn() {
	f.do(tea.ImageSupportMsg{Protocol: tea.ImageProtocolSixel, CellWidth: 10, CellHeight: 20})
}

// strips menghitung potongan gambar di isi chat, tanpa foto profil di daftar.
func (f *fake) strips() (n int) {
	for _, p := range f.View().Images {
		if p.X >= f.paneX() && p.Y > f.sy(0) { // di judul ada foto kecil orangnya
			n++
		}
	}
	return n
}

func TestMediaLangsungTampil(t *testing.T) {
	f := start(t, 120, 60)
	f.files = map[string]store.Media{"besar": {W: 400, H: 300, Size: maxAuto + 1}, "foto": {W: 400, H: 300, Size: 5000}}
	now := time.Now().Unix()
	for i, x := range []store.Message{{ID: "besar", Kind: "video"}, {ID: "foto", Kind: "image", Text: "liburan"}} {
		x.Chat, x.Sender, x.TS = budi, budi, now+int64(i)
		f.DB.Save(x)
	}
	var asked []string
	fail := errors.New("belum bisa")
	f.Fetch = func(_ context.Context, _, id string, ask bool) (string, error) {
		asked = append(asked, fmt.Sprint(id, " ", ask))
		return "file", fail
	}
	f.frames = func(_ context.Context, _ string, _, w, h int, show func(*image.NRGBA)) error {
		show(image.NewNRGBA(image.Rect(0, 0, w, h)))
		return nil
	}
	f.sixelOn()
	f.click("Budi", tea.MouseLeft)
	if fmt.Sprint(asked) != "[foto false]" {
		t.Fatalf("yang diunduh sendiri: %v, mau cuma fotonya dan tanpa meminta ke HP", asked)
	}
	small := f.pics["foto"]
	if small.state != lost || f.strips() != small.rows+f.pics["besar"].rows {
		t.Fatalf("%d potong gambar di layar, keadaannya %d", f.strips(), small.state)
	}
	f.want("yang gagal dan yang besar tetap buram, dengan keterangan", true, "klik untuk coba lagi", "16 MB, klik untuk memutar", "liburan")

	// Diklik: boleh meminta ke HP, dan setelah itu yang di chat ikut jadi jelas.
	fail = nil
	f.tap("liburan")
	if asked[len(asked)-2] != "foto true" && asked[len(asked)-1] != "foto true" {
		t.Fatalf("diminta: %v", asked)
	}
	if f.player == nil || f.player.rows <= small.rows {
		t.Fatal("fotonya tidak jadi besar")
	}
	f.tap("liburan")
	if small.state != sharp || f.strips() != small.rows+f.pics["besar"].rows {
		t.Fatalf("keadaan %d, %d potong", small.state, f.strips())
	}

	// Menggulir tidak boleh membuat gambar baru, karena Bubble Tea menghitung ulang tiap gambar yang belum dikenalnya.
	first := small.strips[0]
	f.scroll(-3)
	f.do(reloadMsg{})
	if small.strips[0] != first {
		t.Fatal("gambarnya dibuat ulang waktu digulir")
	}
	for range 6 {
		f.keys("pgup")
	}
	if !small.empty() {
		t.Fatal("gambar yang sudah jauh masih di memori")
	}
	f.keys("G")
	if small.state != sharp {
		t.Fatal("tidak dimuat lagi setelah kembali")
	}
}

func TestPindahChatMembatalkanUnduhan(t *testing.T) {
	f := withFiles(t)
	f.Fetch = func(ctx context.Context, _, _ string, _ bool) (string, error) { <-ctx.Done(); return "", ctx.Err() }
	f.click("Keluarga", tea.MouseLeft)
	_, cmd := f.Update(tea.MouseClickMsg{X: f.listX() + 9, Y: func() int { _, y := f.at("Budi"); return y }(), Button: tea.MouseLeft})
	if f.loading == 0 {
		t.Fatal("tidak ada yang diunduh")
	}
	f.click("Keluarga", tea.MouseLeft)
	f.run(cmd) // menggantung kalau unduhannya tidak dibatalkan
	f.loaders.Wait()
	if f.loading != 0 {
		t.Fatalf("masih %d unduhan", f.loading)
	}
}

func TestBukaFoto(t *testing.T) {
	f := withFiles(t)
	if len(f.View().Images) != 0 || !strings.Contains(f.pane(), "▀") {
		t.Fatal("tanpa Sixel, foto harus digambar dengan blok warna")
	}
	f.sixelOn()
	f.tap("ini image")
	_, y := f.atPane("ini image")
	p, top, bottom := f.player, f.h*2, 0
	for _, pic := range f.View().Images {
		if pic.X < f.paneX() || pic.Width != p.cols {
			continue
		}
		top, bottom = min(top, pic.Y), max(bottom, pic.Y+pic.Height)
		if pic.X+pic.Width > f.paneX()+f.paneW() || pic.Y < f.sy(1) || pic.Y >= f.sy(1)+f.bodyH() {
			t.Fatalf("gambar keluar dari isi chat: %+v", pic)
		}
	}
	if bottom != y || bottom-top < 5 {
		t.Fatalf("gambar di baris %d sampai %d, tulisannya di %d", top, bottom, y)
	}

	f.keys("m") // menunya tidak boleh tertutup gambar
	box := image.Rect(f.popup.x, f.popup.y, f.popup.x+f.popup.width(), f.popup.y+len(f.popup.items)+2)
	for _, pic := range f.View().Images {
		if image.Rect(pic.X, pic.Y, pic.X+pic.Width, pic.Y+pic.Height).Overlaps(box) {
			t.Fatal("gambar menutupi menu")
		}
	}
	f.want("menu", true, "Tutup", "Simpan ke Downloads")
	f.keys("esc")
	f.tap("ini image")
	if f.player != nil {
		t.Fatal("klik kedua tidak menutup")
	}
	f.tap("ini image")
	f.keys("pgup", "pgup", "pgup", "pgup", "pgup", "pgup")
	if f.skip > 0 && f.player != nil {
		t.Fatal("fotonya masih di memori padahal pesannya sudah jauh")
	}
}

func TestBukaVideoDanSuara(t *testing.T) {
	f := withFiles(t)
	f.tap("ini video")
	if f.player != nil {
		t.Fatal("video yang habis harus kembali ke gambar kecilnya")
	}
	for _, l := range f.lines {
		if l.pic != nil && l.pic != f.pics[f.msgs[l.msg].ID] {
			t.Fatalf("gambar yang salah di pesan %s", f.msgs[l.msg].ID)
		}
	}

	playing := make(chan struct{})
	f.sound = func(ctx context.Context, _ string) error { close(playing); <-ctx.Done(); return nil }
	x, line := f.atPane("ini audio")
	f.do(tea.MouseClickMsg{X: x, Y: line, Button: tea.MouseLeft})
	f.Update(tea.MouseReleaseMsg{X: x, Y: line, Button: tea.MouseLeft})
	f.Update(f.player.next())
	<-playing
	f.want("suara", true, "klik untuk berhenti")
	p := f.player
	f.tap("ini audio")
	for range p.out { // menggantung kalau suaranya tidak ikut berhenti
	}
	f.want("suara berhenti", false, "klik untuk berhenti")
}

func TestVideoSixel(t *testing.T) {
	f := withFiles(t)
	f.sixelOn()
	step := make(chan struct{})
	f.frames = func(ctx context.Context, _ string, _, w, h int, show func(*image.NRGBA)) error {
		for range 3 {
			show(image.NewNRGBA(image.Rect(0, 0, w, h)))
		}
		<-step
		return nil
	}
	x, y := f.atPane("ini video")
	f.do(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
	_, _ = f.Update(tea.MouseReleaseMsg{X: x, Y: y, Button: tea.MouseLeft})
	next := func() { // satu gambar, tanpa menunggu yang berikutnya
		f.Update(f.player.next())
		f.run(f.paint())
	}
	next()
	r, top := f.place()
	_, y = f.atPane("ini video")
	if want := fmt.Sprintf("\x1b[%d;%dH\x1bP", r.Min.Y+1, r.Min.X+1); len(f.raw) != 1 || !strings.Contains(f.raw[0], want) || top+f.player.rows+1 != y || r.Max.Y > f.sy(1)+f.bodyH() {
		t.Fatalf("video ditaruh di %v mulai baris %d, mau di atas keterangannya di baris %d", r, top, y-1)
	}
	next()
	if len(f.raw) != 2 || len(f.player.strips) != 0 {
		t.Fatalf("%d perintah, mau satu per gambar tanpa membersihkan layar", len(f.raw))
	}
	f.keys("m")
	if f.raw[len(f.raw)-1] != "bersihkan" {
		t.Fatal("video menutupi menu")
	}
	if f.paint() != nil {
		t.Fatal("video digambar di atas menu")
	}
	f.keys("esc")
	next()
	f.scroll(r.Max.Y - f.sy(1) - f.bodyH() - 3) // sebagian gambar terpotong di bawah
	f.do(reloadMsg{})
	if f.raw[len(f.raw)-1] != "bersihkan" {
		t.Fatal("bekas gambar tertinggal setelah digulir")
	}
	if cut, _ := f.place(); cut.Dy() >= r.Dy() || cut.Max.Y > f.sy(1)+f.bodyH() {
		t.Fatalf("video keluar dari isi chat: %v", cut)
	}
	f.run(f.paint())
	close(step)
	f.do(f.player.next())
	if f.player != nil || !f.painted.Empty() || f.raw[len(f.raw)-1] != "bersihkan" {
		t.Fatal("setelah habis, bekas videonya harus hilang")
	}
}

func TestVSCode(t *testing.T) {
	f := withFiles(t)
	f.vscode = true
	f.sixelOn()
	if len(f.View().Images) != 0 || !strings.Contains(f.pane(), "▀") {
		t.Fatal("di VS Code harus memakai blok warna")
	}
}

func TestBlokWarna(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 1, 3))
	copy(img.Pix, []byte{1, 2, 3, 255, 4, 5, 6, 255, 7, 8, 9, 255})
	flat := pack(img, 1, 4)
	r, g, b, _ := cBack.RGBA()
	want := fmt.Sprintf("\x1b[38;2;1;2;3;48;2;4;5;6m▀\x1b[m\x1b[38;2;7;8;9;48;2;%d;%d;%dm▀\x1b[m", r>>8, g>>8, b>>8)
	if got := blocks(flat, 0) + blocks(flat, 2); got != want {
		t.Fatalf("%q", got)
	}
}

// Lebih dari 256 warna membuat Bubble Tea menghitung paletnya sendiri, dan itu ratusan milidetik.
func TestWarnaDiringkas(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 64, 64))
	for i := range 64 * 64 {
		copy(img.Pix[i*4:], []byte{uint8(100 + i%64), uint8(i / 64), 200, 255})
	}
	flat := pack(img, 64, 64)
	if len(flat.Palette) > 256 {
		t.Fatalf("%d warna", len(flat.Palette))
	}
	var gap float64
	for i := range 64 * 64 {
		a, b := img.NRGBAAt(i%64, i/64), flat.At(i%64, i/64).(color.NRGBA)
		gap += math.Abs(float64(a.R)-float64(b.R)) / (64 * 64)
	}
	if gap > 8 {
		t.Fatalf("warnanya meleset rata-rata %.1f", gap)
	}
}

func TestBuramDariThumbnailRusak(t *testing.T) {
	for _, thumb := range [][]byte{nil, []byte("bukan jpeg")} {
		if a, b := fog("x", thumb, 30, 20), fog("x", thumb, 30, 20); a.Rect.Dx() != 30 || string(a.Pix) != string(b.Pix) {
			t.Fatal("kabutnya harus tetap sama untuk pesan yang sama")
		}
	}
}

func TestFileGagalDanDisimpan(t *testing.T) {
	f := withFiles(t)
	f.err = errors.New("HP tidak menjawab")
	f.tap("ini image")
	f.want("gagal", true, "HP tidak menjawab")
	f.want("gagal", false, "mengunduh")
	if f.player != nil {
		t.Fatal("yang gagal masih dianggap terbuka")
	}
	f.tap("ini doc")
	f.want("dokumen", true, "Simpan ke Downloads")
	f.menu("ini doc")
	f.want("menu dokumen", false, "Buka")
	f.tap("Simpan ke Downloads")
	f.want("disimpan", true, `Disimpan di C:\Downloads\doc`)
}

func TestNotifikasi(t *testing.T) {
	f := withFiles(t)
	f.do(incomingMsg{Chat: budi, Sender: budi, Kind: "text", Text: "halo"})
	if len(f.did) != 0 {
		t.Fatal("jendelanya sedang dilihat, tidak perlu notifikasi")
	}
	f.do(tea.BlurMsg{})
	f.do(incomingMsg{Chat: budi, Sender: budi, Kind: "text", Text: "halo"})
	f.do(incomingMsg{Chat: grup, Sender: ani, Kind: "image", Text: "lihat"})
	if got := strings.Join(f.did, " "); got != "Budi|halo Keluarga|~Ani: [foto] lihat" {
		t.Fatalf("notifikasi = %q", got)
	}
}
