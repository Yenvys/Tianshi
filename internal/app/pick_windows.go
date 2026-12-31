package app

import (
	"fmt"
	"runtime"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	comdlg              = windows.NewLazySystemDLL("comdlg32.dll")
	getOpenFileName     = comdlg.NewProc("GetOpenFileNameW")
	commDlgError        = comdlg.NewProc("CommDlgExtendedError")
	setForegroundWindow = windows.NewLazySystemDLL("user32.dll").NewProc("SetForegroundWindow")
)

type openFileName struct {
	size                   uint32
	owner, instance        uintptr
	filter, customFilter   *uint16
	maxCustom, filterIndex uint32
	file                   *uint16
	maxFile                uint32
	fileTitle              *uint16
	maxFileTitle           uint32
	initialDir, title      *uint16
	flags                  uint32
	fileOffset, fileExt    uint16
	defExt                 *uint16
	custData, hook         uintptr
	template               *uint16
	reserved               uintptr
	reserved2, flagsEx     uint32
}

// PickFile membuka jendela pilih file. Kosong berarti batal. Windows memuat banyak komponen Explorer untuk ini
// dan tidak melepasnya lagi, jadi jalankan di proses terpisah.
func PickFile() (string, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED); err == nil {
		defer windows.CoUninitialize()
	}
	const topmost, tool, popup = 0x8, 0x80, 0x80000000
	class, _ := windows.UTF16PtrFromString("STATIC")
	title, _ := windows.UTF16PtrFromString("Pilih file untuk dikirim")
	// Pemiliknya jendela kosong yang selalu di atas, supaya jendela pilih filenya tidak tersembunyi di belakang terminal.
	owner, _, _ := createWindowEx.Call(topmost|tool, uintptr(unsafe.Pointer(class)), 0, popup, 0, 0, 0, 0, 0, 0, 0, 0)
	setForegroundWindow.Call(owner)

	const explorer, mustExist, pathMustExist, hideReadOnly, noChangeDir = 0x80000, 0x1000, 0x800, 0x4, 0x8
	buf := make([]uint16, 32768)
	o := openFileName{owner: owner, file: &buf[0], maxFile: uint32(len(buf)), title: title, flags: explorer | mustExist | pathMustExist | hideReadOnly | noChangeDir}
	o.size = uint32(unsafe.Sizeof(o))
	if ok, _, _ := getOpenFileName.Call(uintptr(unsafe.Pointer(&o))); ok == 0 {
		if code, _, _ := commDlgError.Call(); code != 0 {
			return "", fmt.Errorf("jendela pilih file tidak bisa dibuka (kode %#x)", code)
		}
		return "", nil
	}
	return windows.UTF16ToString(buf), nil
}
