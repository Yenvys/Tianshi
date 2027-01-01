package app

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/png"
	"math/bits"
	"os"
	"path/filepath"
	"runtime"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	user32          = windows.NewLazySystemDLL("user32.dll")
	kernel32        = windows.NewLazySystemDLL("kernel32.dll")
	openClipboard   = user32.NewProc("OpenClipboard")
	closeClipboard  = user32.NewProc("CloseClipboard")
	formatAvailable = user32.NewProc("IsClipboardFormatAvailable")
	clipboardData   = user32.NewProc("GetClipboardData")
	registerFormat  = user32.NewProc("RegisterClipboardFormatW")
	globalLock      = kernel32.NewProc("GlobalLock")
	globalUnlock    = kernel32.NewProc("GlobalUnlock")
	globalSize      = kernel32.NewProc("GlobalSize")
)

const cfDIB, cfText = 8, 13

func pngFormat() uintptr {
	name, _ := windows.UTF16PtrFromString("PNG")
	id, _, _ := registerFormat.Call(uintptr(unsafe.Pointer(name)))
	return id
}

func available(format uintptr) bool {
	ok, _, _ := formatAvailable.Call(format)
	return ok != 0
}

// ClipboardHasImage: yang sedang disalin adalah gambar, misalnya screenshot. Teks yang ikut membawa gambar tidak dihitung.
func ClipboardHasImage() bool {
	return !available(cfText) && (available(pngFormat()) || available(cfDIB))
}

// ClipboardImage menyimpan gambar yang sedang disalin ke dir. Screenshot 4K butuh puluhan MB selama dikonversi,
// jadi jalankan di proses terpisah.
func ClipboardImage(dir string) (string, error) {
	runtime.LockOSThread() // clipboard terbuka untuk thread ini saja
	defer runtime.UnlockOSThread()
	opened := false
	for range 20 { // aplikasi lain bisa sedang membacanya
		if ok, _, _ := openClipboard.Call(0); ok != 0 {
			opened = true
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if !opened {
		return "", errors.New("clipboard sedang dipakai aplikasi lain, coba lagi")
	}
	defer closeClipboard.Call()
	format := pngFormat()
	if !available(format) {
		format = cfDIB
	}
	mem, _, _ := clipboardData.Call(format)
	at, _, _ := globalLock.Call(mem)
	if at == 0 {
		return "", errors.New("gambar di clipboard tidak bisa dibaca")
	}
	defer globalUnlock.Call(mem)
	size, _, _ := globalSize.Call(mem)
	raw := unsafe.Slice(*(**byte)(unsafe.Pointer(&at)), size)

	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	path := filepath.Join(dir, "Screenshot "+time.Now().Format("2006-01-02 15.04.05")+".png")
	if format != cfDIB {
		return path, os.WriteFile(path, raw, 0o600)
	}
	return path, savePNG(path, raw)
}

// savePNG menulis gambar CF_DIB (header BMP tanpa bagian filenya) sebagai PNG.
func savePNG(path string, dib []byte) error {
	bad := errors.New("format gambar di clipboard tidak dikenal")
	if len(dib) < 40 {
		return bad
	}
	u32 := func(at int) uint32 { return binary.LittleEndian.Uint32(dib[at:]) }
	head, w, h := int64(u32(0)), int64(int32(u32(4))), int64(int32(u32(8)))
	bpp, compression := int64(binary.LittleEndian.Uint16(dib[14:])), u32(16)
	up := h > 0 // baris pertamanya yang paling bawah
	if h = max(h, -h); w < 1 || h < 1 || w > 32768 || h > 32768 || head < 40 || bpp != 24 && bpp != 32 || compression != 0 && compression != 3 {
		return bad
	}
	masks, pixels := [3]uint32{0xff0000, 0xff00, 0xff}, head+int64(u32(32))*4
	if compression == 3 {
		if len(dib) < 52 {
			return bad
		}
		masks = [3]uint32{u32(40), u32(44), u32(48)}
		if head == 40 { // header yang lebih baru sudah memuat mask-nya
			pixels += 12
		}
	}
	stride := (w*bpp + 31) / 32 * 4
	if int64(len(dib)) < pixels+stride*h {
		return bad
	}
	img := image.NewNRGBA(image.Rect(0, 0, int(w), int(h)))
	for y := range h {
		row := y
		if up {
			row = h - 1 - y
		}
		for x := range w {
			at := pixels + row*stride + x*bpp/8
			px := uint32(dib[at]) | uint32(dib[at+1])<<8 | uint32(dib[at+2])<<16
			if bpp == 32 {
				px |= uint32(dib[at+3]) << 24
			}
			out := img.Pix[y*int64(img.Stride)+x*4:]
			for i, mask := range masks {
				out[i] = uint8(px & mask >> bits.TrailingZeros32(mask))
			}
			out[3] = 255 // alfa di sini sering nol walau gambarnya tidak tembus pandang
		}
	}
	var b bytes.Buffer
	if err := (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(&b, img); err != nil {
		return err
	}
	return os.WriteFile(path, b.Bytes(), 0o600)
}
