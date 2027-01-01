// Package store menyimpan chat dan pesan di SQLite. Build wajib pakai -tags sqlite_fts5.
package store

import (
	"database/sql"
	_ "embed"
	"errors"
	"fmt"
	"strings"
	"time"

	_ "github.com/mattn/go-sqlite3"
)

//go:embed schema.sql
var schema string

const version = 4

// upgrades[n] menaikkan database versi n ke n+1.
var upgrades = map[int]string{
	1: `ALTER TABLE messages ADD COLUMN addr TEXT NOT NULL DEFAULT '';
		CREATE INDEX messages_id ON messages (chat_jid, id)`,
	2: `ALTER TABLE messages ADD COLUMN starred INTEGER NOT NULL DEFAULT 0;
		ALTER TABLE messages ADD COLUMN pinned_until INTEGER NOT NULL DEFAULT 0;
		CREATE TABLE reactions (
			chat_jid TEXT NOT NULL, msg_id TEXT NOT NULL, sender_jid TEXT NOT NULL, emoji TEXT NOT NULL, ts INTEGER NOT NULL,
			PRIMARY KEY (chat_jid, msg_id, sender_jid)
		) WITHOUT ROWID`,
	3: `CREATE TABLE votes (
			chat_jid TEXT NOT NULL, msg_id TEXT NOT NULL, sender_jid TEXT NOT NULL, choice TEXT NOT NULL, ts INTEGER NOT NULL,
			PRIMARY KEY (chat_jid, msg_id, sender_jid)
		) WITHOUT ROWID;
		CREATE INDEX messages_pinned ON messages (chat_jid) WHERE pinned_until > 0`,
}

type DB struct{ *sql.DB }

// Story di depan JID adalah "chat" berisi status orang itu. Hilang setelah 24 jam, dan tidak ikut di daftar chat dan pencarian.
const Story = "status:"

// Channel di belakang JID adalah channel yang kita ikuti. Juga tidak ikut di daftar chat dan pencarian.
const Channel = "@newsletter"

const keepPosts = 200 // kiriman yang disimpan per channel, karena channel berita bisa puluhan sehari

type Chat struct {
	JID           string
	Name          string
	LastTS        int64
	Unread        int
	Pinned        bool
	Archived      bool
	MutedUntil    int64
	EphemeralSecs int64
	Count         int     // jumlah status yang masih ada. Cuma diisi Stories
	Last          Message // pesan terakhir, dipotong 200 huruf. ID kosong kalau belum ada. Cuma diisi Chats
}

type Message struct {
	Chat, Sender, ID string
	FromMe           bool
	TS               int64
	Kind, Text       string
	QuotedID         string
	Status           int
	EditedTS         int64
	Revoked          bool
	ExpiresTS        int64  // 0 = tidak kedaluwarsa
	Media            []byte // cuma diisi oleh Get
	Addr             string // alamat asli di server, kosong kalau sama dengan Chat dan Sender
	Starred          bool
	PinnedUntil      int64  // 0 = tidak disematkan
	Reactions        string // semua emoji, dipisah spasi. Diisi saat membaca saja
}

// Media adalah keterangan file di satu pesan, yang diketahui sebelum filenya diunduh. 0 berarti tidak disebutkan.
type Media struct {
	W, H, Secs int
	Size       int64
	Thumb      []byte // JPEG kecil dari pengirimnya, sering kosong untuk pesan lama
	Voice      bool   // rekaman dari WhatsApp, bukan file lagu
	Wave       []byte // tinggi gelombang suaranya, 0 sampai 100
	Round      bool   // video note, yang bentuknya bulat
	HasAudio   bool   // stiker bersuara (StickerMessage.AudioMessage)
	Name       string // nama file dokumen
	Pages      int
}

// Reaction adalah reaksi satu orang ke satu pesan. Emoji kosong berarti dicabut.
// Suara di polling bentuknya sama, dengan Emoji berisi nomor pilihannya mulai dari 0, dipisah spasi.
type Reaction struct {
	ID, Sender, Emoji string
	TS                int64 // milidetik
}

// About adalah detail satu chat dari server. Tidak disimpan di database, karena bisa berubah kapan saja.
type About struct {
	Text                     string // deskripsi grup, atau info di profil orangnya
	Name                     string // nama profil, cuma diisi untuk profil kita sendiri
	Created                  time.Time
	Count                    int      // jumlah anggota
	Members                  []Member // kosong untuk chat pribadi
	Admin, CanRename, CanAdd bool     // yang boleh kita lakukan
}

// Audience adalah siapa yang bisa melihat status kita. Nilai Mode sama dengan yang dipakai server.
type Audience struct {
	Mode string
	List []string // yang dikecualikan, atau yang boleh
}

const (
	AudienceAll    = "contacts"
	AudienceExcept = "blacklist"
	AudienceOnly   = "whitelist"
)

type Member struct {
	JID, Addr    string // Addr adalah alamat yang dipakai server di grup itu
	Admin, Owner bool
}

// OpenSQLite dipakai juga untuk session.db. Setelan ada di DSN supaya kena ke semua koneksi di pool.
func OpenSQLite(path string, cacheKB int) (*sql.DB, error) {
	db, err := sql.Open("sqlite3", fmt.Sprintf(
		"%s?_journal_mode=WAL&_synchronous=NORMAL&_foreign_keys=on&_busy_timeout=5000&_txlock=immediate&_cache_size=-%d", path, cacheKB))
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(2)
	return db, nil
}

func Open(path string) (*DB, error) {
	conn, err := OpenSQLite(path, 512)
	if err != nil {
		return nil, err
	}
	db := &DB{conn}
	if err := db.migrate(); err != nil {
		conn.Close()
		return nil, fmt.Errorf("buka %s: %w", path, err)
	}
	return db, nil
}

func (db *DB) migrate() error {
	return db.tx(func(tx *sql.Tx) error {
		var v int
		if err := tx.QueryRow(`PRAGMA user_version`).Scan(&v); err != nil {
			return err
		}
		switch {
		case v == version:
			return nil
		case v == 0:
			if _, err := tx.Exec(schema); err != nil {
				return err
			}
		case v < 0 || v > version:
			return fmt.Errorf("versi database %d tidak dikenal (tianshi ini memakai versi %d)", v, version)
		default:
			for ; v < version; v++ {
				if _, err := tx.Exec(upgrades[v]); err != nil {
					return err
				}
			}
		}
		_, err := tx.Exec(fmt.Sprintf(`PRAGMA user_version = %d`, version))
		return err
	})
}

func (db *DB) tx(fn func(*sql.Tx) error) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit()
}

// insert melewati pesan yang sudah ada dan melaporkan apakah pesannya baru.
func insert(tx *sql.Tx, m Message) (bool, error) {
	res, err := tx.Exec(`INSERT INTO messages (chat_jid, sender_jid, id, from_me, ts, kind, text, quoted_id, status, expires_ts, media, addr, starred)
		VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?) ON CONFLICT (chat_jid, sender_jid, id) DO NOTHING`,
		m.Chat, m.Sender, m.ID, m.FromMe, m.TS, m.Kind, m.Text, m.QuotedID, m.Status, m.ExpiresTS, m.Media, m.Addr, m.Starred)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	if err != nil || n == 0 {
		return false, err
	}
	_, err = tx.Exec(`UPDATE chats SET last_ts = max(last_ts, ?) WHERE jid = ?`, m.TS, m.Chat)
	return true, err
}

// Save menyimpan satu pesan yang baru masuk atau baru terkirim.
func (db *DB) Save(m Message) error {
	return db.tx(func(tx *sql.Tx) error {
		if _, err := tx.Exec(`INSERT INTO chats (jid) VALUES (?) ON CONFLICT DO NOTHING`, m.Chat); err != nil {
			return err
		}
		added, err := insert(tx, m)
		if err != nil || !added {
			return err
		}
		q := `UPDATE chats SET unread = unread + 1 WHERE jid = ?`
		if m.FromMe {
			q = `UPDATE chats SET unread = 0 WHERE jid = ?`
		}
		if _, err = tx.Exec(q, m.Chat); err != nil || !strings.HasSuffix(m.Chat, Channel) {
			return err
		}
		if _, err = tx.Exec(`DELETE FROM messages WHERE rowid IN (SELECT rowid FROM messages WHERE chat_jid = ? ORDER BY ts DESC, rowid DESC LIMIT -1 OFFSET ?)`,
			m.Chat, keepPosts); err != nil {
			return err
		}
		_, err = tx.Exec(`UPDATE chats SET unread = min(unread, ?) WHERE jid = ?`, keepPosts, m.Chat)
		return err
	})
}

// SetChannels mencatat nama channel yang diikuti, dan menghapus isi channel yang sudah tidak diikuti.
func (db *DB) SetChannels(names map[string]string) error {
	return db.tx(func(tx *sql.Tx) error {
		rows, err := tx.Query(`SELECT jid FROM chats WHERE jid LIKE '%' || ?`, Channel)
		if err != nil {
			return err
		}
		defer rows.Close()
		var gone []string
		for rows.Next() {
			var jid string
			if err := rows.Scan(&jid); err != nil {
				return err
			}
			if _, ok := names[jid]; !ok {
				gone = append(gone, jid)
			}
		}
		if err := rows.Err(); err != nil {
			return err
		}
		for _, jid := range gone {
			if _, err := tx.Exec(`DELETE FROM chats WHERE jid = ?`, jid); err != nil {
				return err
			}
		}
		for jid, name := range names {
			if err := setName(tx, jid, name); err != nil {
				return err
			}
		}
		return nil
	})
}

// SaveHistory menyimpan satu chat dari history sync. Unread chat yang sudah ada tidak ditimpa,
// karena pesan langsung bisa datang lebih dulu.
func (db *DB) SaveHistory(c Chat, msgs []Message, reactions []Reaction) error {
	return db.tx(func(tx *sql.Tx) error {
		if _, err := tx.Exec(`INSERT INTO chats (jid, name, unread, pinned, archived, muted_until, ephemeral_secs) VALUES (?,?,?,?,?,?,?)
			ON CONFLICT (jid) DO UPDATE SET name = coalesce(nullif(excluded.name, ''), name), pinned = excluded.pinned,
				archived = excluded.archived, muted_until = excluded.muted_until, ephemeral_secs = excluded.ephemeral_secs`,
			c.JID, c.Name, c.Unread, c.Pinned, c.Archived, c.MutedUntil, c.EphemeralSecs); err != nil {
			return err
		}
		for _, m := range msgs {
			if _, err := insert(tx, m); err != nil {
				return err
			}
		}
		for _, r := range reactions {
			if err := react(tx, c.JID, r); err != nil {
				return err
			}
		}
		return nil
	})
}

// execer adalah database atau satu transaksi di dalamnya.
type execer interface {
	Exec(string, ...any) (sql.Result, error)
}

func react(ex execer, chat string, r Reaction) error {
	_, err := ex.Exec(`INSERT INTO reactions VALUES (?,?,?,?,?) ON CONFLICT DO UPDATE SET emoji = excluded.emoji, ts = excluded.ts
		WHERE excluded.ts >= ts`, chat, r.ID, r.Sender, r.Emoji, r.TS)
	return err
}

func (db *DB) React(chat string, r Reaction) error { return react(db, chat, r) }

// Vote mencatat pilihan terakhir satu orang di satu polling.
func (db *DB) Vote(chat string, r Reaction) error { return vote(db, chat, r) }

func vote(ex execer, chat string, r Reaction) error {
	_, err := ex.Exec(`INSERT INTO votes VALUES (?,?,?,?,?) ON CONFLICT DO UPDATE SET choice = excluded.choice, ts = excluded.ts
		WHERE excluded.ts >= ts`, chat, r.ID, r.Sender, r.Emoji, r.TS)
	return err
}

func (db *DB) Star(chat, id string, on bool) error {
	_, err := db.Exec(`UPDATE messages SET starred = ? WHERE chat_jid = ? AND id = ?`, on, chat, id)
	return err
}

// Pin menyematkan pesan di dalam chat sampai until, atau melepasnya kalau until 0.
func (db *DB) Pin(chat, id string, until int64) error {
	_, err := db.Exec(`UPDATE messages SET pinned_until = ? WHERE chat_jid = ? AND id = ?`, until, chat, id)
	return err
}

// Delete menghapus satu pesan dari riwayat lokal.
func (db *DB) Delete(chat, id string) error {
	return db.tx(func(tx *sql.Tx) error {
		if _, err := tx.Exec(`DELETE FROM messages WHERE chat_jid = ? AND id = ?`, chat, id); err != nil {
			return err
		}
		return forget(tx, chat, id)
	})
}

// forget menghapus reaksi dan suara di pesan yang sudah tidak ada.
func forget(tx *sql.Tx, chat, id string) error {
	for _, table := range []string{"reactions", "votes"} {
		if _, err := tx.Exec(`DELETE FROM `+table+` WHERE chat_jid = ? AND msg_id = ?`, chat, id); err != nil {
			return err
		}
	}
	return nil
}

// Edit menimpa isi pesan. Hanya pengirim aslinya yang bisa.
func (db *DB) Edit(chat, sender, id, text string, ts int64) error {
	_, err := db.Exec(`UPDATE messages SET text = ?, edited_ts = ? WHERE chat_jid = ? AND sender_jid = ? AND id = ? AND revoked = 0`,
		text, ts, chat, sender, id)
	return err
}

// Revoke mengosongkan isi pesan yang ditarik.
func (db *DB) Revoke(chat, sender, id string) error {
	return db.tx(func(tx *sql.Tx) error {
		res, err := tx.Exec(`UPDATE messages SET revoked = 1, text = '', media = NULL, pinned_until = 0 WHERE chat_jid = ? AND sender_jid = ? AND id = ?`,
			chat, sender, id)
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err != nil || n == 0 {
			return err
		}
		return forget(tx, chat, id)
	})
}

func (db *DB) MarkRead(chat string) error { return db.SetUnread(chat, 0) }

func (db *DB) SetUnread(chat string, n int) error {
	_, err := db.Exec(`UPDATE chats SET unread = ? WHERE jid = ?`, n, chat)
	return err
}

func (db *DB) SetArchived(chat string, on bool) error {
	_, err := db.Exec(`UPDATE chats SET archived = ? WHERE jid = ?`, on, chat)
	return err
}

func (db *DB) SetPinned(chat string, on bool) error {
	_, err := db.Exec(`UPDATE chats SET pinned = ? WHERE jid = ?`, on, chat)
	return err
}

// DeleteChat menghapus satu chat beserta semua pesan, reaksi, dan suara polling di database lokal.
func (db *DB) DeleteChat(chat string) error {
	return db.tx(func(tx *sql.Tx) error {
		for _, table := range []string{"reactions", "votes"} {
			if _, err := tx.Exec(`DELETE FROM `+table+` WHERE chat_jid = ?`, chat); err != nil {
				return err
			}
		}
		_, err := tx.Exec(`DELETE FROM chats WHERE jid = ?`, chat) // messages dan FTS ikut terhapus lewat ON DELETE CASCADE + trigger
		return err
	})
}

func (db *DB) SetName(chat, name string) error { return setName(db, chat, name) }

func setName(ex execer, chat, name string) error {
	_, err := ex.Exec(`INSERT INTO chats (jid, name) VALUES (?, ?) ON CONFLICT (jid) DO UPDATE SET name = excluded.name`, chat, name)
	return err
}

func (db *DB) SetEphemeral(chat string, secs int64) error {
	_, err := db.Exec(`INSERT INTO chats (jid, ephemeral_secs) VALUES (?, ?)
		ON CONFLICT (jid) DO UPDATE SET ephemeral_secs = excluded.ephemeral_secs`, chat, secs)
	return err
}

func (db *DB) PurgeExpired() error {
	now := time.Now().Unix()
	return db.tx(func(tx *sql.Tx) error {
		for _, table := range []string{"reactions", "votes"} {
			if _, err := tx.Exec(`DELETE FROM `+table+` WHERE (chat_jid, msg_id) IN
				(SELECT chat_jid, id FROM messages WHERE expires_ts > 0 AND expires_ts <= ?)`, now); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(`DELETE FROM messages WHERE expires_ts > 0 AND expires_ts <= ?`, now); err != nil {
			return err
		}
		_, err := tx.Exec(`DELETE FROM chats WHERE jid LIKE 'status:%' AND NOT EXISTS (SELECT 1 FROM messages WHERE chat_jid = jid)`)
		return err
	})
}

// LIDs mengembalikan semua LID yang masih dipakai sebagai chat atau pengirim.
func (db *DB) LIDs() ([]string, error) {
	rows, err := db.Query(`SELECT jid FROM chats WHERE jid LIKE '%@lid' UNION SELECT sender_jid FROM messages WHERE sender_jid LIKE '%@lid'`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var jid string
		if err := rows.Scan(&jid); err != nil {
			return nil, err
		}
		out = append(out, jid)
	}
	return out, rows.Err()
}

// MergeJID memindahkan semua milik old ke new. Pesan yang sudah ada di new tidak digandakan.
func (db *DB) MergeJID(old, new string) error {
	return db.tx(func(tx *sql.Tx) error {
		for _, s := range []struct {
			q    string
			args []any
		}{
			{`INSERT INTO chats SELECT ?, name, last_ts, unread, pinned, archived, muted_until, ephemeral_secs FROM chats WHERE jid = ?
				ON CONFLICT (jid) DO UPDATE SET last_ts = max(last_ts, excluded.last_ts), unread = unread + excluded.unread`, []any{new, old}},
			{`UPDATE OR IGNORE messages SET chat_jid = ? WHERE chat_jid = ?`, []any{new, old}},
			{`UPDATE OR IGNORE messages SET sender_jid = ? WHERE sender_jid = ?`, []any{new, old}},
			{`DELETE FROM messages WHERE sender_jid = ?`, []any{old}},
			{`UPDATE OR REPLACE reactions SET chat_jid = ? WHERE chat_jid = ?`, []any{new, old}},
			{`UPDATE OR REPLACE reactions SET sender_jid = ? WHERE sender_jid = ?`, []any{new, old}},
			{`UPDATE OR REPLACE votes SET chat_jid = ? WHERE chat_jid = ?`, []any{new, old}},
			{`UPDATE OR REPLACE votes SET sender_jid = ? WHERE sender_jid = ?`, []any{new, old}},
			{`DELETE FROM chats WHERE jid = ?`, []any{old}},
		} {
			if _, err := tx.Exec(s.q, s.args...); err != nil {
				return err
			}
		}
		return nil
	})
}

func (db *DB) AddPending(id string, notif []byte) error {
	_, err := db.Exec(`INSERT INTO pending_history (id, notif) VALUES (?, ?) ON CONFLICT DO NOTHING`, id, notif)
	return err
}

// NextPending mengembalikan id kosong kalau antreannya habis.
func (db *DB) NextPending() (id string, notif []byte, err error) {
	err = db.QueryRow(`SELECT id, notif FROM pending_history ORDER BY rowid LIMIT 1`).Scan(&id, &notif)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	return id, notif, err
}

func (db *DB) DonePending(id string) error {
	_, err := db.Exec(`DELETE FROM pending_history WHERE id = ?`, id)
	return err
}

// Owner adalah nomor pemilik riwayat ini, kosong kalau belum pernah login.
func (db *DB) Owner() (owner string, err error) {
	err = db.QueryRow(`SELECT value FROM meta WHERE key = 'owner'`).Scan(&owner)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	return owner, err
}

func (db *DB) SetOwner(owner string) error {
	_, err := db.Exec(`INSERT INTO meta VALUES ('owner', ?) ON CONFLICT (key) DO UPDATE SET value = excluded.value`, owner)
	return err
}

// SetSelfInfo menyimpan Info/About profil yang terakhir dipasang dari whatsli beserta batas waktunya (unix detik),
// karena GetUserInfo pada whatsmeow belum membaca About ephemeral MEX yang baru.
func (db *DB) SetSelfInfo(text string, until int64) error {
	return db.tx(func(tx *sql.Tx) error {
		if _, err := tx.Exec(`INSERT INTO meta VALUES ('self_info', ?) ON CONFLICT (key) DO UPDATE SET value = excluded.value`, text); err != nil {
			return err
		}
		_, err := tx.Exec(`INSERT INTO meta VALUES ('self_info_until', ?) ON CONFLICT (key) DO UPDATE SET value = excluded.value`, fmt.Sprint(until))
		return err
	})
}

func (db *DB) SelfInfo() (text string, err error) {
	if err := db.QueryRow(`SELECT value FROM meta WHERE key = 'self_info'`).Scan(&text); errors.Is(err, sql.ErrNoRows) {
		return "", nil
	} else if err != nil {
		return "", err
	}
	var untilStr string
	if err := db.QueryRow(`SELECT value FROM meta WHERE key = 'self_info_until'`).Scan(&untilStr); err == nil {
		var until int64
		fmt.Sscan(untilStr, &until)
		if until > 0 && time.Now().Unix() >= until {
			return "", nil
		}
	}
	return text, nil
}
