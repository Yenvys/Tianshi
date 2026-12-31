package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSimpanFile(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(t.TempDir(), "asal")
	if err := os.WriteFile(src, []byte("isi"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"laporan.pdf", "laporan (1).pdf"} {
		path, err := saveTo(dir, src, "laporan.pdf")
		if err != nil || filepath.Base(path) != want {
			t.Fatalf("%s %v, mau %s", path, err, want)
		}
		if raw, _ := os.ReadFile(path); string(raw) != "isi" {
			t.Fatalf("isi = %q", raw)
		}
		if zone, _ := os.ReadFile(path + ":Zone.Identifier"); !strings.Contains(string(zone), "ZoneId=3") {
			t.Fatal("tidak ditandai dari internet")
		}
	}
}

func TestNamaFileAman(t *testing.T) {
	for in, want := range map[string]string{
		"laporan akhir.pdf":   "laporan akhir.pdf",
		`..\..\Startup\a.exe`: "_.._Startup_a.exe",
		"/etc/passwd":         "_etc_passwd",
		"a.txt:sembunyi":      "a.txt_sembunyi",
		"foto\u202egpj.exe":   "foto_gpj.exe", // tanpa ini tampil sebagai fotoexe.jpg
		"nul.txt":             "_nul.txt",
		"COM1":                "_COM1",
		" . ":                 "file",
		"":                    "file",
	} {
		if got := safeName(in); got != want {
			t.Errorf("%q jadi %q, mau %q", in, got, want)
		}
	}
	if got := safeName(strings.Repeat("a", 300) + ".pdf"); len(got) != 120 || !strings.HasSuffix(got, ".pdf") {
		t.Errorf("nama panjang jadi %q", got)
	}
}
