package store

import (
	"path/filepath"
	"testing"
	"time"
)

const budi, budiLID = "62811@s.whatsapp.net", "999@lid"

func open(t *testing.T, path string) *DB {
	t.Helper()
	db, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func temp(t *testing.T) *DB { return open(t, filepath.Join(t.TempDir(), "messages.db")) }

func count(t *testing.T, db *DB, q string, args ...any) (n int) {
	t.Helper()
	if err := db.QueryRow(q, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func msg(id, text string) Message {
	return Message{Chat: budi, Sender: budi, ID: id, TS: 100, Kind: "text", Text: text}
}

const match = `SELECT count(*) FROM messages_fts WHERE messages_fts MATCH ?`

func TestSaveTidakGanda(t *testing.T) {
	db := temp(t)
	must(t, db.Save(msg("A", "jadi ntar malem?")))
	must(t, db.Save(msg("A", "jadi ntar malem?")))
	must(t, db.SaveHistory(Chat{JID: budi}, []Message{msg("A", "jadi ntar malem?"), msg("B", "lama")}))
	if n := count(t, db, `SELECT count(*) FROM messages`); n != 2 {
		t.Fatalf("pesan = %d, mau 2", n)
	}
	if n := count(t, db, `SELECT unread FROM chats`); n != 1 {
		t.Fatalf("unread = %d, mau 1", n)
	}
	if n := count(t, db, match, "malem"); n != 1 {
		t.Fatalf("hasil cari = %d, mau 1", n)
	}
	mine := msg("C", "jadi")
	mine.FromMe = true
	must(t, db.Save(mine))
	if n := count(t, db, `SELECT unread FROM chats`); n != 0 {
		t.Fatalf("unread setelah dibalas = %d, mau 0", n)
	}
}

func TestTarikDanEdit(t *testing.T) {
	db := temp(t)
	m := msg("A", "rahasia")
	m.Media = []byte{1}
	must(t, db.Save(m))

	must(t, db.Edit(budi, "orang-lain", "A", "palsu", 200))
	must(t, db.Revoke(budi, "orang-lain", "A"))
	if n := count(t, db, match, "rahasia"); n != 1 {
		t.Fatal("orang lain bisa mengubah atau menarik pesan budi")
	}
	must(t, db.Edit(budi, budi, "A", "baru", 200))
	if count(t, db, match, "rahasia") != 0 || count(t, db, match, "baru") != 1 {
		t.Fatal("edit tidak menimpa versi lama")
	}
	must(t, db.Revoke(budi, budi, "A"))
	if n := count(t, db, `SELECT count(*) FROM messages WHERE revoked=1 AND text='' AND media IS NULL`); n != 1 {
		t.Fatal("isi pesan yang ditarik masih ada")
	}
	if n := count(t, db, match, "baru"); n != 0 {
		t.Fatal("pesan yang ditarik masih bisa dicari")
	}
	must(t, db.Edit(budi, budi, "A", "hidup lagi", 300))
	if n := count(t, db, match, "hidup"); n != 0 {
		t.Fatal("pesan yang ditarik bisa diedit lagi")
	}
}

func TestPesanSementara(t *testing.T) {
	db := temp(t)
	basi, segar := msg("A", "basi"), msg("B", "segar")
	basi.ExpiresTS, segar.ExpiresTS = time.Now().Unix()-1, time.Now().Unix()+3600
	must(t, db.SaveHistory(Chat{JID: budi}, []Message{basi, segar, msg("C", "biasa")}))
	must(t, db.PurgeExpired())
	if count(t, db, `SELECT count(*) FROM messages`) != 2 || count(t, db, match, "basi") != 0 {
		t.Fatal("cuma pesan kedaluwarsa yang boleh terhapus")
	}
}

// Chat yang sempat tersimpan sebagai LID harus menyatu dengan chat nomornya tanpa pesan ganda.
func TestMergeJID(t *testing.T) {
	db := temp(t)
	lid := msg("A", "satu")
	lid.Chat, lid.Sender = budiLID, budiLID
	lid2 := lid
	lid2.ID, lid2.TS = "B", 500
	must(t, db.Save(lid))
	must(t, db.Save(lid2))
	must(t, db.Save(msg("A", "satu")))
	grup := Message{Chat: "1@g.us", Sender: budiLID, ID: "G", TS: 1, Kind: "text", Text: "grup"}
	must(t, db.Save(grup))

	got, err := db.LIDs()
	must(t, err)
	if len(got) != 1 || got[0] != budiLID {
		t.Fatalf("LIDs = %v", got)
	}
	must(t, db.MergeJID(budiLID, budi))
	if n := count(t, db, `SELECT count(*) FROM messages WHERE chat_jid=? AND sender_jid=?`, budi, budi); n != 2 {
		t.Fatalf("pesan budi = %d, mau 2", n)
	}
	if n := count(t, db, `SELECT count(*) FROM chats`); n != 2 {
		t.Fatalf("chat = %d, mau 2 (budi, grup)", n)
	}
	if n := count(t, db, `SELECT last_ts FROM chats WHERE jid=?`, budi); n != 500 {
		t.Fatalf("last_ts = %d, mau 500", n)
	}
	if n := count(t, db, match, "satu"); n != 2 {
		t.Fatalf("indeks cari = %d, mau 2", n)
	}
	if got, _ = db.LIDs(); len(got) != 0 {
		t.Fatalf("masih ada LID: %v", got)
	}
}

func TestAntreanDanPemilikBertahan(t *testing.T) {
	path := filepath.Join(t.TempDir(), "messages.db")
	db := open(t, path)
	must(t, db.AddPending("H1", []byte("x")))
	must(t, db.AddPending("H1", []byte("x")))
	must(t, db.SetOwner("62800"))
	must(t, db.Close())

	db = open(t, path)
	id, notif, err := db.NextPending()
	must(t, err)
	if id != "H1" || string(notif) != "x" {
		t.Fatalf("antrean = %q %q", id, notif)
	}
	must(t, db.DonePending("H1"))
	if id, _, err = db.NextPending(); id != "" || err != nil {
		t.Fatalf("antrean harus kosong: %q %v", id, err)
	}
	if o, err := db.Owner(); o != "62800" || err != nil {
		t.Fatalf("owner = %q %v", o, err)
	}
}
