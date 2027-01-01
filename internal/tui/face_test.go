package tui

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/Yenvys/tianshi/internal/store"
)

func jpegFile(t *testing.T, c color.NRGBA) string {
	img := image.NewNRGBA(image.Rect(0, 0, 96, 96))
	for i := range 96 * 96 {
		img.SetNRGBA(i%96, i/96, c)
	}
	var b bytes.Buffer
	jpeg.Encode(&b, img, nil)
	path := filepath.Join(t.TempDir(), "a.jpg")
	if err := os.WriteFile(path, b.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestFotoProfilDiDaftar(t *testing.T) {
	f := start(t, 120, 30)
	f.photo = jpegFile(t, color.NRGBA{200, 0, 0, 255})
	f.do(reloadMsg{})
	if len(f.faces) != 0 || len(f.View().Images) != 0 {
		t.Fatal("tanpa Sixel fotonya tidak dipakai, jadi tidak perlu diambil")
	}
	f.want("gantinya inisial", true, " B ")
	f.sixelOn()
	if fmt.Sprint(f.faces) != fmt.Sprintf("[%s false %s false]", grup, budi) {
		t.Fatalf("foto yang diminta: %v", f.faces)
	}
	x, y := f.at("Budi")
	found := false
	for _, p := range f.View().Images {
		if p.Y == y && p.X < x && p.X+p.Width <= x && p.Height == 2 {
			r, _, _, _ := p.Image.At(20, 20).RGBA()
			found = r>>8 > 150
		}
	}
	if !found {
		t.Fatal("foto Budi tidak ada di samping namanya")
	}
	first := f.View().Images[0].Image
	f.do(reloadMsg{})
	if f.View().Images[0].Image != first || len(f.faces) != 2 {
		t.Fatal("fotonya dibuat atau diambil ulang")
	}
}

func TestFotoProfilGagalDicobaLagi(t *testing.T) {
	f := start(t, 120, 30)
	f.err = errors.New("terputus")
	f.sixelOn()
	n := len(f.faces)
	f.do(reloadMsg{})
	if len(f.faces) != n || n != 2 {
		t.Fatalf("%d permintaan, lalu %d", n, len(f.faces))
	}
	f.want("bukan urusan user", false, "terputus")
	f.err = nil
	_, cmd := f.Update(clockMsg{})
	f.run(cmd().(tea.BatchMsg)[1]) // yang pertama jamnya, yang baru selesai di menit berikutnya
	if len(f.faces) != 2*n {
		t.Fatalf("tidak dicoba lagi: %d", len(f.faces))
	}
}

// Cincin status: satu ruas untuk tiap status, yang belum dilihat lebih terang.
func TestCincinStatus(t *testing.T) {
	img := drawFace(nil, false, 40, 40, 2, 1)
	left, right := img.NRGBAAt(1, 20), img.NRGBAAt(38, 20)
	r, g, b, _ := cRing.RGBA()
	if left.R != uint8(r>>8) || left.G != uint8(g>>8) || left.B != uint8(b>>8) || right == left || right.A == 0 {
		t.Fatalf("kiri (terbaru) %v, kanan %v", left, right)
	}
	if top := img.NRGBAAt(20, 1); top.A > 100 {
		t.Fatalf("tidak ada celah di antara dua ruas: %v", top)
	}
}

func TestFotoDiDetail(t *testing.T) {
	f := start(t, 120, 30)
	f.photo = jpegFile(t, color.NRGBA{200, 0, 0, 255})
	f.frames = func(_ context.Context, _ string, _, w, h int, show func(*image.NRGBA)) error {
		show(image.NewNRGBA(image.Rect(0, 0, w, h)))
		return nil
	}
	f.sixelOn()
	f.click("Budi", tea.MouseLeft)
	before := f.strips()
	f.keys("d")
	if f.faces[len(f.faces)-1] != budi+" true" || f.strips() < before+5 {
		t.Fatalf("diminta %v, %d potong gambar", f.faces, f.strips())
	}
	f.keys("j")
	if f.about.rows[f.about.at].pic != nil {
		t.Fatal("yang tersorot fotonya, padahal tidak bisa dipilih")
	}
}

func TestSetelanProfil(t *testing.T) {
	f := start(t, 120, 40)
	f.detail = store.About{Name: "Alfa", Text: "sibuk"}
	f.click("Setelan", tea.MouseLeft)

	f.tap("Nama")
	f.want("isian", true, "Nama baru: Alfa")
	f.keys("bet", "enter")
	f.wantDid()
	f.keys("enter") // yang tersorot Batal
	f.wantDid()
	f.keys("enter")
	f.click("Ubah nama menjadi Alfabet", tea.MouseLeft)
	f.wantDid("nama Alfabet")
	f.want("kabar", true, "Nama diperbarui")
	if f.asking() {
		t.Fatal("isiannya tidak ditutup")
	}

	f.tap("Nama")
	f.query.SetValue(strings.Repeat("x", 26))
	f.keys("enter")
	f.want("kepanjangan", true, "maksimal 25")
	f.keys("esc")

	f.tap("sibuk") // barisnya dua, isinya juga bisa diklik
	f.query.SetValue("libur")
	f.keys("enter")
	f.want("pilihan durasi info", true, "Simpan · 1 jam", "Simpan · 8 jam", "Simpan · 1 hari", "Simpan · 2 hari", "Simpan · 1 minggu", "Simpan · Kustom…", "Batal")
	f.click("Simpan · 1 hari", tea.MouseLeft)
	f.wantDid("info libur 24h0m0s")

	f.tap("Info")
	f.query.SetValue("istirahat")
	f.keys("enter")
	f.click("Simpan · Kustom…", tea.MouseLeft)
	f.query.SetValue("3 hari")
	f.keys("enter")
	f.wantDid("info istirahat 72h0m0s")

	f.pick = newFile(t, "surat.pdf")
	f.tap("Ganti foto")
	f.want("bukan foto", true, "bukan gambar")
	f.pick = newFile(t, "muka.jpg")
	f.tap("Ganti foto")
	f.wantDid()
	f.click("Pasang muka.jpg", tea.MouseLeft)
	f.wantDid("foto muka.jpg")
	f.tap("Hapus foto")
	f.wantDid()
	f.click("Ya, hapus foto profil", tea.MouseLeft)
	f.wantDid("foto .")
}

// Foto pengirim ada di samping namanya, cuma di gelembung pertama kalau pesannya beruntun.
func TestFotoDiSampingNama(t *testing.T) {
	f := start(t, 140, 40)
	f.photo = jpegFile(t, color.NRGBA{200, 0, 0, 255})
	now := time.Now().Unix()
	f.DB.Save(store.Message{Chat: grup, Sender: ani, ID: "G2", TS: now, Kind: "text", Text: "bawa laptop"})
	f.DB.Save(store.Message{Chat: grup, Sender: gw, FromMe: true, ID: "G3", TS: now + 1, Kind: "text", Text: "siap"})
	f.do(reloadMsg{})
	f.click("Keluarga", tea.MouseLeft)
	x, y := f.atPane("~Ani")
	if x < f.paneX()+faceCols || !strings.Contains(ansi.Cut(strings.Split(f.screen(), "\n")[y-1], f.paneX(), x), "A") {
		t.Fatalf("tanpa gambar, inisialnya tidak ada di kiri namanya\n%s", f.screen())
	}
	f.sixelOn()
	var at []tea.Image
	title := 0
	for _, p := range f.View().Images {
		if p.X >= f.paneX() && p.Width == faceCols && p.Height == faceRows {
			at = append(at, p)
		}
		if p.X >= f.paneX() && p.Y == f.sy(0) {
			title++
		}
	}
	if len(at) != 1 || at[0].Y != y-1 || at[0].X+faceCols >= x || title != 1 {
		t.Fatalf("foto di chat: %d, di judul: %d, namanya di %d,%d", len(at), title, x, y)
	}
	if !strings.Contains(fmt.Sprint(f.faces), ani+" false") {
		t.Fatalf("yang diminta %v", f.faces)
	}
	x2, _ := f.atPane("bawa laptop")
	if x3, _ := f.atPane("rapat jam 8"); x2 != x3 {
		t.Fatal("gelembung lanjutannya tidak sejajar")
	}
}

// Ornamen cuma bergerak selama kelihatan dan jendelanya dilihat.
func TestDetak(t *testing.T) {
	f := start(t, 120, 40)
	if f.ticks == 0 || !f.ticking {
		t.Fatal("ornamennya tidak bergerak")
	}
	before := f.screen()
	f.tick(4)
	if f.screen() == before {
		t.Fatal("gambarnya tetap sama")
	}
	f.do(tea.BlurMsg{})
	n := f.ticks
	f.tick(1)
	if f.ticks != n || f.ticking {
		t.Fatal("masih berdetak padahal jendelanya tidak dilihat")
	}
	f.do(tea.FocusMsg{})
	if f.ticks != n+1 {
		t.Fatal("tidak jalan lagi setelah dilihat")
	}
	f.do(reloadMsg{})
	if f.ticks != n+1 {
		t.Fatal("detaknya dobel")
	}
	if f = start(t, 60, 16); f.ticks != 0 {
		t.Fatal("tidak ada ornamen, tapi tetap berdetak")
	}
}

// Baris yang ada emojinya selalu ditulis ulang utuh oleh Bubble Tea, beserta gambar di sebelahnya.
func TestBarisEmojiTidakIkutBergerak(t *testing.T) {
	f := start(t, 120, 40)
	now := time.Now().Unix()
	for i := range 30 {
		f.DB.Save(store.Message{Chat: budi, Sender: budi, ID: fmt.Sprint("E", i), TS: now + int64(i), Kind: "text", Text: []string{"sip 👍", "biasa"}[i%2]})
	}
	f.click("Budi", tea.MouseLeft)
	before := strings.Split(f.View().Content, "\n")
	f.tick(5)
	moved := 0
	for i, s := range strings.Split(f.View().Content, "\n") {
		if s == before[i] {
			continue
		}
		if moved++; strings.Contains(s, "👍") {
			t.Fatalf("baris %d berubah: %q", i, ansi.Strip(s))
		}
	}
	if moved < 5 {
		t.Fatalf("cuma %d baris yang bergerak", moved)
	}
}
