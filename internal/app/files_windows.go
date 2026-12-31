package app

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"
)

// SaveToDownloads menyalin src ke folder Downloads tanpa menimpa file yang sudah ada.
func SaveToDownloads(src, name string) (string, error) {
	dir, err := windows.KnownFolderPath(windows.FOLDERID_Downloads, 0)
	if err != nil {
		return "", err
	}
	return saveTo(dir, src, name)
}

func saveTo(dir, src, name string) (string, error) {
	in, err := os.Open(src)
	if err != nil {
		return "", err
	}
	defer in.Close()
	name = safeName(name)
	ext := filepath.Ext(name)
	for i := range 1000 {
		path := filepath.Join(dir, name)
		if i > 0 {
			path = filepath.Join(dir, fmt.Sprintf("%s (%d)%s", strings.TrimSuffix(name, ext), i, ext))
		}
		out, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if errors.Is(err, os.ErrExist) {
			continue
		} else if err != nil {
			return "", err
		}
		_, err = io.Copy(out, in)
		if err = errors.Join(err, out.Close()); err != nil {
			os.Remove(path)
			return "", err
		}
		// Tanda "dari internet", supaya Windows memperingatkan sebelum file ini dijalankan. Diabaikan kalau disknya bukan NTFS.
		os.WriteFile(path+":Zone.Identifier", []byte("[ZoneTransfer]\r\nZoneId=3\r\n"), 0o600)
		return path, nil
	}
	return "", fmt.Errorf("terlalu banyak file bernama %q", name)
}

// safeName: nama file ditulis pengirimnya, jadi bisa berisi path atau nama khusus Windows.
func safeName(name string) string {
	name = strings.Map(func(r rune) rune {
		if r < 32 || strings.ContainsRune(`<>:"/\|?*`, r) || r >= 0x202a && r <= 0x202e || r >= 0x2066 && r <= 0x2069 {
			return '_'
		}
		return r
	}, name)
	if r := []rune(name); len(r) > 120 {
		name = string(r[:100]) + string(r[len(r)-20:]) // ujungnya dipertahankan karena berisi ekstensi
	}
	name = strings.Trim(name, " .")
	base, _, _ := strings.Cut(strings.ToUpper(name), ".")
	switch base = strings.TrimSpace(base); {
	case name == "":
		return "file"
	case base == "CON" || base == "PRN" || base == "AUX" || base == "NUL",
		len(base) == 4 && (strings.HasPrefix(base, "COM") || strings.HasPrefix(base, "LPT")):
		return "_" + name
	}
	return name
}
