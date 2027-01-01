package store

import (
	"database/sql"
	"slices"
	"strings"
	"time"
)

// Nilai kolom messages.status. Pesan dari history sync dan pesan orang lain tidak punya status.
const (
	StatusFailed    = -1
	StatusUnknown   = 0
	StatusPending   = 1
	StatusSent      = 2
	StatusDelivered = 3
	StatusRead      = 4
)

// Chats mengurutkan yang disematkan lalu yang terbaru di atas, dan yang diarsipkan di bawah.
func (db *DB) Chats() ([]Chat, error) {
	return db.talks(`last_ts > 0 AND jid NOT LIKE 'status:%' AND jid NOT LIKE '%@newsletter'`)
}

// Channels mengembalikan channel yang diikuti, yang terbaru di atas.
func (db *DB) Channels() ([]Chat, error) { return db.talks(`jid LIKE '%@newsletter'`) }

func (db *DB) talks(where string) ([]Chat, error) {
	return db.chats(`SELECT jid, name, last_ts, unread, pinned, archived, muted_until, ephemeral_secs,
		coalesce(m.id, ''), coalesce(sender_jid, ''), coalesce(from_me, 0), coalesce(kind, ''), coalesce(substr(text, 1, 200), ''), coalesce(revoked, 0), 0
		FROM chats LEFT JOIN messages m ON m.rowid = (SELECT rowid FROM messages
			WHERE chat_jid = jid AND (expires_ts = 0 OR expires_ts > ?) ORDER BY ts DESC, rowid DESC LIMIT 1)
		WHERE `+where+` ORDER BY archived, pinned DESC, last_ts DESC`, time.Now().Unix())
}

// Stories mengembalikan orang yang statusnya masih ada, yang terbaru di atas. Unread adalah jumlah yang belum dilihat.
func (db *DB) Stories() ([]Chat, error) {
	return db.chats(`SELECT jid, name, max(ts), min(unread, sum(from_me = 0)), 0, 0, 0, 0, '', '', 0, '', '', 0, count(*)
		FROM chats JOIN messages ON chat_jid = jid WHERE jid LIKE 'status:%' AND expires_ts > ? GROUP BY jid ORDER BY max(ts) DESC`, time.Now().Unix())
}

func (db *DB) chats(q string, args ...any) ([]Chat, error) {
	rows, err := db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Chat
	for rows.Next() {
		var c Chat
		if err := rows.Scan(&c.JID, &c.Name, &c.LastTS, &c.Unread, &c.Pinned, &c.Archived, &c.MutedUntil, &c.EphemeralSecs,
			&c.Last.ID, &c.Last.Sender, &c.Last.FromMe, &c.Last.Kind, &c.Last.Text, &c.Last.Revoked, &c.Count); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// EphemeralSecs mengembalikan timer pesan sementara. known false berarti chat-nya belum ada.
func (db *DB) EphemeralSecs(chat string) (secs int64, known bool, err error) {
	err = db.QueryRow(`SELECT ephemeral_secs FROM chats WHERE jid = ?`, chat).Scan(&secs)
	if err == sql.ErrNoRows {
		return 0, false, nil
	}
	return secs, err == nil, err
}

func (db *DB) CountMessages() (n int, err error) {
	err = db.QueryRow(`SELECT count(*) FROM messages WHERE chat_jid NOT LIKE 'status:%' AND chat_jid NOT LIKE '%@newsletter'`).Scan(&n)
	return n, err
}

// Messages mengembalikan n pesan terakhir di satu chat, urut lama ke baru.
func (db *DB) Messages(chat string, n int) ([]Message, error) {
	return db.Page(chat, 0, n)
}

// Page seperti Messages, tapi melewati skip pesan terbaru.
func (db *DB) Page(chat string, skip, n int) ([]Message, error) {
	return db.page(`chat_jid = ?`, skip, n, chat)
}

// Pins mengembalikan pesan yang sedang disematkan di satu chat, yang terbaru di atas.
func (db *DB) Pins(chat string) ([]Message, error) {
	out, err := db.messages(`chat_jid = ? AND pinned_until > 0 AND pinned_until > ?`, 3, chat, time.Now().Unix()) // batas dari WhatsApp juga tiga
	slices.Reverse(out)
	return out, err
}

// Search mencari pesan yang memuat semua kata (atau awalannya), urut lama ke baru. chat kosong berarti semua chat.
func (db *DB) Search(words, chat string, n int) ([]Message, error) {
	var q []string
	for _, w := range strings.Fields(words) {
		q = append(q, `"`+strings.ReplaceAll(w, `"`, `""`)+`"*`) // dikutip supaya bukan sintaks FTS
	}
	return db.messages(`rowid IN (SELECT rowid FROM messages_fts WHERE messages_fts MATCH ?) AND ? IN ('', chat_jid) AND chat_jid NOT LIKE 'status:%' AND chat_jid NOT LIKE '%@newsletter'`, n, strings.Join(q, " "), chat)
}

func (db *DB) messages(where string, n int, args ...any) ([]Message, error) {
	return db.page(where, 0, n, args...)
}

func (db *DB) page(where string, skip, n int, args ...any) ([]Message, error) {
	rows, err := db.Query(`SELECT chat_jid, sender_jid, id, from_me, ts, kind, text, quoted_id, status, edited_ts, revoked, expires_ts, addr, starred, pinned_until,
		coalesce((SELECT group_concat(emoji, ' ' ORDER BY ts) FROM reactions r WHERE r.chat_jid = messages.chat_jid AND r.msg_id = messages.id AND emoji <> ''), '')
		FROM messages WHERE `+where+` AND (expires_ts = 0 OR expires_ts > ?) ORDER BY ts DESC, rowid DESC LIMIT ? OFFSET ?`,
		append(args, time.Now().Unix(), n, skip)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Message
	for rows.Next() {
		var m Message
		if err := rows.Scan(&m.Chat, &m.Sender, &m.ID, &m.FromMe, &m.TS, &m.Kind, &m.Text, &m.QuotedID, &m.Status, &m.EditedTS, &m.Revoked, &m.ExpiresTS, &m.Addr,
			&m.Starred, &m.PinnedUntil, &m.Reactions); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	slices.Reverse(out)
	return out, rows.Err()
}

// Unread mengembalikan pesan masuk yang belum dibaca di satu chat, urut lama ke baru.
func (db *DB) Unread(chat string) ([]Message, error) {
	var n int
	if err := db.QueryRow(`SELECT unread FROM chats WHERE jid = ?`, chat).Scan(&n); err != nil || n == 0 {
		if err == sql.ErrNoRows {
			err = nil
		}
		return nil, err
	}
	return db.messages(`chat_jid = ? AND from_me = 0`, n, chat)
}

// Get mengambil satu pesan lengkap dengan medianya.
func (db *DB) Get(chat, id string) (m Message, ok bool, err error) {
	ms, err := db.messages(`chat_jid = ? AND id = ?`, 1, chat, id)
	if err != nil || len(ms) == 0 {
		return m, false, err
	}
	m = ms[0]
	err = db.QueryRow(`SELECT media FROM messages WHERE chat_jid = ? AND sender_jid = ? AND id = ?`, m.Chat, m.Sender, m.ID).Scan(&m.Media)
	return m, err == nil, err
}

// Reactions mengembalikan siapa saja yang memberi reaksi ke satu pesan.
func (db *DB) Reactions(chat, id string) (out []Reaction, err error) {
	return db.reactions(`SELECT msg_id, sender_jid, emoji, ts FROM reactions WHERE chat_jid = ? AND msg_id = ? AND emoji <> '' ORDER BY ts`, chat, id)
}

// Votes mengembalikan pilihan tiap orang di satu polling, tanpa yang sudah mencabutnya.
func (db *DB) Votes(chat, id string) (out []Reaction, err error) {
	return db.reactions(`SELECT msg_id, sender_jid, choice, ts FROM votes WHERE chat_jid = ? AND msg_id = ? AND choice <> '' ORDER BY ts`, chat, id)
}

func (db *DB) reactions(q, chat, id string) (out []Reaction, err error) {
	rows, err := db.Query(q, chat, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var r Reaction
		if err := rows.Scan(&r.ID, &r.Sender, &r.Emoji, &r.TS); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// Newer menghitung pesan yang lebih baru dari ts, untuk melompat ke hasil pencarian.
func (db *DB) Newer(chat string, ts int64) (n int, err error) {
	err = db.QueryRow(`SELECT count(*) FROM messages WHERE chat_jid = ? AND ts > ? AND (expires_ts = 0 OR expires_ts > ?)`,
		chat, ts, time.Now().Unix()).Scan(&n)
	return n, err
}

// Receipt menaikkan status pesan kita. Tanda terima bisa datang tidak berurutan, jadi statusnya tidak pernah mundur.
func (db *DB) Receipt(chat string, ids []string, status int) error {
	return db.tx(func(tx *sql.Tx) error {
		for _, id := range ids {
			if _, err := tx.Exec(`UPDATE messages SET status = ? WHERE chat_jid = ? AND id = ? AND from_me = 1 AND status BETWEEN 0 AND ?`,
				status, chat, id, status-1); err != nil {
				return err
			}
		}
		return nil
	})
}

// SetStatus mencatat hasil pengiriman pesan kita. ts 0 berarti waktunya tidak diubah.
func (db *DB) SetStatus(chat, id string, status int, ts int64) error {
	_, err := db.Exec(`UPDATE messages SET status = ?, ts = coalesce(nullif(?, 0), ts) WHERE chat_jid = ? AND id = ? AND from_me = 1`,
		status, ts, chat, id)
	return err
}

// Retext membaca ulang jenis dan teks pesan `other` yang tersimpan sebelum whatsli mengenalnya. Cuma jalan sekali per database.
func (db *DB) Retext(read func(media []byte) (kind, text string)) error {
	var done int
	if err := db.QueryRow(`SELECT count(*) FROM meta WHERE key = 'retext' AND value = '2'`).Scan(&done); err != nil || done > 0 {
		return err
	}
	return db.tx(func(tx *sql.Tx) error {
		rows, err := tx.Query(`SELECT rowid, media FROM messages WHERE kind = 'other' AND media IS NOT NULL`)
		if err != nil {
			return err
		}
		defer rows.Close()
		found := map[int64][2]string{}
		for rows.Next() {
			var id int64
			var media []byte
			if err := rows.Scan(&id, &media); err != nil {
				return err
			}
			if kind, text := read(media); kind != "" {
				found[id] = [2]string{kind, text}
			}
		}
		if err := rows.Err(); err != nil {
			return err
		}
		for id, f := range found {
			if _, err := tx.Exec(`UPDATE messages SET kind = ?, text = ? WHERE rowid = ?`, f[0], f[1], id); err != nil {
				return err
			}
		}
		_, err = tx.Exec(`INSERT INTO meta VALUES ('retext', '2') ON CONFLICT DO UPDATE SET value = excluded.value`)
		return err
	})
}
