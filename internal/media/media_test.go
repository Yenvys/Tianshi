package media

import (
	"context"
	"image"
	"image/color"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// contoh membuat file uji dengan ffmpeg.
func contoh(t *testing.T, name string, args ...string) string {
	t.Helper()
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg tidak ada")
	}
	path := filepath.Join(t.TempDir(), name)
	if out, err := exec.Command("ffmpeg", append(append([]string{"-nostdin", "-v", "error"}, args...), path)...).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	return path
}

func TestFoto(t *testing.T) {
	path := contoh(t, "a.jpg", "-f", "lavfi", "-i", "color=red:s=400x200", "-frames:v", "1")
	var got []*image.NRGBA
	if err := Frames(context.Background(), path, 0, 100, 100, func(i *image.NRGBA) { got = append(got, i) }); err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Bounds() != image.Rect(0, 0, 100, 50) {
		t.Fatalf("%d gambar", len(got))
	}
	if c := got[0].NRGBAAt(50, 25); c.R < 200 || c.G > 60 || c.A != 255 {
		t.Fatalf("warna = %v", c)
	}
}

func TestStikerTembusPandang(t *testing.T) {
	path := contoh(t, "a.webp", "-f", "lavfi", "-i", "color=red@0:s=64x64,format=rgba", "-frames:v", "1")
	var got *image.NRGBA
	if err := Frames(context.Background(), path, 0, 32, 32, func(i *image.NRGBA) { got = i }); err != nil {
		t.Fatal(err)
	}
	if got == nil || got.NRGBAAt(10, 10).A != 0 {
		t.Fatal("latar tembus pandangnya hilang")
	}
}

func TestVideoDiputarSesuaiWaktu(t *testing.T) {
	path := contoh(t, "a.mp4", "-f", "lavfi", "-i", "testsrc=s=160x120:r=25:d=1", "-pix_fmt", "yuv420p")
	start, n := time.Now(), 0
	if err := Frames(context.Background(), path, 10, 80, 80, func(*image.NRGBA) { n++ }); err != nil {
		t.Fatal(err)
	}
	if d := time.Since(start); n < 8 || n > 12 || d < 700*time.Millisecond {
		t.Fatalf("%d gambar dalam %v, mau sekitar 10 dalam 1 detik", n, d)
	}

	ctx, cancel := context.WithCancel(context.Background())
	start = time.Now()
	Frames(ctx, path, 10, 80, 80, func(*image.NRGBA) { cancel() })
	if d := time.Since(start); d > 800*time.Millisecond {
		t.Fatalf("baru berhenti setelah %v", d)
	}
}

func TestDaftarPutarDitolak(t *testing.T) {
	photo := contoh(t, "a.jpg", "-f", "lavfi", "-i", "color=red:s=40x20", "-frames:v", "1")
	list := filepath.Join(filepath.Dir(photo), "foto")
	os.WriteFile(list, []byte("ffconcat version 1.0\nfile a.jpg\n"), 0o600)
	if err := Frames(context.Background(), list, 0, 10, 10, func(*image.NRGBA) {}); err == nil {
		t.Fatal("daftar putar dari orang lain ikut dibuka")
	}
}

func TestFileRusak(t *testing.T) {
	if err := Frames(context.Background(), filepath.Join(t.TempDir(), "tidak-ada.jpg"), 0, 10, 10, func(*image.NRGBA) {}); err == nil {
		t.Fatal("seharusnya gagal")
	}
}

// Penulis Sixel butuh ratusan milidetik kalau warnanya ribuan.
func TestFotoDiamPalingBanyak256Warna(t *testing.T) {
	path := contoh(t, "a.jpg", "-f", "lavfi", "-i", "testsrc2=s=400x300", "-frames:v", "1", "-q:v", "2")
	colors := map[color.NRGBA]bool{}
	if err := Frames(context.Background(), path, 0, 200, 200, func(i *image.NRGBA) {
		for y := range i.Rect.Dy() {
			for x := range i.Rect.Dx() {
				colors[i.NRGBAAt(x, y)] = true
			}
		}
	}); err != nil || len(colors) < 32 || len(colors) > 256 {
		t.Fatalf("%d warna, %v", len(colors), err)
	}
}

// Palet untuk gambar pertama tidak boleh menunggu seluruh videonya dibaca.
func TestGambarPertamaVideoTidakMembacaSemuanya(t *testing.T) {
	path := contoh(t, "a.mp4", "-f", "lavfi", "-i", "testsrc2=s=640x480:d=40", "-preset", "ultrafast", "-pix_fmt", "yuv420p")
	took := func(fps int) time.Duration {
		ctx, stop := context.WithCancel(context.Background())
		defer stop()
		begin := time.Now()
		Frames(ctx, path, fps, 200, 200, func(*image.NRGBA) { stop() }) // selesai di gambar pertama
		return time.Since(begin)
	}
	took(1) // pemanasan
	if still, moving := took(0), took(1); still > 3*moving+300*time.Millisecond {
		t.Fatalf("gambar diam butuh %v, gambar pertama videonya cuma %v", still, moving)
	}
}
