package app

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadConfig(t *testing.T) {
	for _, tc := range []struct {
		raw            string
		receipts, seen bool
		fails          bool
	}{
		{"", true, true, false}, // tidak ada file
		{`{}`, true, true, false},
		{`{"centang_biru": false}`, false, false, false}, // status ikut centang biru kalau tidak ditulis sendiri
		{`{"centang_biru": false, "lihat_status": true}`, false, true, false},
		{`{"lihat_status": false}`, true, false, false},
		{"\xef\xbb\xbf" + `{"centang_biru": false}`, false, false, false},
		{`{"centang_briu": false}`, false, false, true},
		{`{`, false, false, true},
	} {
		dir := t.TempDir()
		if tc.raw != "" {
			if err := os.WriteFile(filepath.Join(dir, "config.json"), []byte(tc.raw), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		cfg, err := LoadConfig(dir)
		if (err != nil) != tc.fails || err == nil && (cfg.ReadReceipts != tc.receipts || *cfg.StatusSeen != tc.seen) {
			t.Errorf("%q: %+v %v", tc.raw, cfg, err)
		}
	}
}

func TestSimpanLihatStatus(t *testing.T) {
	dir := t.TempDir()
	check := func(receipts, seen bool) {
		t.Helper()
		if cfg, err := LoadConfig(dir); err != nil || cfg.ReadReceipts != receipts || *cfg.StatusSeen != seen {
			t.Fatalf("%+v %v", cfg, err)
		}
	}
	if err := SaveStatusSeen(dir, false); err != nil { // belum ada filenya
		t.Fatal(err)
	}
	check(true, false)
	os.WriteFile(filepath.Join(dir, "config.json"), []byte(`{"centang_biru": false}`), 0o600)
	if err := SaveStatusSeen(dir, true); err != nil {
		t.Fatal(err)
	}
	check(false, true) // setelan lain tidak ikut berubah
	if err := SaveReceipts(dir, true); err != nil {
		t.Fatal(err)
	}
	check(true, true)
	os.Remove(filepath.Join(dir, "config.json"))
	if err := SaveReceipts(dir, false); err != nil {
		t.Fatal(err)
	}
	check(false, true) // yang tadinya cuma ikut centang biru tidak berubah diam-diam
	os.WriteFile(filepath.Join(dir, "config.json"), []byte(`{rusak`), 0o600)
	if err := SaveStatusSeen(dir, true); err == nil {
		t.Fatal("config.json yang rusak ditimpa")
	}
}
