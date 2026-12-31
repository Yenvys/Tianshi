package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLock(t *testing.T) {
	dir := t.TempDir()
	release, err := Lock(dir, "wa sync")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Lock(dir, "wa login"); err == nil || !strings.Contains(err.Error(), "wa sync") {
		t.Fatalf("kunci kedua = %v, mau ditolak dan menyebut pemegangnya", err)
	}
	if who, pid := Holder(dir); pid != os.Getpid() || !strings.HasPrefix(who, "wa sync") || RAM(pid) == 0 {
		t.Fatalf("Holder = %q %d, RAM %d", who, pid, RAM(pid))
	}
	release()
	if who, pid := Holder(dir); who != "" || pid != 0 {
		t.Fatalf("Holder setelah dilepas = %q %d", who, pid)
	}
	release, err = Lock(dir, "wa login")
	if err != nil {
		t.Fatal(err)
	}
	release()
}

func TestWipe(t *testing.T) {
	dir := t.TempDir()
	for _, f := range []string{"session.db", "session.db-wal", "messages.db", "history-1.tmp", "config.json"} {
		os.WriteFile(filepath.Join(dir, f), nil, 0o600)
	}
	os.MkdirAll(filepath.Join(dir, "media", "isi"), 0o700)
	os.MkdirAll(filepath.Join(dir, "avatars", "isi"), 0o700)
	if err := Wipe(dir); err != nil {
		t.Fatal(err)
	}
	left, _ := os.ReadDir(dir)
	if len(left) != 1 || left[0].Name() != "config.json" {
		t.Fatalf("sisa = %v, mau cuma config.json", left)
	}
}
