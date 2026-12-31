package app

import (
	"strings"
	"testing"
	"unicode/utf16"
	"unsafe"
)

func TestTeksNotifikasi(t *testing.T) {
	if n := unsafe.Sizeof(notifyIconData{}); n != 976 {
		t.Fatalf("ukuran struct %d, Windows mengharapkan 976", n)
	}
	var dst [8]uint16
	put(dst[:], "halo dunia")
	put(dst[:], "abcdef😀")
	if got := string(utf16.Decode(dst[:])); got != "abcdef\x00\x00" {
		t.Fatalf("%q", got)
	}
	put(dst[:], strings.Repeat("😀", 9))
	if got := string(utf16.Decode(dst[:6])); got != "😀😀😀" || dst[7] != 0 {
		t.Fatalf("%q", got)
	}
}
