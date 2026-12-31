package app

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// Config dibaca dari config.json di folder data. Kalau filenya tidak ada, semua memakai nilai bawaan.
type Config struct {
	ReadReceipts bool `json:"centang_biru"`
}

func LoadConfig(dir string) (Config, error) {
	cfg := Config{ReadReceipts: true}
	raw, err := os.ReadFile(filepath.Join(dir, "config.json"))
	if errors.Is(err, os.ErrNotExist) {
		return cfg, nil
	} else if err != nil {
		return cfg, err
	}
	d := json.NewDecoder(bytes.NewReader(bytes.TrimPrefix(raw, []byte("\xef\xbb\xbf")))) // PowerShell suka menambah BOM
	d.DisallowUnknownFields()                                                            // salah ketik nama setelan tidak boleh diam-diam mengirim centang biru
	if err := d.Decode(&cfg); err != nil {
		return cfg, fmt.Errorf("config.json: %w", err)
	}
	return cfg, nil
}
