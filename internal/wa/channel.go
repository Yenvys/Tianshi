package wa

import (
	"context"
	"fmt"
	"strings"
	"time"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"

	"github.com/Yenvys/Tianshi/internal/store"
)

const postsPerLoad = 50

func isChannel(chat string) bool { return strings.HasSuffix(chat, store.Channel) }

// Channels menyamakan daftar channel yang kita ikuti dengan yang ada di server.
func (c *Client) Channels(ctx context.Context) error {
	if !c.wm.WaitForConnection(30 * time.Second) {
		return errOffline
	}
	list, err := c.wm.GetSubscribedNewsletters(ctx)
	if err != nil {
		return fmt.Errorf("gagal mengambil daftar channel: %w", err)
	}
	names := map[string]string{}
	for _, n := range list {
		names[n.ID.String()] = n.ThreadMeta.Name.Text
	}
	return c.DB.SetChannels(names)
}

// Posts mengambil kiriman terbaru di satu channel. Yang masuk selama tersambung sudah tersimpan sendiri,
// jadi ini untuk yang lewat selama whatsli tertutup.
func (c *Client) Posts(ctx context.Context, chat string) error {
	jid, err := types.ParseJID(chat)
	if err != nil {
		return err
	}
	if !c.wm.WaitForConnection(30 * time.Second) {
		return errOffline
	}
	list, err := c.wm.GetNewsletterMessages(ctx, jid, &whatsmeow.GetNewsletterMessagesParams{Count: postsPerLoad})
	if err != nil {
		return fmt.Errorf("gagal mengambil isi channel: %w", err)
	}
	return c.keepPosts(chat, list)
}

func (c *Client) keepPosts(chat string, list []*types.NewsletterMessage) error {
	jid, err := types.ParseJID(chat)
	if err != nil {
		return err
	}
	var msgs []store.Message
	for _, p := range list {
		if p.Message == nil {
			continue
		}
		e := &events.Message{RawMessage: p.Message, Info: types.MessageInfo{ID: p.MessageID, Timestamp: p.Timestamp, MessageSource: types.MessageSource{Chat: jid, Sender: jid}}}
		if m, ok := c.convert(e.UnwrapRaw()); ok {
			msgs = append(msgs, m)
		}
	}
	return c.DB.SaveHistory(store.Chat{JID: chat}, msgs, nil)
}

func (c *Client) aboutChannel(ctx context.Context, jid types.JID) (a store.About, err error) {
	if !c.wm.WaitForConnection(30 * time.Second) {
		return a, errOffline
	}
	info, err := c.wm.GetNewsletterInfo(ctx, jid)
	if err != nil {
		return a, fmt.Errorf("gagal mengambil detail channel: %w", err)
	}
	t := info.ThreadMeta
	return store.About{Text: t.Description.Text, Created: t.CreationTime.Time, Count: t.SubscriberCount}, nil
}

// channelPhoto mengambil foto channel. Alamatnya tidak ada di tempat foto profil biasa. Kosong berarti tidak punya foto.
func (c *Client) channelPhoto(ctx context.Context, jid types.JID, full bool) ([]byte, error) {
	info, err := c.wm.GetNewsletterInfo(ctx, jid)
	if err != nil {
		return nil, err
	}
	pic := info.ThreadMeta.Preview
	if p := info.ThreadMeta.Picture; full && p != nil {
		pic = *p
	}
	switch {
	case pic.URL != "":
		return fetch(ctx, pic.URL)
	case strings.HasPrefix(pic.DirectPath, "/"):
		return fetch(ctx, "https://mmg.whatsapp.net"+pic.DirectPath)
	}
	return nil, nil
}
