package store

import (
	"fmt"
	"path/filepath"
	"strings"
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
	must(t, db.SaveHistory(Chat{JID: budi}, []Message{msg("A", "jadi ntar malem?"), msg("B", "lama")}, nil))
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
	must(t, db.SaveHistory(Chat{JID: budi}, []Message{basi, segar, msg("C", "biasa")}, nil))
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

func TestQuery(t *testing.T) {
	db := temp(t)
	now := time.Now().Unix()
	a, b, basi := msg("A", "makanan enak"), msg("B", "jadi, jam 8"), msg("C", "makanan basi")
	a.TS, b.TS, basi.TS, basi.ExpiresTS = now-300, now-200, now-100, now+1
	must(t, db.SaveHistory(Chat{JID: budi, Pinned: true}, []Message{a, b, basi}, nil))
	must(t, db.Save(Message{Chat: "1@g.us", Sender: budi, ID: "G", TS: now, Kind: "text", Text: "makan yuk"}))
	must(t, db.SetName("1@g.us", "Keluarga"))
	_, err := db.Exec(`UPDATE messages SET expires_ts = ? WHERE id = 'C'`, now-1) // kedaluwarsa tapi belum sempat dihapus
	must(t, err)

	chats, err := db.Chats()
	must(t, err)
	if len(chats) != 2 || chats[0].JID != budi || chats[1].Name != "Keluarga" || chats[1].Unread != 1 {
		t.Fatalf("Chats = %+v", chats)
	}
	ids := func(ms []Message, err error) (s string) {
		t.Helper()
		must(t, err)
		for _, m := range ms {
			s += m.ID
		}
		return s
	}
	for _, tc := range []struct{ what, got, want string }{
		{"baca urut lama ke baru", ids(db.Messages(budi, 10)), "AB"},
		{"baca terbaru saja", ids(db.Messages(budi, 1)), "B"},
		{"cari awalan kata", ids(db.Search("makan", "", 10)), "AG"},
		{"cari di satu chat", ids(db.Search("makan", budi, 10)), "A"},
		{"cari dua kata", ids(db.Search("enak makanan", "", 10)), "A"},
		{"tanda baca bukan sintaks FTS", ids(db.Search(`jadi, "jam* AND (`, "", 10)), ""},
		{"tanda baca diabaikan", ids(db.Search(`jam 8`, "", 10)), "B"},
		{"kosong", ids(db.Search(` "" `, "", 10)), ""},
	} {
		if tc.got != tc.want {
			t.Errorf("%s: %q, mau %q", tc.what, tc.got, tc.want)
		}
	}
}

func TestStatusKirim(t *testing.T) {
	db := temp(t)
	m := msg("A", "halo")
	m.FromMe, m.Status = true, StatusPending
	must(t, db.Save(m))
	must(t, db.SetStatus(budi, "A", StatusSent, 999))
	ms, err := db.Messages(budi, 1)
	must(t, err)
	if ms[0].Status != StatusSent || ms[0].TS != 999 {
		t.Fatalf("%+v", ms[0])
	}
}

func TestRetextSekaliSaja(t *testing.T) {
	db := temp(t)
	m := msg("A", "")
	m.Kind, m.Media = "other", []byte("Menu utama")
	must(t, db.Save(m))
	calls := 0
	fn := func(b []byte) (string, string) { calls++; return "menu", string(b) }
	must(t, db.Retext(fn))
	must(t, db.Retext(fn))
	if calls != 1 || count(t, db, match, "menu") != 1 || count(t, db, `SELECT count(*) FROM messages WHERE kind = 'menu'`) != 1 {
		t.Fatalf("dipanggil %d kali, hasil cari %d", calls, count(t, db, match, "menu"))
	}
}

func TestMigrasiDariVersi1(t *testing.T) {
	path := filepath.Join(t.TempDir(), "messages.db")
	db := open(t, path)
	must(t, db.Save(msg("A", "lama")))
	_, err := db.Exec(`DROP TABLE reactions; DROP TABLE votes; DROP INDEX messages_pinned; ALTER TABLE messages DROP COLUMN starred; ALTER TABLE messages DROP COLUMN pinned_until;
		DROP INDEX messages_id; ALTER TABLE messages DROP COLUMN addr; PRAGMA user_version = 1`)
	must(t, err)
	must(t, db.Close())

	db = open(t, path)
	m := msg("B", "baru")
	m.Addr = "x@lid"
	must(t, db.Save(m))
	ms, err := db.Messages(budi, 10)
	must(t, err)
	if len(ms) != 2 || ms[0].Text != "lama" || ms[1].Addr != "x@lid" {
		t.Fatalf("%+v", ms)
	}
	if n := count(t, db, `PRAGMA user_version`); n != version {
		t.Fatalf("versi = %d", n)
	}
}

func TestTandaTerima(t *testing.T) {
	db := temp(t)
	m := msg("A", "halo")
	m.FromMe, m.Status = true, StatusSent
	must(t, db.Save(m))
	gagal := m
	gagal.ID, gagal.Status = "B", StatusFailed
	must(t, db.Save(gagal))
	must(t, db.Save(msg("C", "dari budi")))
	status := func(id string) int { return count(t, db, `SELECT status FROM messages WHERE id = ?`, id) }

	must(t, db.Receipt(budi, []string{"A", "B", "C"}, StatusRead))
	must(t, db.Receipt(budi, []string{"A"}, StatusDelivered)) // datang belakangan, tidak boleh mundur
	if status("A") != StatusRead || status("B") != StatusFailed || status("C") != StatusUnknown {
		t.Fatalf("A=%d B=%d C=%d", status("A"), status("B"), status("C"))
	}
}

func TestUnreadGetNewer(t *testing.T) {
	db := temp(t)
	for i, id := range []string{"A", "B", "C"} {
		m := msg(id, id)
		m.TS, m.Media = int64(100+i), []byte(id)
		must(t, db.Save(m))
	}
	_, err := db.Exec(`UPDATE chats SET unread = 2`)
	must(t, err)
	ms, err := db.Unread(budi)
	must(t, err)
	if len(ms) != 2 || ms[0].ID != "B" || ms[1].ID != "C" {
		t.Fatalf("Unread = %+v", ms)
	}
	m, ok, err := db.Get(budi, "A")
	must(t, err)
	if !ok || m.Text != "A" || string(m.Media) != "A" {
		t.Fatalf("Get = %+v %v", m, ok)
	}
	if _, ok, err = db.Get(budi, "Z"); ok || err != nil {
		t.Fatalf("Get Z = %v %v", ok, err)
	}
	if n, err := db.Newer(budi, 100); n != 2 || err != nil {
		t.Fatalf("Newer = %d %v", n, err)
	}
}

func TestReaksi(t *testing.T) {
	db := temp(t)
	const ani, lid = "62822@s.whatsapp.net", "9@lid"
	must(t, db.Save(msg("A", "halo")))
	get := func() string {
		t.Helper()
		m, _, err := db.Get(budi, "A")
		must(t, err)
		return m.Reactions
	}
	must(t, db.React(budi, Reaction{"A", budi, "👍", 10}))
	must(t, db.React(budi, Reaction{"A", ani, "😂", 20}))
	must(t, db.React(budi, Reaction{"A", budi, "❤️", 30})) // satu orang cuma satu reaksi
	must(t, db.React(budi, Reaction{"A", budi, "👍", 10}))  // yang lama datang lagi
	if get() != "😂 ❤️" {
		t.Fatalf("reaksi = %q", get())
	}
	must(t, db.React(budi, Reaction{"A", budi, "", 40}))
	must(t, db.React(budi, Reaction{"A", budi, "❤️", 30}))
	if rs, err := db.Reactions(budi, "A"); err != nil || len(rs) != 1 || rs[0].Sender != ani || get() != "😂" {
		t.Fatalf("setelah dicabut = %q %+v %v", get(), rs, err)
	}

	// Orang yang sama, dulu tercatat sebagai LID.
	must(t, db.React(budi, Reaction{"A", lid, "🙏", 50}))
	must(t, db.MergeJID(lid, ani))
	if get() != "🙏" {
		t.Fatalf("setelah digabung = %q", get())
	}
	must(t, db.Revoke(budi, budi, "A"))
	if n := count(t, db, `SELECT count(*) FROM reactions`); n != 0 {
		t.Fatalf("masih ada %d reaksi di pesan yang ditarik", n)
	}
}

func TestBintangSematDanHapus(t *testing.T) {
	db := temp(t)
	must(t, db.Save(msg("A", "halo")))
	must(t, db.Save(msg("B", "tetap")))
	must(t, db.Star(budi, "A", true))
	must(t, db.Pin(budi, "A", 500))
	m, _, err := db.Get(budi, "A")
	must(t, err)
	if !m.Starred || m.PinnedUntil != 500 {
		t.Fatalf("%+v", m)
	}
	must(t, db.React(budi, Reaction{"A", budi, "👍", 10}))
	must(t, db.Delete(budi, "A"))
	if ms, _ := db.Messages(budi, 10); len(ms) != 1 || ms[0].ID != "B" || count(t, db, `SELECT count(*) FROM reactions`) != 0 {
		t.Fatalf("sisa = %+v", ms)
	}
	if ms, _ := db.Search("halo", "", 10); len(ms) != 0 {
		t.Fatal("pesan yang dihapus masih bisa dicari")
	}
}

// Status disimpan sebagai "chat" sendiri per orang, tapi tidak boleh bocor ke daftar chat, pencarian, dan hitungan riwayat.
func TestStatusTerpisah(t *testing.T) {
	db := temp(t)
	now := time.Now().Unix()
	story := func(who, id string, ts int64) Message {
		return Message{Chat: Story + who, Sender: who, ID: id, TS: ts, Kind: "text", Text: "liburan", ExpiresTS: ts + 86400}
	}
	must(t, db.Save(msg("A", "chat biasa")))
	must(t, db.Save(story("lama@x", "L", now-90000)))
	must(t, db.Save(story(budi, "S0", now-90000)))
	must(t, db.Save(story(budi, "S1", now-60)))
	must(t, db.Save(story(budi, "S2", now-50)))
	must(t, db.Save(story("ani@x", "S3", now-10)))

	chats, err := db.Chats()
	must(t, err)
	if len(chats) != 1 || chats[0].JID != budi {
		t.Fatalf("Chats = %+v", chats)
	}
	if ms, err := db.Search("liburan", "", 10); len(ms) != 0 || err != nil {
		t.Fatalf("status ikut ketemu di pencarian: %+v %v", ms, err)
	}
	if n, err := db.CountMessages(); n != 1 || err != nil {
		t.Fatalf("CountMessages = %d %v, mau 1", n, err)
	}
	stories, err := db.Stories()
	must(t, err)
	// Yang kedaluwarsa tidak dihitung walau belum sempat dihapus.
	if len(stories) != 2 || stories[0].JID != Story+"ani@x" || stories[1].JID != Story+budi || stories[1].Unread != 2 || stories[1].LastTS != now-50 {
		t.Fatalf("Stories = %+v", stories)
	}
	must(t, db.MarkRead(Story+budi))
	if stories, err = db.Stories(); err != nil || stories[1].Unread != 0 {
		t.Fatalf("setelah dilihat = %+v %v", stories, err)
	}
	must(t, db.PurgeExpired())
	if n := count(t, db, `SELECT count(*) FROM chats WHERE jid = ?`, Story+"lama@x"); n != 0 {
		t.Fatal("jejak orang yang statusnya sudah habis masih tersimpan")
	}
}

func TestPesanTerakhirDiDaftar(t *testing.T) {
	db := open(t, filepath.Join(t.TempDir(), "messages.db"))
	now := time.Now().Unix()
	save := func(id string, ts, expires int64, text string) {
		t.Helper()
		if err := db.Save(Message{Chat: "a@g.us", Sender: "b", ID: id, TS: ts, Kind: "text", Text: text, ExpiresTS: expires}); err != nil {
			t.Fatal(err)
		}
	}
	save("1", now-10, 0, "lama")
	save("2", now-5, 0, strings.Repeat("é", 5000))
	save("3", now-1, now-1, "sudah kedaluwarsa")
	if err := db.Save(Message{Chat: "kosong@g.us", Sender: "b", ID: "4", TS: now, Kind: "text", ExpiresTS: now - 1}); err != nil {
		t.Fatal(err)
	}
	chats, err := db.Chats()
	if err != nil || len(chats) != 2 {
		t.Fatal(len(chats), err)
	}
	for _, c := range chats {
		if x := c.Last; c.JID == "kosong@g.us" && x.ID != "" || c.JID == "a@g.us" && (x.ID != "2" || x.Sender != "b" || x.Text != strings.Repeat("é", 200)) {
			t.Fatalf("%s: %+v", c.JID, x)
		}
	}
}

func TestSelfInfo(t *testing.T) {
	db := temp(t)
	now := time.Now().Unix()
	must(t, db.SetSelfInfo("lagi sibuk", now+60))
	if got, err := db.SelfInfo(); err != nil || got != "lagi sibuk" {
		t.Fatalf("SelfInfo = %q, %v", got, err)
	}
	must(t, db.SetSelfInfo("sudah lewat", now-1))
	if got, err := db.SelfInfo(); err != nil || got != "" {
		t.Fatalf("SelfInfo expired = %q, %v", got, err)
	}
	must(t, db.SetSelfInfo("", 0))
	if got, err := db.SelfInfo(); err != nil || got != "" {
		t.Fatalf("SelfInfo cleared = %q, %v", got, err)
	}
}

func TestDeleteChat(t *testing.T) {
	db := temp(t)
	m := msg("D1", "halo dunia")
	must(t, db.Save(m))
	must(t, db.React(m.Chat, Reaction{ID: "D1", Sender: "a", Emoji: "👍", TS: 5}))
	must(t, db.Vote(m.Chat, Reaction{ID: "D1", Sender: "a", Emoji: "0", TS: 5}))
	other := msg("O1", "tetap ada")
	other.Chat = "lain@g.us"
	must(t, db.Save(other))
	must(t, db.DeleteChat(m.Chat))
	if n := count(t, db, `SELECT count(*) FROM chats WHERE jid = ?`, m.Chat); n != 0 {
		t.Fatalf("chat masih ada: %d", n)
	}
	for _, table := range []string{"messages", "reactions", "votes"} {
		if n := count(t, db, `SELECT count(*) FROM `+table+` WHERE chat_jid = ?`, m.Chat); n != 0 {
			t.Fatalf("%s tersisa: %d", table, n)
		}
	}
	if hits, err := db.Search("dunia", "", 10); err != nil || len(hits) != 0 {
		t.Fatalf("FTS masih ketemu: %+v, %v", hits, err)
	}
	if n := count(t, db, `SELECT count(*) FROM messages WHERE chat_jid = ?`, other.Chat); n != 1 {
		t.Fatalf("chat lain ikut terhapus: %d", n)
	}
}

func TestJumlahStatusDanSisanya(t *testing.T) {
	db := temp(t)
	now := time.Now().Unix()
	for i := range 4 {
		if err := db.Save(Message{Chat: Story + "a@s", Sender: "a@s", ID: fmt.Sprint(i), TS: now + int64(i), Kind: "text", Text: "x", ExpiresTS: now + 99}); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.SetUnread(Story+"a@s", 1); err != nil {
		t.Fatal(err)
	}
	if got, err := db.Stories(); err != nil || len(got) != 1 || got[0].Count != 4 || got[0].Unread != 1 {
		t.Fatalf("Stories = %+v, %v", got, err)
	}
}

func TestSematanDiSatuChat(t *testing.T) {
	db := temp(t)
	now := time.Now().Unix()
	for i, until := range []int64{now + 100, 0, now - 1, now + 900, now + 500} {
		m := msg(string(rune('A'+i)), "isi")
		m.TS = now + int64(i)
		must(t, db.Save(m))
		must(t, db.Pin(m.Chat, m.ID, until))
	}
	other := msg("X", "chat lain")
	other.Chat = "lain@g.us"
	must(t, db.Save(other))
	must(t, db.Pin(other.Chat, "X", now+100))
	pins, err := db.Pins(msg("", "").Chat)
	must(t, err)
	got := ""
	for _, m := range pins {
		got += m.ID
	}
	if got != "EDA" { // yang terbaru di atas, tanpa yang sudah lewat waktunya
		t.Fatalf("sematan %q", got)
	}
}

func TestSuaraPolling(t *testing.T) {
	db := temp(t)
	p := msg("P", "Makan apa?\nNasi\nMie")
	p.Kind = "poll"
	must(t, db.Save(p))
	must(t, db.Vote(p.Chat, Reaction{ID: "P", Sender: "a", Emoji: "0", TS: 5}))
	must(t, db.Vote(p.Chat, Reaction{ID: "P", Sender: "b", Emoji: "0 1", TS: 6}))
	must(t, db.Vote(p.Chat, Reaction{ID: "P", Sender: "a", Emoji: "1", TS: 9}))
	must(t, db.Vote(p.Chat, Reaction{ID: "P", Sender: "a", Emoji: "0", TS: 7})) // datang terlambat
	must(t, db.Vote(p.Chat, Reaction{ID: "P", Sender: "c", Emoji: "", TS: 8}))
	votes, err := db.Votes(p.Chat, "P")
	must(t, err)
	if len(votes) != 2 || votes[0].Sender != "b" || votes[0].Emoji != "0 1" || votes[1].Sender != "a" || votes[1].Emoji != "1" {
		t.Fatalf("suara %+v", votes)
	}
	must(t, db.MergeJID("a", "z"))
	if n := count(t, db, `SELECT count(*) FROM votes WHERE sender_jid = 'z'`); n != 1 {
		t.Fatalf("suara setelah digabung: %d", n)
	}
	must(t, db.Delete(p.Chat, "P"))
	if n := count(t, db, `SELECT count(*) FROM votes`); n != 0 {
		t.Fatalf("%d suara tertinggal", n)
	}
}

func TestChannelTerpisah(t *testing.T) {
	db := temp(t)
	const berita, musik = "1@newsletter", "2@newsletter"
	now := time.Now().Unix()
	must(t, db.Save(msg("A", "chat biasa")))
	must(t, db.SetChannels(map[string]string{berita: "Berita", musik: "Musik"}))
	for i := range keepPosts + 20 {
		must(t, db.Save(Message{Chat: berita, Sender: berita, ID: fmt.Sprint("N", i), TS: now + int64(i), Kind: "text", Text: "kabar"}))
	}
	chats, err := db.Chats()
	must(t, err)
	if len(chats) != 1 {
		t.Fatalf("channel ikut di daftar chat: %+v", chats)
	}
	channels, err := db.Channels()
	must(t, err)
	if len(channels) != 2 || channels[0].Name != "Berita" || channels[0].Last.Text != "kabar" || channels[0].Unread != keepPosts || channels[1].Name != "Musik" {
		t.Fatalf("daftar channel %+v", channels)
	}
	if n := count(t, db, `SELECT count(*) FROM messages WHERE chat_jid = ?`, berita); n != keepPosts {
		t.Fatalf("%d kiriman tersimpan", n)
	}
	if n := count(t, db, `SELECT count(*) FROM messages WHERE chat_jid = ? AND id = 'N0'`, berita); n != 0 {
		t.Fatal("yang dibuang harusnya yang paling lama")
	}
	if n, _ := db.CountMessages(); n != 1 {
		t.Fatalf("terhitung %d pesan", n)
	}
	if hits, _ := db.Search("kabar", "", 10); len(hits) != 0 {
		t.Fatal("channel ikut di hasil pencarian")
	}
	must(t, db.SetChannels(map[string]string{musik: "Musik Baru"})) // berhenti diikuti
	channels, err = db.Channels()
	must(t, err)
	if len(channels) != 1 || channels[0].Name != "Musik Baru" {
		t.Fatalf("setelah berhenti mengikuti %+v", channels)
	}
	if n := count(t, db, `SELECT count(*) FROM messages`); n != 1 {
		t.Fatalf("%d pesan tersisa", n)
	}
}
