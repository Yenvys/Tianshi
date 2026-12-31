package app

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadConfig(t *testing.T) {
	for _, tc := range []struct {
		raw      string
		receipts bool
		fails    bool
	}{
		{"", true, false}, // tidak ada file
		{`{}`, true, false},
		{`{"centang_biru": false}`, false, false},
		{"\xef\xbb\xbf" + `{"centang_biru": false}`, false, false},
		{`{"centang_briu": false}`, false, true},
		{`{`, false, true},
	} {
		dir := t.TempDir()
		if tc.raw != "" {
			if err := os.WriteFile(filepath.Join(dir, "config.json"), []byte(tc.raw), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		cfg, err := LoadConfig(dir)
		if (err != nil) != tc.fails || err == nil && cfg.ReadReceipts != tc.receipts {
			t.Errorf("%q: %+v %v", tc.raw, cfg, err)
		}
	}
}
