package wa

import (
	"context"
	"errors"
	"fmt"
	"time"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"google.golang.org/protobuf/proto"

	"whatsli/internal/store"
)

// Send mengirim teks lewat koneksi yang sedang jalan dan mengembalikan ID pesannya.
// replyTo adalah ID pesan di chat yang sama, atau kosong.
func (c *Client) Send(ctx context.Context, chat, text, replyTo string) (string, error) {
	to, err := types.ParseJID(chat)
	if err != nil || !wanted(to) {
		return "", fmt.Errorf("tujuan tidak valid: %q", chat)
	}
	if text == "" {
		return "", errors.New("pesannya kosong")
	}
	if !c.wm.WaitForConnection(30 * time.Second) {
		return "", errors.New("tidak bisa tersambung ke WhatsApp")
	}
	secs, known, err := c.DB.EphemeralSecs(chat)
	if err != nil {
		return "", err
	}
	if !known && to.Server == types.DefaultUserServer {
		found, err := c.wm.IsOnWhatsApp(ctx, []string{"+" + to.User})
		if err != nil {
			return "", fmt.Errorf("cek nomor %s: %w", to.User, err)
		}
		if len(found) == 0 || !found[0].IsIn {
			return "", fmt.Errorf("nomor %s tidak terdaftar di WhatsApp", to.User)
		}
	}

	msg := &waE2E.Message{Conversation: &text}
	now := time.Now().Unix()
	m := store.Message{
		Chat: chat, Sender: c.canon(c.wm.Store.GetJID()), ID: c.wm.GenerateMessageID(),
		FromMe: true, TS: now, Kind: "text", Text: text, Status: store.StatusPending,
	}
	info := &waE2E.ContextInfo{}
	if replyTo != "" {
		quoted, ok, err := c.DB.Get(chat, replyTo)
		if err != nil {
			return "", err
		}
		if !ok || quoted.Revoked {
			return "", errors.New("pesan yang mau dibalas sudah tidak ada")
		}
		info, m.QuotedID = quote(quoted), replyTo
	}
	if secs > 0 { // chat ini memakai pesan sementara, jadi pesan kita ikut timernya
		info.Expiration, m.ExpiresTS = proto.Uint32(uint32(secs)), now+secs
	}
	if replyTo != "" || secs > 0 {
		msg = &waE2E.Message{ExtendedTextMessage: &waE2E.ExtendedTextMessage{Text: &text, ContextInfo: info}}
	}
	if err := c.DB.Save(m); err != nil {
		return "", err
	}
	c.Changed()
	defer func() { c.Changed() }()
	resp, err := c.wm.SendMessage(ctx, to, msg, whatsmeow.SendRequestExtra{ID: m.ID})
	if err != nil {
		return "", errors.Join(fmt.Errorf("gagal mengirim: %w", err), c.DB.SetStatus(chat, m.ID, store.StatusFailed, 0))
	}
	return m.ID, c.DB.SetStatus(chat, m.ID, store.StatusSent, resp.Timestamp.Unix())
}

// SendAndSync menyambung, mengirim satu pesan, dan menyimpan semua pesan yang tertunda sebelum putus.
func (c *Client) SendAndSync(ctx context.Context, chat, text string) (string, error) {
	type result struct {
		id  string
		err error
	}
	done := make(chan result, 1)
	c.sending.Add(1)
	go func() {
		defer c.sending.Add(-1)
		id, err := c.Send(ctx, chat, text, "")
		done <- result{id, err}
	}()
	if err := c.Sync(ctx, false, 2*time.Second); err != nil {
		select {
		case r := <-done: // pesannya mungkin sudah terkirim sebelum sync gagal
			return r.id, errors.Join(r.err, err)
		default:
			return "", err
		}
	}
	select {
	case r := <-done:
		return r.id, r.err
	case <-ctx.Done():
		return "", errors.New("dibatalkan, pesan mungkin belum terkirim")
	}
}

// MarkRead menandai semua pesan di chat sudah dibaca. notify menentukan apakah pengirimnya dapat centang biru.
func (c *Client) MarkRead(ctx context.Context, chat string, notify bool) error {
	unread, err := c.DB.Unread(chat)
	if err != nil {
		return err
	}
	type from struct{ chat, sender types.JID }
	ids := map[from][]types.MessageID{}
	for _, m := range unread {
		ch, sender := origin(m)
		ids[from{ch, sender}] = append(ids[from{ch, sender}], m.ID)
	}
	typ := types.ReceiptTypeRead
	if !notify {
		typ = types.ReceiptTypeReadSelf // cuma memberi tahu HP kita sendiri
	}
	for f, list := range ids {
		if err := c.wm.MarkRead(ctx, list, time.Now(), f.chat, f.sender, typ); err != nil {
			return fmt.Errorf("kirim tanda baca: %w", err)
		}
	}
	return c.DB.MarkRead(chat)
}

// Online melaporkan apakah koneksinya siap dipakai.
func (c *Client) Online() bool { return c.wm.IsConnected() && c.wm.IsLoggedIn() }

// Names mengembalikan nama tiap JID. Nama yang dibuat orangnya sendiri (bukan dari kontak kita) diawali "~".
func (c *Client) Names(ctx context.Context) (map[string]string, error) {
	names := map[string]string{}
	if !c.LoggedIn() {
		return names, nil
	}
	contacts, err := c.wm.Store.Contacts.GetAllContacts(ctx)
	if err != nil {
		return nil, err
	}
	for jid, info := range contacts {
		key := c.canon(jid)
		switch {
		case info.FullName != "":
			names[key] = info.FullName
		case names[key] != "": // satu orang bisa tercatat dua kali, sebagai nomor dan sebagai LID
		case info.BusinessName != "":
			names[key] = "~" + info.BusinessName
		case info.PushName != "":
			names[key] = "~" + info.PushName
		}
	}
	names[c.canon(c.wm.Store.GetJID())] = "Gw"
	return names, nil
}

// Number adalah nomor yang sedang login, kosong kalau belum login.
func (c *Client) Number() string { return c.wm.Store.GetJID().User }
