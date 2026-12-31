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
	ReadReceipts bool  `json:"centang_biru"`
	StatusSeen   *bool `json:"lihat_status"` // orang tahu kalau statusnya kita lihat. LoadConfig selalu mengisinya
}

func LoadConfig(dir string) (cfg Config, err error) {
	cfg.ReadReceipts = true
	defer func() {
		if cfg.StatusSeen == nil { // tidak ditulis, jadi ikut centang biru
			seen := cfg.ReadReceipts
			cfg.StatusSeen = &seen
		}
	}()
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

func SaveStatusSeen(dir string, on bool) error {
	return save(dir, func(cfg *Config) { cfg.StatusSeen = &on })
}

func SaveReceipts(dir string, on bool) error {
	return save(dir, func(cfg *Config) { cfg.ReadReceipts = on })
}

// save mengganti satu setelan saja. Filenya dibaca ulang supaya perubahan dari luar tidak tertimpa.
func save(dir string, change func(*Config)) error {
	cfg, err := LoadConfig(dir)
	if err != nil {
		return err
	}
	change(&cfg)
	raw, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	path := filepath.Join(dir, "config.json")
	if err := os.WriteFile(path+".tmp", raw, 0o600); err != nil {
		return err
	}
	return os.Rename(path+".tmp", path)
}
