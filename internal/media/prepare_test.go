package media

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"path/filepath"
	"testing"
)

func TestKind(t *testing.T) {
	for path, want := range map[string]string{`C:\a\Foto.JPG`: "image", "a.png": "image", "a.mp4": "video", "a.mkv": "video", "a.pdf": "doc", "a.gif": "doc", "tanpa ekstensi": "doc"} {
		if got := Kind(path); got != want {
			t.Errorf("Kind(%q) = %s, mau %s", path, got, want)
		}
	}
}

func open(t *testing.T, path string) image.Image {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	img, err := jpeg.Decode(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	return img
}

func thumb(t *testing.T, r Ready) {
	t.Helper()
	img, err := jpeg.DecodeConfig(bytes.NewReader(r.Thumb))
	if err != nil || max(img.Width, img.Height) > 100 || len(r.Thumb) > 10<<10 {
		t.Fatalf("gambar kecil %dx%d, %d byte, %v", img.Width, img.Height, len(r.Thumb), err)
	}
}

func TestSiapkanFoto(t *testing.T) {
	// Foto dari HP: diputar lewat EXIF, dan EXIF juga tempat lokasi disimpan.
	plain := contoh(t, "a.jpg", "-f", "lavfi", "-i", "color=red:s=4000x2000", "-frames:v", "1")
	raw, _ := os.ReadFile(plain)
	exif := append([]byte{0xff, 0xe1, 0, 34}, "Exif\x00\x00MM\x00\x2a\x00\x00\x00\x08\x00\x01\x01\x12\x00\x03\x00\x00\x00\x01\x00\x06\x00\x00\x00\x00\x00\x00"...)
	src := filepath.Join(t.TempDir(), "liburan 100%d.jpg") // % di nama file punya arti khusus buat ffmpeg
	os.WriteFile(src, append(append(append([]byte{}, raw[:2]...), exif...), raw[2:]...), 0o600)

	for _, tc := range []struct {
		full bool
		w, h int
	}{{false, 800, 1600}, {true, 2000, 4000}} {
		dst := filepath.Join(t.TempDir(), "hasil")
		r, err := Photo(context.Background(), src, dst, tc.full)
		if err != nil {
			t.Fatal(err)
		}
		if r.W != tc.w || r.H != tc.h || open(t, dst).Bounds() != image.Rect(0, 0, tc.w, tc.h) {
			t.Fatalf("asli=%v: %dx%d, mau %dx%d", tc.full, r.W, r.H, tc.w, tc.h)
		}
		if out, _ := os.ReadFile(dst); bytes.Contains(out, []byte("Exif")) {
			t.Fatalf("asli=%v: data EXIF ikut terkirim", tc.full)
		}
		thumb(t, r)
	}
}

func TestSiapkanFotoTembusPandang(t *testing.T) {
	src := contoh(t, "a.png", "-f", "lavfi", "-i", "color=black@0:s=300x100,format=rgba", "-frames:v", "1")
	dst := filepath.Join(t.TempDir(), "hasil")
	r, err := Photo(context.Background(), src, dst, false)
	if err != nil || r.W != 300 || r.H != 100 { // foto kecil tidak dibesarkan
		t.Fatalf("%+v %v", r, err)
	}
	if c := color.NRGBAModel.Convert(open(t, dst).At(150, 50)).(color.NRGBA); c.R < 245 {
		t.Fatalf("latar tembus pandang jadi %v, mau putih", c)
	}
}

func TestSiapkanVideo(t *testing.T) {
	gps := []string{"-metadata", "location=-6.2+106.8/", "-metadata", "title=rahasia"}
	small := contoh(t, "kecil.mp4", append([]string{"-f", "lavfi", "-i", "testsrc=s=320x240:r=25:d=2", "-f", "lavfi", "-i", "sine=d=2", "-pix_fmt", "yuv420p", "-c:a", "aac"}, gps...)...)
	big := contoh(t, "besar.mkv", append([]string{"-f", "lavfi", "-i", "testsrc=s=1921x1081:r=10:d=1", "-c:v", "mpeg4"}, gps...)...)
	for _, tc := range []struct {
		src        string
		full       bool
		w, h, secs int
	}{{small, false, 320, 240, 2}, {small, true, 320, 240, 2}, {big, false, 1280, 720, 1}, {big, true, 1920, 1080, 1}} {
		dst := filepath.Join(t.TempDir(), "hasil")
		r, err := Video(context.Background(), tc.src, dst, tc.full)
		if err != nil {
			t.Fatal(err)
		}
		if r.W != tc.w || r.H != tc.h || r.Secs != tc.secs {
			t.Fatalf("%s asli=%v: %+v", filepath.Base(tc.src), tc.full, r)
		}
		out, _ := os.ReadFile(dst)
		if bytes.Contains(out, []byte("106.8")) || bytes.Contains(out, []byte("rahasia")) {
			t.Fatal("lokasi atau judul ikut terkirim")
		}
		if !bytes.Contains(out[:4096], []byte("moov")) || !bytes.Contains(out, []byte("avc1")) {
			t.Fatal("HP butuh H.264 dengan indeks di depan")
		}
		thumb(t, r)
	}
}

func TestSiapkanFileRusak(t *testing.T) {
	src := filepath.Join(t.TempDir(), "a.jpg")
	os.WriteFile(src, []byte("bukan foto"), 0o600)
	if _, err := Photo(context.Background(), src, src+".hasil", false); err == nil {
		t.Fatal("foto rusak dianggap siap")
	}
	if _, err := Video(context.Background(), src, src+".hasil", false); err == nil {
		t.Fatal("video rusak dianggap siap")
	}
}

func TestFotoProfilPersegi(t *testing.T) {
	src := contoh(t, "a.png", "-f", "lavfi", "-i", "color=black@0:s=900x300,format=rgba", "-frames:v", "1")
	raw, err := Square(context.Background(), src)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(raw, []byte{0xff, 0xd8, 0xff, 0xe0, 0x00, 0x10, 'J', 'F', 'I', 'F', 0x00}) {
		t.Fatalf("header bukan JPEG JFIF: %x", raw[:min(len(raw), 16)])
	}
	if bytes.Contains(raw, []byte("Lavc")) {
		t.Fatal("marker komentar Lavc masih ikut")
	}
	img, err := jpeg.Decode(bytes.NewReader(raw))
	if err != nil || img.Bounds().Dx() != 640 || img.Bounds().Dy() != 640 {
		t.Fatalf("%v, %v", img, err)
	}
	if c := color.NRGBAModel.Convert(img.At(320, 320)).(color.NRGBA); c.R < 245 {
		t.Fatalf("latar tembus pandang jadi %v, mau putih", c)
	}
}
