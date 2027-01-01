package wa

import (
	"bufio"
	"bytes"
	"compress/zlib"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strings"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waCommon"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"

	"github.com/Yenvys/tianshi/internal/store"
)

// errBlob: isi blob-nya rusak, percuma dicoba lagi.
var errBlob = errors.New("blob history sync rusak")

const (
	fieldSyncType      = 1 // nomor field di proto HistorySync
	fieldConversations = 2
	fieldStatus        = 3
	batchSize          = 64 << 10
	maxField           = 256 << 20
)

func (c *Client) queueHistory(id string, n *waE2E.HistorySyncNotification) error {
	raw, err := proto.Marshal(n)
	if err != nil {
		return err
	}
	if err := c.DB.AddPending(id, raw); err != nil {
		return err
	}
	c.wake()
	return nil
}

func (c *Client) historyLoop(ctx context.Context) {
	// Sisa proses yang mati di tengah jalan. Isinya chat, jadi jangan ditinggal.
	old, _ := filepath.Glob(filepath.Join(c.dir, "history-*.tmp"))
	for _, f := range old {
		os.Remove(f)
	}
	for {
		select {
		case <-ctx.Done():
			return
		case <-c.kick:
		}
		err := c.drainHistory(ctx)
		if err == nil {
			err = c.mergeLIDs()
		}
		if err != nil && ctx.Err() == nil {
			c.log.Errorf("History sync belum selesai: %v", err)
		}
		c.historyErr.Store(err != nil)
	}
}

func (c *Client) drainHistory(ctx context.Context) error {
	for worked := false; ; worked = true {
		id, raw, err := c.DB.NextPending()
		if err != nil {
			return err
		}
		if id == "" {
			if worked {
				debug.FreeOSMemory()
				return c.DB.PurgeExpired()
			}
			return nil
		}
		var n waE2E.HistorySyncNotification
		if err := proto.Unmarshal(raw, &n); err != nil {
			err = errBlob
		} else {
			err = c.fetchHistory(ctx, id, &n)
		}
		if err != nil && !errors.Is(err, errBlob) {
			return err
		} else if err != nil {
			c.log.Errorf("History sync %s dilewati: %v", id, err)
		}
		if err := c.DB.DonePending(id); err != nil {
			return err
		}
		c.Changed()
	}
}

func (c *Client) fetchHistory(ctx context.Context, id string, n *waE2E.HistorySyncNotification) error {
	if inline := n.GetInitialHistBootstrapInlinePayload(); inline != nil {
		return c.processHistory(ctx, bytes.NewReader(inline))
	}
	f, err := os.CreateTemp(c.dir, "history-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	defer f.Close()
	err = c.wm.DownloadToFile(ctx, n, f)
	if errors.Is(err, whatsmeow.ErrMediaDownloadFailedWith403) || errors.Is(err, whatsmeow.ErrMediaDownloadFailedWith404) || errors.Is(err, whatsmeow.ErrMediaDownloadFailedWith410) {
		// Sudah hilang dari server. Minta HP mengunggah ulang; itu datang sebagai notifikasi baru.
		if rerr := c.wm.SendHistorySyncServerErrorReceipt(ctx, id, n.GetMediaKey()); rerr != nil {
			return rerr
		}
		return fmt.Errorf("%w: %w", errBlob, err)
	} else if err != nil {
		return err
	}
	return c.processHistory(ctx, f)
}

// processHistory membaca blob dua kali: dulu semua selain chat (mapping nomor-LID ada di belakang
// chat), lalu chat per potongan kecil, supaya blob utuh tidak pernah ada di memori.
func (c *Client) processHistory(ctx context.Context, blob io.ReadSeeker) error {
	var syncType, rest []byte
	err := readFields(blob, func(num protowire.Number, raw []byte) error {
		switch num {
		case fieldSyncType:
			syncType = slices.Clone(raw)
		case fieldConversations, fieldStatus:
			return nil
		}
		rest = append(rest, raw...)
		return nil
	})
	if err != nil {
		return err
	}
	if err := c.feed(ctx, rest); err != nil {
		return err
	}

	batch := slices.Clone(syncType)
	flush := func() error {
		if len(batch) == len(syncType) {
			return nil
		}
		err := c.feed(ctx, batch)
		batch = batch[:len(syncType)]
		return err
	}
	err = readFields(blob, func(num protowire.Number, raw []byte) error {
		if num != fieldConversations {
			return nil
		}
		batch = append(batch, raw...)
		if len(batch) < batchSize {
			return nil
		}
		return flush()
	})
	if err != nil {
		return err
	}
	return flush()
}

// feed menyuapkan potongan blob ke whatsmeow sebagai payload inline, supaya whatsmeow tetap
// menyimpan data internalnya (mapping LID, message secret, token privasi, dll.).
func (c *Client) feed(ctx context.Context, raw []byte) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	var z bytes.Buffer
	w, _ := zlib.NewWriterLevel(&z, zlib.NoCompression)
	w.Write(raw)
	w.Close()
	hs, err := c.wm.DownloadHistorySync(ctx, &waE2E.HistorySyncNotification{InitialHistBootstrapInlinePayload: z.Bytes()}, true)
	if err != nil {
		return fmt.Errorf("%w: %w", errBlob, err)
	}
	for _, conv := range hs.GetConversations() {
		jid, err := types.ParseJID(conv.GetID())
		if err != nil || !wanted(jid) {
			continue
		}
		chat := store.Chat{
			JID: c.canon(jid), Unread: int(conv.GetUnreadCount()), Pinned: conv.GetPinned() > 0, Archived: conv.GetArchived(),
			MutedUntil: int64(conv.GetMuteEndTime()), EphemeralSecs: int64(conv.GetEphemeralExpiration()),
		}
		if jid.Server == types.GroupServer {
			chat.Name = conv.GetName()
		}
		msgs := make([]store.Message, 0, len(conv.GetMessages()))
		var reactions []store.Reaction
		type pin struct{ at, until int64 }
		pins := map[string]pin{}
		keep := func(m *waE2E.Message, at int64) { // yang paling akhir yang berlaku
			if id, until := pinned(m, at); m.GetPinInChatMessage() != nil && at >= pins[id].at {
				pins[id] = pin{at, until}
			}
		}
		var bad error
		for _, hm := range conv.GetMessages() {
			e, err := c.wm.ParseWebMessage(jid, hm.GetMessage())
			if err != nil {
				bad = err
				continue
			}
			if m, ok := c.convert(e); ok {
				m.Starred = hm.GetMessage().GetStarred()
				msgs = append(msgs, m)
			}
			keep(e.Message, e.Info.Timestamp.Unix())
			for _, a := range hm.GetMessage().GetMessageAddOns() {
				keep(a.GetMessageAddOn(), a.GetSenderTimestampMS()/1000)
			}
			for _, r := range hm.GetMessage().GetReactions() {
				reactions = append(reactions, store.Reaction{ID: e.Info.ID, Sender: c.author(jid, r.GetKey()), Emoji: r.GetText(), TS: r.GetSenderTimestampMS()})
			}
		}
		if bad != nil {
			c.log.Errorf("Ada pesan riwayat di %s yang tidak bisa dibaca: %v", chat.JID, bad)
		}
		c.log.Debugf("Riwayat %s: %d dari %d disimpan, sisanya bukan isi chat", chat.JID, len(msgs), len(conv.GetMessages()))
		if err := c.DB.SaveHistory(chat, msgs, reactions); err != nil {
			return err
		}
		for id, p := range pins {
			if err := c.DB.Pin(chat.JID, id, p.until); err != nil {
				return err
			}
		}
		for _, hm := range conv.GetMessages() {
			for _, u := range hm.GetMessage().GetPollUpdates() {
				if err := c.voted(chat.JID, hm.GetMessage().GetKey().GetID(), c.author(jid, u.GetPollUpdateMessageKey()), u.GetVote(), u.GetSenderTimestampMS()); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// author adalah pengirim reaksi atau suara di riwayat chat.
func (c *Client) author(chat types.JID, key *waCommon.MessageKey) string {
	from := chat // di chat pribadi pengirimnya tidak ditulis
	if key.GetFromMe() {
		from = c.wm.Store.GetJID()
	} else if p, err := types.ParseJID(key.GetParticipant()); err == nil && !p.IsEmpty() {
		from = p
	}
	return c.canon(from)
}

// readFields membaca blob zlib dari awal dan memanggil fn untuk tiap field teratas, lengkap dengan
// tag-nya. raw hanya berlaku selama fn berjalan.
func readFields(blob io.ReadSeeker, fn func(num protowire.Number, raw []byte) error) error {
	if _, err := blob.Seek(0, io.SeekStart); err != nil {
		return err
	}
	z, err := zlib.NewReader(bufio.NewReader(blob))
	if err != nil {
		return fmt.Errorf("%w: %w", errBlob, err)
	}
	r := bufio.NewReader(z)
	var raw []byte
	for {
		tag, err := binary.ReadUvarint(r)
		if err == io.EOF {
			return nil
		} else if err != nil {
			return fmt.Errorf("%w: %w", errBlob, err)
		}
		num, typ := protowire.DecodeTag(tag)
		raw = protowire.AppendVarint(raw[:0], tag)
		size := uint64(0)
		switch typ {
		case protowire.VarintType, protowire.BytesType:
			v, err := binary.ReadUvarint(r)
			if err != nil {
				return fmt.Errorf("%w: %w", errBlob, err)
			}
			raw = protowire.AppendVarint(raw, v)
			if typ == protowire.BytesType {
				size = v
			}
		case protowire.Fixed32Type:
			size = 4
		case protowire.Fixed64Type:
			size = 8
		default:
			return fmt.Errorf("%w: tipe field %d", errBlob, typ)
		}
		if size > maxField {
			return fmt.Errorf("%w: field %d berukuran %d byte", errBlob, num, size)
		}
		start := len(raw)
		raw = slices.Grow(raw, int(size))[:start+int(size)]
		if _, err := io.ReadFull(r, raw[start:]); err != nil {
			return fmt.Errorf("%w: %w", errBlob, err)
		}
		if err := fn(num, raw); err != nil {
			return err
		}
	}
}

// mergeLIDs menyatukan chat dan pengirim yang tersimpan sebagai LID sebelum nomornya diketahui.
func (c *Client) mergeLIDs() error {
	lids, err := c.DB.LIDs()
	if err != nil {
		return err
	}
	for _, lid := range lids {
		who := strings.TrimPrefix(lid, store.Story)
		jid, err := types.ParseJID(who)
		if err != nil {
			continue
		}
		if pn := c.canon(jid); pn != who {
			if err := c.DB.MergeJID(lid, strings.TrimSuffix(lid, who)+pn); err != nil {
				return err
			}
		}
	}
	return nil
}
