package app

import (
	"testing"
	"unsafe"
)

// Windows menolak jendelanya kalau ukuran struct-nya meleset.
func TestUkuranOpenFileName(t *testing.T) {
	if n := unsafe.Sizeof(openFileName{}); n != 152 {
		t.Fatalf("%d byte, mau 152", n)
	}
}
