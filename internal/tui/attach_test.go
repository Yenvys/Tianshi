package tui

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/Yenvys/tianshi/internal/store"
)

func newFile(t *testing.T, name string) string {
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, make([]byte, 2_345_678), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func (f *fake) wantSent(want ...string) {
	f.t.Helper()
	if strings.Join(f.sent, "\n") != strings.Join(want, "\n") {
		f.t.Fatalf("terkirim %q\nmau %q\n%s", f.sent, want, f.screen())
	}
	f.sent = nil
}

func TestSeretFoto(t *testing.T) {
	f := start(t, 100, 24)
	path := newFile(t, "foto pantai.jpg")
	f.click("Budi", tea.MouseLeft)
	f.do(tea.PasteMsg{Content: `"` + path + `"`}) // begini Windows Terminal menulis file yang diseret
	f.want("sebelum dikirim", true, "foto pantai.jpg", "2,3 MB", "ke Budi", "keterangan")
	f.wantSent()
	f.keys("sunset", "enter")
	f.want("pilihan", true, "Kirim foto", "Kualitas asli", "Sekali lihat", "Sebagai dokumen", "Batal")
	f.wantSent()
	f.click("Batal", tea.MouseLeft)
	f.want("masih bisa diubah", true, "foto pantai.jpg", "sunset")
	f.keys("enter", "enter")
	f.wantSent(budi + `|foto pantai.jpg|image "sunset" asli=false sekali=false|`)
	f.want("setelah terkirim", false, "foto pantai.jpg", "sunset")
	if f.input.Value() != "" {
		t.Fatalf("isi kotak = %q", f.input.Value())
	}
	for label, want := range map[string]string{
		"Kualitas asli":   `image "" asli=true sekali=false`,
		"Sekali lihat":    `image "" asli=false sekali=true`,
		"Sebagai dokumen": `doc "" asli=false sekali=false`,
	} {
		f.do(tea.PasteMsg{Content: path})
		f.keys("enter")
		f.click(label, tea.MouseLeft)
		f.wantSent(budi + "|foto pantai.jpg|" + want + "|")
	}
}

func TestTombolPilihFile(t *testing.T) {
	f := start(t, 100, 24)
	f.click("Budi", tea.MouseLeft)
	f.click("[+ File]", tea.MouseLeft) // ditutup tanpa memilih
	f.want("batal memilih", false, "ke Budi")
	f.pick = newFile(t, "laporan.pdf")
	f.click("[+ File]", tea.MouseLeft)
	f.want("dari mouse", true, "laporan.pdf", "ke Budi")
	f.keys("enter")
	f.want("bukan foto", true, "Kirim dokumen", "Batal")
	f.want("bukan foto", false, "Kualitas asli", "Sekali lihat")
	f.keys("enter")
	f.wantSent(budi + `|laporan.pdf|doc "" asli=false sekali=false|`)
	f.keys("esc", "f")
	f.want("dari tombol f", true, "laporan.pdf")
	f.keys("esc")
	f.want("dibatalkan", false, "laporan.pdf")
	f.keys("i")
	f.do(tea.KeyPressMsg{Code: 'o', Mod: tea.ModCtrl})
	f.want("dari Ctrl+O", true, "laporan.pdf")

	// File tidak boleh ikut pindah ke chat lain.
	f.click("Keluarga", tea.MouseLeft)
	f.want("pindah chat", false, "laporan.pdf")
	f.do(pickedMsg{chat: budi, path: f.pick})
	f.want("jendelanya baru ditutup setelah pindah", false, "laporan.pdf")
}

func TestAlamatFileDiketik(t *testing.T) { // VS Code mengetik alamat file yang diseret, bukan menempelnya
	f := start(t, 100, 24)
	path := newFile(t, "v's.mp4")
	f.click("Budi", tea.MouseLeft)
	f.keys("i")
	typed := "& '" + strings.ReplaceAll(path, "'", "''") + "'"
	f.setInput(typed)
	f.keys("enter")
	f.want("dikenali sebagai file", true, "v's.mp4", "ke Budi")
	f.wantSent()
	f.keys("enter")
	f.want("pilihan", true, "Kirim video")
	f.click("Kirim jalur file sebagai teks", tea.MouseLeft)
	f.wantSent(budi + "|" + typed + "|")
	f.want("setelah itu", false, "ke Budi")
}

func TestBukanFile(t *testing.T) {
	f := start(t, 100, 24)
	f.click("Budi", tea.MouseLeft)
	f.keys("i")
	for _, s := range []string{t.TempDir(), `C:\tidak\ada.jpg`, `\\komputer\folder\a.jpg`, "halo", "foto.jpg", newFile(t, "a.jpg") + "\nhalo", ""} {
		if path, ok := dropped(s); ok {
			t.Errorf("%q dianggap file %q", s, path)
		}
		f.do(tea.PasteMsg{Content: s})
		if f.attach != nil {
			t.Errorf("%q jadi lampiran", s)
		}
	}
}

func TestFileGagalDikirim(t *testing.T) {
	f := start(t, 100, 24)
	f.click("Budi", tea.MouseLeft)
	f.menu("pesan ke-245", "Balas")
	f.do(tea.PasteMsg{Content: newFile(t, "a.png")})
	f.want("balasan dan file", true, "Balas Budi", "a.png")
	f.err = errors.New("internet putus")
	f.keys("ini", "enter", "enter")
	f.wantSent(budi + `|a.png|image "ini" asli=false sekali=false|B245`)
	f.want("gagal, tinggal dicoba lagi", true, "a.png: internet putus", "Balas Budi", "ke Budi: a.png")
	if f.input.Value() != "ini" {
		t.Fatalf("caption hilang, isi kotak = %q", f.input.Value())
	}
}

func TestFileUntukStatus(t *testing.T) {
	f := withStories(t)
	f.click("Status", tea.MouseLeft)
	f.click("Budi", tea.MouseLeft)
	f.want("status orang", false, "[+ File]")
	f.do(tea.PasteMsg{Content: newFile(t, "a.jpg")})
	f.want("status orang", false, "a.jpg")
	f.click("Status saya", tea.MouseLeft)
	f.do(tea.PasteMsg{Content: newFile(t, "a.pdf")})
	f.want("dokumen", true, "hanya mendukung foto atau video")
	f.do(tea.PasteMsg{Content: newFile(t, "a.jpg")})
	f.keys("enter")
	f.want("pilihan", true, "Publikasikan ke kontak", "Kualitas asli")
	f.want("pilihan", false, "Sekali lihat", "Sebagai dokumen")
	f.keys("enter")
	f.wantSent(store.Story + gw + `|a.jpg|image "" asli=false sekali=false|`)
}

// Konsol bawaan Windows menyelipkan NUL sebelum tiap huruf yang butuh Shift.
func TestTempelanBerisiNUL(t *testing.T) {
	f := start(t, 100, 24)
	f.click("Budi", tea.MouseLeft)
	f.do(tea.PasteMsg{Content: strings.ReplaceAll(newFile(t, "Foto.jpg"), ":", "\x00:\x00")})
	f.want("file", true, "ke Budi: Foto.jpg")
	f.keys("esc", "i")
	f.do(tea.PasteMsg{Content: "\x00Halo \x00Budi"})
	f.keys("enter")
	f.wantSent(budi + "|Halo Budi|")
}
