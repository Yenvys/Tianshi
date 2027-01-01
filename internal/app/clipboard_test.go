package app

import (
	"bytes"
	"encoding/binary"
	"image/color"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

// dib membuat gambar 2x2 seperti yang ditaruh Windows di clipboard: merah dan hijau di atas, biru dan putih di bawah.
func dib(bpp uint16, compression uint32, topDown bool) []byte {
	height := int32(2)
	rows := [][]uint32{{0x0000ff, 0xffffff}, {0xff0000, 0x00ff00}} // dari bawah ke atas
	if topDown {
		height, rows = -2, [][]uint32{rows[1], rows[0]}
	}
	var b bytes.Buffer
	for _, v := range []any{uint32(40), int32(2), height, uint16(1), bpp, compression, uint32(0), int32(0), int32(0), uint32(0), uint32(0)} {
		binary.Write(&b, binary.LittleEndian, v)
	}
	if compression == 3 {
		binary.Write(&b, binary.LittleEndian, []uint32{0xff0000, 0xff00, 0xff})
	}
	for _, row := range rows {
		for _, px := range row {
			b.Write(binary.LittleEndian.AppendUint32(nil, px)[:bpp/8])
		}
		if bpp == 24 {
			b.Write([]byte{0, 0}) // tiap baris kelipatan empat byte
		}
	}
	return b.Bytes()
}

func wantPicture(t *testing.T, path string) {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range []color.NRGBA{{255, 0, 0, 255}, {0, 255, 0, 255}, {0, 0, 255, 255}, {255, 255, 255, 255}} {
		if got := color.NRGBAModel.Convert(img.At(i%2, i/2)); got != want {
			t.Errorf("titik %d = %v, mau %v", i, got, want)
		}
	}
}

func TestGambarClipboardJadiPNG(t *testing.T) {
	for name, raw := range map[string][]byte{"32": dib(32, 0, false), "24": dib(24, 0, false), "mask": dib(32, 3, false), "terbalik": dib(32, 0, true)} {
		path := filepath.Join(t.TempDir(), "a.png")
		if err := savePNG(path, raw); err != nil {
			t.Fatal(name, err)
		}
		wantPicture(t, path)
	}
	for name, raw := range map[string][]byte{"kosong": nil, "terpotong": dib(32, 0, false)[:50], "8 bit": dib(8, 0, false),
		"mengaku besar": append(binary.LittleEndian.AppendUint32(binary.LittleEndian.AppendUint32([]byte{40, 0, 0, 0}, 1<<30), 1<<30), dib(32, 0, false)[12:]...)} {
		if err := savePNG(filepath.Join(t.TempDir(), "a.png"), raw); err == nil {
			t.Errorf("%s seharusnya ditolak", name)
		}
	}
}

// Clipboard tiap window station terpisah, jadi tes ini tidak menyentuh clipboard yang sedang dipakai.
func TestClipboardSungguhan(t *testing.T) {
	if os.Getenv("WHATSLI_CLIPBOARD") == "" {
		cmd := exec.Command(os.Args[0], "-test.run=^TestClipboardSungguhan$", "-test.v")
		cmd.Env = append(os.Environ(), "WHATSLI_CLIPBOARD=1")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
		return
	}
	runtime.LockOSThread()
	user, kernel := windows.NewLazySystemDLL("user32.dll"), windows.NewLazySystemDLL("kernel32.dll")
	station, _, err := user.NewProc("CreateWindowStationW").Call(0, 0, 0x37f, 0)
	if station == 0 {
		t.Skip("window station tidak bisa dibuat:", err)
	}
	if ok, _, err := user.NewProc("SetProcessWindowStation").Call(station); ok == 0 {
		t.Fatal(err)
	}
	if now, _, _ := user.NewProc("GetProcessWindowStation").Call(); now != station {
		t.Fatal("masih di window station pemakai")
	}
	put := func(format uintptr, raw []byte) {
		t.Helper()
		if ok, _, err := openClipboard.Call(0); ok == 0 {
			t.Fatal(err)
		}
		defer closeClipboard.Call()
		mem, _, _ := kernel.NewProc("GlobalAlloc").Call(2, uintptr(len(raw)))
		at, _, _ := globalLock.Call(mem)
		copy(unsafe.Slice(*(**byte)(unsafe.Pointer(&at)), len(raw)), raw)
		globalUnlock.Call(mem)
		if ok, _, err := user.NewProc("SetClipboardData").Call(format, mem); ok == 0 {
			t.Fatal(err)
		}
	}
	empty := func() {
		openClipboard.Call(0)
		user.NewProc("EmptyClipboard").Call()
		closeClipboard.Call()
	}
	take := func() string {
		t.Helper()
		if !ClipboardHasImage() {
			return ""
		}
		path, err := ClipboardImage(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		return path
	}
	empty()
	if take() != "" {
		t.Fatal("clipboard kosong dianggap gambar")
	}
	put(cfDIB, dib(32, 0, false))
	wantPicture(t, take())
	empty()
	path := filepath.Join(t.TempDir(), "b.png")
	if err := savePNG(path, dib(24, 0, false)); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(path)
	put(pngFormat(), raw)
	wantPicture(t, take())
	put(cfText, []byte{'a', 0, 0, 0}) // sel Excel berisi teks dan gambarnya sekaligus, dan yang dimaksud teksnya
	if take() != "" {
		t.Fatal("teks kalah dari gambar")
	}
}
