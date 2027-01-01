CREATE TABLE meta (key TEXT PRIMARY KEY, value TEXT NOT NULL);  -- owner: nomor pemilik riwayat ini

CREATE TABLE chats (
  jid            TEXT PRIMARY KEY,
  name           TEXT NOT NULL DEFAULT '',            -- cuma grup; nama kontak ada di store whatsmeow
  last_ts        INTEGER NOT NULL DEFAULT 0,
  unread         INTEGER NOT NULL DEFAULT 0,
  pinned         INTEGER NOT NULL DEFAULT 0,
  archived       INTEGER NOT NULL DEFAULT 0,
  muted_until    INTEGER NOT NULL DEFAULT 0,
  ephemeral_secs INTEGER NOT NULL DEFAULT 0           -- timer pesan sementara, dipakai saat mengirim
);
CREATE INDEX chats_recent ON chats (archived, pinned DESC, last_ts DESC);

CREATE TABLE messages (
  rowid      INTEGER PRIMARY KEY,
  chat_jid   TEXT NOT NULL REFERENCES chats(jid) ON DELETE CASCADE,
  id         TEXT NOT NULL,
  sender_jid TEXT NOT NULL,
  from_me    INTEGER NOT NULL,
  ts         INTEGER NOT NULL,
  kind       TEXT NOT NULL,                 -- text | image | video | audio | doc | sticker | viewonce | contact | location | poll | event | invite | pack | other
  text       TEXT NOT NULL DEFAULT '',      -- isi pesan atau caption
  quoted_id  TEXT NOT NULL DEFAULT '',
  status     INTEGER NOT NULL DEFAULT 0,    -- lihat Status* di query.go
  edited_ts  INTEGER NOT NULL DEFAULT 0,
  revoked    INTEGER NOT NULL DEFAULT 0,
  expires_ts INTEGER NOT NULL DEFAULT 0,    -- 0 = tidak kedaluwarsa
  media      BLOB,                          -- protobuf pesannya, bukan isi filenya
  addr       TEXT NOT NULL DEFAULT '',      -- "chat pengirim" seperti di server, kalau beda dari dua kolom di atas
  starred    INTEGER NOT NULL DEFAULT 0,
  pinned_until INTEGER NOT NULL DEFAULT 0,  -- disematkan di dalam chat sampai waktu ini
  UNIQUE (chat_jid, sender_jid, id)
);
CREATE INDEX messages_page ON messages (chat_jid, ts DESC, rowid DESC);
CREATE INDEX messages_id ON messages (chat_jid, id);
CREATE INDEX messages_pinned ON messages (chat_jid) WHERE pinned_until > 0;
CREATE INDEX messages_expiry ON messages (expires_ts) WHERE expires_ts > 0;

-- Satu orang satu reaksi per pesan. Emoji kosong berarti sudah dicabut, disimpan supaya reaksi lama tidak muncul lagi.
CREATE TABLE reactions (
  chat_jid TEXT NOT NULL, msg_id TEXT NOT NULL, sender_jid TEXT NOT NULL, emoji TEXT NOT NULL, ts INTEGER NOT NULL,  -- milidetik
  PRIMARY KEY (chat_jid, msg_id, sender_jid)
) WITHOUT ROWID;

-- Pilihan terakhir tiap orang di satu polling: nomor pilihannya mulai dari 0, dipisah spasi. Kosong berarti dicabut.
CREATE TABLE votes (
  chat_jid TEXT NOT NULL, msg_id TEXT NOT NULL, sender_jid TEXT NOT NULL, choice TEXT NOT NULL, ts INTEGER NOT NULL,  -- milidetik
  PRIMARY KEY (chat_jid, msg_id, sender_jid)
) WITHOUT ROWID;

CREATE VIRTUAL TABLE messages_fts USING fts5(
  text, content='messages', content_rowid='rowid', tokenize='unicode61'
);
CREATE TRIGGER messages_ai AFTER INSERT ON messages BEGIN
  INSERT INTO messages_fts(rowid, text) VALUES (new.rowid, new.text);
END;
CREATE TRIGGER messages_ad AFTER DELETE ON messages BEGIN
  INSERT INTO messages_fts(messages_fts, rowid, text) VALUES ('delete', old.rowid, old.text);
END;
CREATE TRIGGER messages_au AFTER UPDATE OF text ON messages BEGIN
  INSERT INTO messages_fts(messages_fts, rowid, text) VALUES ('delete', old.rowid, old.text);
  INSERT INTO messages_fts(rowid, text) VALUES (new.rowid, new.text);
END;

-- Blob history sync yang belum selesai diproses. Dihapus setelah semua pesannya tersimpan.
CREATE TABLE pending_history (id TEXT PRIMARY KEY, notif BLOB NOT NULL);
