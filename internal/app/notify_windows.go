package app

import (
	"runtime"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	shellNotifyIcon = windows.NewLazySystemDLL("shell32.dll").NewProc("Shell_NotifyIconW")
	createWindowEx  = windows.NewLazySystemDLL("user32.dll").NewProc("CreateWindowExW")
	loadIcon        = windows.NewLazySystemDLL("user32.dll").NewProc("LoadIconW")
)

type notifyIconData struct {
	size                uint32
	wnd                 uintptr
	id, flags, callback uint32
	icon                uintptr
	tip                 [128]uint16
	state, stateMask    uint32
	info                [256]uint16
	version             uint32
	title               [64]uint16
	infoFlags           uint32
	guid                windows.GUID
	balloonIcon         uintptr
}

// Notifier menampilkan notifikasi Windows. Ikonnya baru muncul di dekat jam saat notifikasi pertama.
type Notifier struct {
	queue chan [2]string
	done  chan struct{}
}

func NewNotifier() *Notifier {
	n := &Notifier{make(chan [2]string, 4), make(chan struct{})}
	go n.loop()
	return n
}

// Show tidak pernah menunggu. Kalau antreannya penuh, notifikasinya dilewati.
func (n *Notifier) Show(title, body string) {
	select {
	case n.queue <- [2]string{title, body}:
	default:
	}
}

// Close menghapus ikonnya. Show tidak boleh dipanggil lagi setelah ini.
func (n *Notifier) Close() {
	close(n.queue)
	<-n.done
}

func (n *Notifier) loop() {
	defer close(n.done)
	const add, modify, remove = 0, 1, 2
	const withIcon, withTip, withInfo = 2, 4, 16
	const messageOnly = ^uintptr(2) // HWND_MESSAGE, jadi tidak ada jendela yang kelihatan
	var d notifyIconData
	for msg := range n.queue {
		if d.wnd == 0 {
			runtime.LockOSThread() // jendelanya hilang kalau thread pembuatnya berakhir
			class, _ := windows.UTF16PtrFromString("STATIC")
			d.wnd, _, _ = createWindowEx.Call(0, uintptr(unsafe.Pointer(class)), 0, 0, 0, 0, 0, 0, messageOnly, 0, 0, 0)
			d.size, d.id, d.flags = uint32(unsafe.Sizeof(d)), 1, withIcon|withTip
			d.icon, _, _ = loadIcon.Call(0, 32516) // IDI_INFORMATION
			put(d.tip[:], "Tianshi")
			shellNotifyIcon.Call(add, uintptr(unsafe.Pointer(&d)))
		}
		d.flags = withInfo
		put(d.title[:], msg[0])
		put(d.info[:], msg[1])
		shellNotifyIcon.Call(modify, uintptr(unsafe.Pointer(&d)))
	}
	if d.wnd != 0 {
		shellNotifyIcon.Call(remove, uintptr(unsafe.Pointer(&d)))
	}
}

// put mengisi dst dengan s yang dipotong kalau kepanjangan, tanpa membelah emoji.
func put(dst []uint16, s string) {
	clear(dst)
	at := 0
	for _, r := range s {
		u := utf16.AppendRune(nil, r)
		if at+len(u) >= len(dst) {
			return
		}
		at += copy(dst[at:], u)
	}
}
