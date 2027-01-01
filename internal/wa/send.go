package wa

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"

	"github.com/Yenvys/Tianshi/internal/store"
)

// Send mengirim teks lewat koneksi yang sedang jalan dan mengembalikan ID pesannya.
// replyTo adalah ID pesan di chat yang sama, atau kosong.
func (c *Client) Send(ctx context.Context, chat, text, replyTo string) (string, error) {
	if text == "" {
		return "", errors.New("pesannya kosong")
	}
	to, info, err := c.outgoing(ctx, chat, replyTo)
	if err != nil {
		return "", err
	}
	msg := &waE2E.Message{Conversation: &text}
	if to == types.StatusBroadcastJID {
		msg = storyText(text)
	} else if info != nil {
		msg = &waE2E.Message{ExtendedTextMessage: &waE2E.ExtendedTextMessage{Text: &text, ContextInfo: info}}
	}
	return c.post(ctx, to, chat, msg)
}

// outgoing memeriksa tujuan, menunggu koneksi, dan menyiapkan kutipan dan timer pesan sementara. info nil kalau tidak perlu.
func (c *Client) outgoing(ctx context.Context, chat, replyTo string) (to types.JID, info *waE2E.ContextInfo, err error) {
	if chat == store.Story+c.canon(c.wm.Store.GetJID()) { // yang bisa melihat ikut setelan privasi status di HP
		if !c.wm.WaitForConnection(30 * time.Second) {
			return to, nil, errOffline
		}
		who, err := c.wm.GetStatusPrivacy(ctx)
		if err != nil {
			return to, nil, fmt.Errorf("cek siapa yang bisa melihat: %w", err)
		}
		return types.StatusBroadcastJID, nil, leaks(who[0])
	}
	to, secs, err := c.recipient(ctx, chat)
	if err != nil {
		return to, nil, err
	}
	if replyTo != "" {
		quoted, ok, err := c.DB.Get(chat, replyTo)
		if err != nil {
			return to, nil, err
		}
		if !ok || quoted.Revoked {
			return to, nil, errGone
		}
		info = quote(quoted)
	}
	if secs > 0 { // chat ini memakai pesan sementara, jadi pesan kita ikut timernya
		if info == nil {
			info = &waE2E.ContextInfo{}
		}
		info.Expiration = proto.Uint32(uint32(secs))
	}
	return to, info, nil
}

var errOffline = errors.New("tidak bisa tersambung ke WhatsApp")

// storyText membuat status teks putih di atas hijau tua, seperti yang akan tampil di HP.
func storyText(text string) *waE2E.Message {
	return &waE2E.Message{ExtendedTextMessage: &waE2E.ExtendedTextMessage{Text: &text, TextArgb: proto.Uint32(0xffffffff),
		BackgroundArgb: proto.Uint32(0xff1f5c4d), Font: waE2E.ExtendedTextMessage_SYSTEM.Enum()}}
}

// reach memeriksa alamat chat dan menunggu koneksi.
func (c *Client) reach(chat string) (types.JID, error) {
	to, err := address(chat)
	if err != nil || !wanted(to) {
		return to, fmt.Errorf("tujuan tidak valid: %q", chat)
	}
	if !c.wm.WaitForConnection(30 * time.Second) {
		return to, errOffline
	}
	return to, nil
}

// recipient memeriksa tujuan dan menunggu koneksi. secs adalah timer pesan sementara di chat itu.
func (c *Client) recipient(ctx context.Context, chat string) (to types.JID, secs int64, err error) {
	if to, err = c.reach(chat); err != nil {
		return to, 0, err
	}
	secs, known, err := c.DB.EphemeralSecs(chat)
	if err != nil {
		return to, 0, err
	}
	if !known && to.Server == types.DefaultUserServer {
		found, err := c.wm.IsOnWhatsApp(ctx, []string{"+" + to.User})
		if err != nil {
			return to, 0, fmt.Errorf("cek nomor %s: %w", to.User, err)
		}
		if len(found) == 0 || !found[0].IsIn {
			return to, 0, fmt.Errorf("nomor %s tidak terdaftar di WhatsApp", to.User)
		}
	}
	return to, secs, nil
}

// post menyimpan msg sebagai pesan kita, mengirimnya, lalu mencatat hasilnya.
func (c *Client) post(ctx context.Context, to types.JID, chat string, msg *waE2E.Message) (string, error) {
	now := time.Now()
	m, _ := c.convert((&events.Message{RawMessage: msg, Info: types.MessageInfo{
		MessageSource: types.MessageSource{Chat: to, Sender: c.wm.Store.GetJID(), IsFromMe: true}, ID: c.wm.GenerateMessageID(), Timestamp: now}}).UnwrapRaw())
	m.Chat, m.Status = chat, store.StatusPending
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
// upto adalah pesan terakhir yang sudah dilihat, untuk status yang dibuka satu per satu. Kosong berarti semuanya.
func (c *Client) MarkRead(ctx context.Context, chat, upto string, notify bool) error {
	all, err := c.DB.Unread(chat)
	if err != nil {
		return err
	}
	unread := upTo(all, upto)
	type from struct{ chat, sender types.JID }
	ids := map[from][]types.MessageID{}
	for _, m := range unread {
		ch, sender := origin(m)
		ids[from{ch, sender}] = append(ids[from{ch, sender}], m.ID)
	}
	if isChannel(chat) { // tidak ada yang perlu diberi tahu
		clear(ids)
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
	return c.DB.SetUnread(chat, len(all)-len(unread))
}

func upTo(list []store.Message, id string) []store.Message {
	if id == "" {
		return list
	}
	return list[:slices.IndexFunc(list, func(m store.Message) bool { return m.ID == id })+1]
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
	names[c.canon(c.wm.Store.GetJID())] = "Anda"
	return names, nil
}

// Alias mengembalikan JID orang di balik "@angka" di isi pesan. Angkanya bisa LID, bisa nomor telepon.
func (c *Client) Alias(user string) string {
	return c.canon(types.NewJID(user, types.HiddenUserServer))
}

// Number adalah nomor yang sedang login, kosong kalau belum login.
func (c *Client) Number() string { return c.wm.Store.GetJID().User }
