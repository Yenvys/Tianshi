package tui

import (
	"context"
	"errors"
	"fmt"
	"image"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"whatsli/internal/store"
)

// withFiles menaruh satu pesan untuk tiap jenis file di chat Budi, dan mengganti ffmpeg dengan yang palsu.
func withFiles(t *testing.T) *fake {
	f := start(t, 100, 30)
	now := time.Now().Unix()
	for i, kind := range []string{"image", "video", "audio", "doc"} {
		if err := f.DB.Save(store.Message{Chat: budi, Sender: budi, ID: kind, TS: now + int64(i), Kind: kind, Text: "ini " + kind}); err != nil {
			t.Fatal(err)
		}
	}
	f.Fetch = func(_ context.Context, chat, id string) (string, error) { return "file-" + id, f.err }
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
	x, y := f.at(text)
	f.do(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
	f.do(tea.MouseReleaseMsg{X: x, Y: y, Button: tea.MouseLeft})
}

func TestBukaFoto(t *testing.T) {
	f := withFiles(t)
	f.tap("ini image")
	if len(f.View().Images) != 0 || !strings.Contains(f.screen(), "▀") {
		t.Fatal("tanpa Sixel, foto harus digambar dengan blok warna")
	}
	f.tap("ini image")
	f.do(tea.ImageSupportMsg{Protocol: tea.ImageProtocolSixel, CellWidth: 10, CellHeight: 20})
	f.tap("ini image")
	pics := f.View().Images
	if len(pics) != 1 {
		t.Fatalf("%d gambar di layar", len(pics))
	}
	_, y := f.at("ini image")
	if p := pics[0]; p.Y != y+1 || p.X != f.paneX()+1+picX || p.Height < 5 || p.Y+p.Height > 1+f.bodyH() {
		t.Fatalf("gambar di %d,%d ukuran %dx%d, pesannya di baris %d", p.X, p.Y, p.Width, p.Height, y)
	}
	_, below := f.at("ini video")
	if below != y+1+pics[0].Height {
		t.Fatalf("pesan berikutnya di baris %d, tertutup gambar", below)
	}

	f.keys("m") // menunya tidak boleh tertutup gambar
	if n := len(f.View().Images); n != 0 {
		t.Fatal("gambar menutupi menu")
	}
	f.want("menu", true, "Tutup", "Simpan ke Downloads")
	f.keys("esc")
	f.tap("ini image")
	if f.player != nil || len(f.View().Images) != 0 {
		t.Fatal("klik kedua tidak menutup")
	}

	f.tap("ini image")
	f.keys("pgup", "pgup", "pgup", "pgup", "pgup", "pgup")
	if f.player != nil {
		t.Fatal("fotonya masih di memori padahal pesannya sudah jauh")
	}
}

func TestBukaVideoDanSuara(t *testing.T) {
	f := withFiles(t)
	f.tap("ini video")
	if f.player == nil || len(f.View().Images) != 0 || strings.Count(f.screen(), "\n") != 29 {
		t.Fatal("video seharusnya tetap terbuka dan digambar sebagai teks")
	}
	_, y := f.at("ini video")
	if x, top := f.at("▀"); top != y+1 || x != f.paneX()+1+picX {
		t.Fatalf("video di %d,%d, pesannya di baris %d", x, top, y)
	}
	if _, below := f.at("ini audio"); below != y+1+f.player.rows {
		t.Fatalf("pesan berikutnya di baris %d", below)
	}
	for _, l := range f.lines {
		if l.pic && f.msgs[l.msg].ID != "video" {
			t.Fatalf("baris video dianggap milik pesan %s", f.msgs[l.msg].ID)
		}
	}
	f.tap("ini audio") // cuma satu yang terbuka
	if f.player != nil || len(f.View().Images) != 0 {
		t.Fatal("suara yang habis harus menutup sendiri")
	}

	playing := make(chan struct{})
	f.sound = func(ctx context.Context, _ string) error { close(playing); <-ctx.Done(); return nil }
	x, line := f.at("ini audio")
	f.do(tea.MouseClickMsg{X: x, Y: line, Button: tea.MouseLeft})
	_, cmd := f.Update(tea.MouseReleaseMsg{X: x, Y: line, Button: tea.MouseLeft})
	msg := cmd()
	if batch, ok := msg.(tea.BatchMsg); ok {
		msg = batch[0]()
	}
	f.Update(msg)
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
	f.do(tea.ImageSupportMsg{Protocol: tea.ImageProtocolSixel, CellWidth: 10, CellHeight: 20})
	step := make(chan struct{})
	f.frames = func(ctx context.Context, _ string, _, w, h int, show func(*image.NRGBA)) error {
		for range 3 {
			show(image.NewNRGBA(image.Rect(0, 0, w, h)))
		}
		<-step
		return nil
	}
	x, y := f.at("ini video")
	f.do(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
	_, _ = f.Update(tea.MouseReleaseMsg{X: x, Y: y, Button: tea.MouseLeft})
	next := func() { // satu gambar, tanpa menunggu yang berikutnya
		_, cmd := f.Update(f.player.next())
		if batch, ok := cmd().(tea.BatchMsg); ok {
			f.run(batch[0])
		} else {
			t.Fatal("tidak ada yang digambar")
		}
	}
	next()
	r, top := f.place()
	_, y = f.at("ini video")
	if want := fmt.Sprintf("\x1b[%d;%dH\x1bP", y+2, f.paneX()+2+picX); len(f.raw) != 1 || !strings.Contains(f.raw[0], want) || top != y+1 || r.Max.Y > 1+f.bodyH() {
		t.Fatalf("video ditaruh di %v, mau tepat di bawah baris %d", r, y)
	}
	next()
	if len(f.raw) != 2 || len(f.View().Images) != 0 {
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
	f.scroll(-3) // sebagian gambar terpotong di bawah
	f.do(reloadMsg{})
	if f.raw[len(f.raw)-1] != "bersihkan" {
		t.Fatal("bekas gambar tertinggal setelah digulir")
	}
	if cut, _ := f.place(); cut.Dy() >= r.Dy() || cut.Max.Y > 1+f.bodyH() {
		t.Fatalf("video keluar dari isi chat: %v", cut)
	}
	f.run(f.paint())
	close(step)
	_, _ = f.Update(f.player.next())
	if len(f.View().Images) != 1 || !f.painted.Empty() {
		t.Fatal("gambar terakhir video seharusnya tetap tampil")
	}
}

func TestVSCode(t *testing.T) {
	f := withFiles(t)
	f.vscode = true
	f.do(tea.ImageSupportMsg{Protocol: tea.ImageProtocolSixel, CellWidth: 10, CellHeight: 20})
	f.tap("ini image")
	if len(f.View().Images) != 0 || !strings.Contains(f.screen(), "▀") {
		t.Fatal("di VS Code harus memakai blok warna")
	}
}

func TestBlokWarna(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 1, 3))
	copy(img.Pix, []byte{1, 2, 3, 255, 4, 5, 6, 255, 7, 8, 9, 255})
	if got := blocks(img, 0) + blocks(img, 2); got != "\x1b[38;2;1;2;3;48;2;4;5;6m▀\x1b[0m\x1b[38;2;7;8;9m▀\x1b[0m" {
		t.Fatalf("%q", got)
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
