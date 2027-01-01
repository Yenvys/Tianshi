// Package app mengurus folder data dan siapa yang boleh terhubung ke WhatsApp.
package app

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
)

// ErrLocked: proses lain sedang memegang koneksi.
var ErrLocked = errors.New("koneksi sedang dipakai")

const errSharingViolation = syscall.Errno(32)

// Dir mengembalikan %LOCALAPPDATA%\tianshi dan membuatnya kalau belum ada.
func Dir() (string, error) {
	base, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(base, "tianshi")
	return dir, os.MkdirAll(dir, 0o700)
}

// Lock menjamin cuma satu proses yang terhubung. Windows melepas kuncinya sendiri kalau proses mati.
func Lock(dir, who string) (release func(), err error) {
	path := filepath.Join(dir, "tianshi.lock")
	p, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	h, err := syscall.CreateFile(p, syscall.GENERIC_READ|syscall.GENERIC_WRITE, syscall.FILE_SHARE_READ, nil, syscall.OPEN_ALWAYS, syscall.FILE_ATTRIBUTE_NORMAL, 0)
	if errors.Is(err, errSharingViolation) {
		holder, _ := os.ReadFile(path)
		return nil, fmt.Errorf("%w `%s`, tutup dulu", ErrLocked, holder)
	} else if err != nil {
		return nil, fmt.Errorf("kunci %s: %w", path, err)
	}
	f := os.NewFile(uintptr(h), path)
	f.Truncate(0)
	fmt.Fprintf(f, "%s (pid %d)", who, os.Getpid())
	return func() { f.Close() }, nil
}

// Wipe menghapus sesi dan riwayat lokal. Semua database harus sudah ditutup.
func Wipe(dir string) error {
	var errs []error
	// session.db dulu: kalau berhenti di tengah, yang tersisa bukan kunci login.
	for _, pattern := range []string{"session.db*", "messages.db*", "history-*.tmp", "tianshi.log", "wa.log", "media", "avatars"} {
		files, _ := filepath.Glob(filepath.Join(dir, pattern))
		for _, f := range files {
			errs = append(errs, os.RemoveAll(f))
		}
	}
	return errors.Join(errs...)
}
