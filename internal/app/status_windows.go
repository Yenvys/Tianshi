package app

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

// Holder mengembalikan proses yang sedang memegang koneksi, atau pid 0 kalau tidak ada.
func Holder(dir string) (who string, pid int) {
	path := filepath.Join(dir, "tianshi.lock")
	// Pemegang kunci tidak mengizinkan proses lain menulis, jadi gagal dibuka berarti sedang dipakai.
	f, err := os.OpenFile(path, os.O_RDWR, 0)
	if err == nil {
		f.Close()
	}
	if !errors.Is(err, errSharingViolation) {
		return "", 0
	}
	raw, _ := os.ReadFile(path)
	who = string(raw)
	if i := strings.LastIndex(who, "(pid "); i >= 0 {
		fmt.Sscanf(who[i:], "(pid %d)", &pid)
	}
	return who, pid
}

// RAM mengembalikan private working set sebuah proses dalam byte, atau 0 kalau tidak bisa dibaca.
func RAM(pid int) uint64 {
	const queryLimitedInformation, vmRead = 0x1000, 0x10
	h, err := syscall.OpenProcess(queryLimitedInformation|vmRead, false, uint32(pid))
	if err != nil {
		return 0
	}
	defer syscall.CloseHandle(h)
	var m struct { // PROCESS_MEMORY_COUNTERS_EX2, Windows 10 22H2 ke atas
		size, faults                                                                 uint32
		peakWS, ws, peakPaged, paged, peakNonPaged, nonPaged, pagefile, peakPagefile uintptr
		private, privateWS                                                           uintptr
		shared                                                                       uint64
	}
	m.size = uint32(unsafe.Sizeof(m))
	r, _, _ := syscall.NewLazyDLL("kernel32.dll").NewProc("K32GetProcessMemoryInfo").Call(uintptr(h), uintptr(unsafe.Pointer(&m)), uintptr(m.size))
	if r == 0 {
		return 0
	}
	return uint64(m.privateWS)
}
