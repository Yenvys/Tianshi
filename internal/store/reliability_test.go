package store

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestDatabaseRusakDanGagalTulis(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "messages.db")
	if err := os.WriteFile(path, []byte("bukan file sqlite yang valid"), 0o600); err != nil {
		t.Fatal(err)
	}
	if db, err := Open(path); err == nil {
		db.Close()
		t.Fatal("Open harus gagal pada database rusak")
	}

	okPath := filepath.Join(dir, "ok.db")
	db := open(t, okPath)
	must(t, db.Save(msg("A", "tersimpan")))
	if _, err := db.Exec(`PRAGMA query_only = ON`); err != nil {
		t.Fatal(err)
	}
	if err := db.Save(msg("B", "gagal")); err == nil {
		t.Fatal("Save harus gagal saat database hanya-baca")
	}
	if err := db.SaveHistory(Chat{JID: budi}, []Message{msg("C", "gagal")}, nil); err == nil {
		t.Fatal("SaveHistory harus gagal saat database hanya-baca")
	}
	if err := db.AddPending("H1", []byte("x")); err == nil {
		t.Fatal("AddPending harus gagal saat database hanya-baca")
	}
	if err := db.MarkRead(budi); err == nil {
		t.Fatal("MarkRead harus gagal saat database hanya-baca")
	}
	if n := count(t, db, `SELECT count(*) FROM messages`); n != 1 {
		t.Fatalf("pesan = %d, mau tetap 1", n)
	}
}

func TestHistorySyncBesarStore(t *testing.T) {
	db := temp(t)
	const chats, perChat = 100, 200
	start := time.Now()
	for i := range chats {
		jid := fmt.Sprintf("6282%06d@s.whatsapp.net", i)
		msgs := make([]Message, perChat)
		for j := range perChat {
			msgs[j] = Message{
				Chat:   jid,
				Sender: jid,
				ID:     fmt.Sprintf("%d-%d", i, j),
				TS:     int64(1700000000 + j),
				Kind:   "text",
				Text:   fmt.Sprintf("pesan uji skala nomor %d-%d", i, j),
			}
		}
		must(t, db.SaveHistory(Chat{JID: jid}, msgs, nil))
	}
	dur := time.Since(start)
	if n := count(t, db, `SELECT count(*) FROM messages`); n != chats*perChat {
		t.Fatalf("pesan = %d, mau %d", n, chats*perChat)
	}
	hits, err := db.Search("skala", "", 5)
	must(t, err)
	if len(hits) != 5 {
		t.Fatalf("hasil cari = %d, mau 5", len(hits))
	}
	t.Logf("SaveHistory %d pesan selesai dalam %v", chats*perChat, dur)
}
