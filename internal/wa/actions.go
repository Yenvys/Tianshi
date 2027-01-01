package wa

import (
	"context"
	"errors"
	"fmt"
	"time"

	"go.mau.fi/whatsmeow/appstate"
	"go.mau.fi/whatsmeow/proto/waCommon"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/proto/waSyncAction"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"

	"github.com/Yenvys/Tianshi/internal/store"
)

var errGone = errors.New("pesannya sudah tidak ada")

// target mengambil pesan yang mau diapa-apakan, dan memastikan koneksinya siap.
func (c *Client) target(chat, id string) (to types.JID, m store.Message, err error) {
	if to, err = address(chat); err != nil {
		return to, m, err
	}
	m, ok, err := c.DB.Get(chat, id)
	switch {
	case err != nil:
		return to, m, err
	case !ok || m.Revoked:
		return to, m, errGone
	case !c.Online():
		return to, m, errors.New("sedang tidak tersambung ke WhatsApp")
	}
	return to, m, nil
}

// React memberi reaksi ke satu pesan, atau mencabutnya kalau emoji kosong.
func (c *Client) React(ctx context.Context, chat, id, emoji string) error {
	to, m, err := c.target(chat, id)
	if err != nil {
		return err
	}
	_, sender := origin(m)
	msg := c.wm.BuildReaction(to, sender, id, emoji)
	if _, err := c.wm.SendMessage(ctx, to, msg); err != nil {
		return fmt.Errorf("gagal memberi reaksi: %w", err)
	}
	return c.DB.React(chat, store.Reaction{ID: id, Sender: c.canon(c.wm.Store.GetJID()), Emoji: emoji, TS: msg.ReactionMessage.GetSenderTimestampMS()})
}

// Pin menyematkan pesan di dalam chat untuk semua orang selama d, atau melepasnya kalau d 0.
func (c *Client) Pin(ctx context.Context, chat, id string, d time.Duration) error {
	to, m, err := c.target(chat, id)
	if err != nil {
		return err
	}
	_, sender := origin(m)
	now, until, typ := time.Now(), int64(0), waE2E.PinInChatMessage_UNPIN_FOR_ALL
	msg := &waE2E.Message{PinInChatMessage: &waE2E.PinInChatMessage{Key: c.wm.BuildMessageKey(to, sender, id), SenderTimestampMS: proto.Int64(now.UnixMilli())}}
	if d > 0 {
		typ, until = waE2E.PinInChatMessage_PIN_FOR_ALL, now.Add(d).Unix()
		msg.MessageContextInfo = &waE2E.MessageContextInfo{MessageAddOnDurationInSecs: proto.Uint32(uint32(d.Seconds()))}
	}
	msg.PinInChatMessage.Type = typ.Enum()
	if _, err := c.wm.SendMessage(ctx, to, msg); err != nil {
		return fmt.Errorf("gagal menyematkan: %w", err)
	}
	return c.DB.Pin(chat, id, until)
}

// Star memberi atau mencabut bintang. Cuma kelihatan di perangkat kita sendiri.
func (c *Client) Star(ctx context.Context, chat, id string, on bool) error {
	_, m, err := c.target(chat, id)
	if err != nil {
		return err
	}
	ch, sender := starAddress(m)
	if err := c.wm.SendAppState(ctx, appstate.BuildStar(ch, sender, id, m.FromMe, on)); err != nil {
		return fmt.Errorf("gagal memberi bintang: %w", err)
	}
	return c.DB.Star(chat, id, on)
}

// starAddress: pengirim cuma ditulis untuk pesan orang lain di grup. Selain itu diisi chat-nya, yang oleh BuildStar dijadikan "0".
func starAddress(m store.Message) (chat, sender types.JID) {
	chat, sender = origin(m)
	if m.FromMe || chat.Server != types.GroupServer {
		sender = chat
	}
	return chat, sender
}

// Edit mengganti teks pesan kita sendiri.
func (c *Client) Edit(ctx context.Context, chat, id, text string) error {
	to, m, err := c.target(chat, id)
	if err != nil {
		return err
	}
	if !m.FromMe || m.Kind != "text" {
		return errors.New("cuma pesan teks sendiri yang bisa diedit")
	}
	if _, err := c.wm.SendMessage(ctx, to, c.wm.BuildEdit(to, id, &waE2E.Message{Conversation: &text})); err != nil {
		return fmt.Errorf("gagal mengedit: %w", err)
	}
	return c.DB.Edit(chat, m.Sender, id, text, time.Now().Unix())
}

// Delete menghapus pesan untuk kita saja, di semua perangkat kita, atau untuk semua orang.
func (c *Client) Delete(ctx context.Context, chat, id string, everyone bool) error {
	if m, ok, err := c.DB.Get(chat, id); err == nil && ok && m.Status == store.StatusFailed {
		return c.DB.Delete(chat, id) // tidak pernah sampai ke server
	}
	to, m, err := c.target(chat, id)
	if errors.Is(err, errGone) && !everyone && m.Revoked {
		return c.DB.Delete(chat, id) // pesan yang sudah ditarik tinggal dibersihkan dari layar
	}
	if err != nil {
		return err
	}
	if !everyone {
		if err := c.wm.SendAppState(ctx, deletePatch(m)); err != nil {
			return fmt.Errorf("gagal menghapus: %w", err)
		}
		return c.DB.Delete(chat, id)
	}
	if !m.FromMe {
		if to.Server != types.GroupServer {
			return errors.New("cuma pesan sendiri yang bisa dihapus untuk semua orang")
		}
		info, err := c.wm.GetGroupInfo(ctx, to)
		if err != nil {
			return groupError(err)
		}
		if !c.about(info).Admin {
			return errors.New("cuma admin yang bisa menghapus pesan orang lain untuk semua orang")
		}
		_, sender := origin(m)
		if _, err := c.wm.SendMessage(ctx, to, c.wm.BuildRevoke(to, sender, id)); err != nil {
			return fmt.Errorf("gagal menghapus: %w", err)
		}
		return c.DB.Revoke(chat, m.Sender, id)
	}
	if _, err := c.wm.SendMessage(ctx, to, c.wm.BuildRevoke(to, types.EmptyJID, id)); err != nil {
		return fmt.Errorf("gagal menghapus: %w", err)
	}
	if to == types.StatusBroadcastJID {
		return c.DB.Delete(chat, id)
	}
	return c.DB.Revoke(chat, m.Sender, id)
}

// deletePatch belum disediakan whatsmeow. Bentuknya sama dengan bintang.
func deletePatch(m store.Message) appstate.PatchInfo {
	chat, sender := starAddress(m)
	mine, participant := "0", sender.String()
	if m.FromMe {
		mine = "1"
	}
	if sender == chat {
		participant = "0"
	}
	return appstate.PatchInfo{Type: appstate.WAPatchRegularHigh, Mutations: []appstate.MutationInfo{{
		Index:   []string{appstate.IndexDeleteMessageForMe, chat.String(), m.ID, mine, participant},
		Version: 3,
		Value: &waSyncAction.SyncActionValue{DeleteMessageForMeAction: &waSyncAction.DeleteMessageForMeAction{
			DeleteMedia: proto.Bool(false), MessageTimestamp: proto.Int64(m.TS)}},
	}}}
}

// Forward meneruskan satu pesan ke chat lain.
func (c *Client) Forward(ctx context.Context, chat, id, toChat string) error {
	_, m, err := c.target(chat, id)
	if err != nil {
		return err
	}
	to, secs, err := c.recipient(ctx, toChat)
	if err != nil {
		return err
	}
	msg, err := forwarded(m, secs)
	if err != nil {
		return err
	}
	_, err = c.post(ctx, to, toChat, msg)
	return err
}

// forwarded membuat salinan m tanpa kutipan dan data internal pesan aslinya.
// shortcut: file medianya tidak diunggah ulang, jadi media lama yang sudah hilang dari server tidak bisa dibuka penerima.
func forwarded(m store.Message, secs int64) (*waE2E.Message, error) {
	src := &waE2E.Message{ExtendedTextMessage: &waE2E.ExtendedTextMessage{Text: &m.Text}}
	if m.Kind != "text" {
		src = &waE2E.Message{}
		if err := proto.Unmarshal(m.Media, src); err != nil {
			return nil, err
		}
	}
	if child := src.GetAssociatedChildMessage().GetMessage(); child != nil {
		src = child
	}
	info := &waE2E.ContextInfo{}
	if secs > 0 {
		info.Expiration = proto.Uint32(uint32(secs))
	}
	if !m.FromMe {
		_, _, old := content(src)
		info.IsForwarded, info.ForwardingScore = proto.Bool(true), proto.Uint32(old.GetForwardingScore()+1)
	}
	switch {
	case m.Kind == "viewonce":
	case src.ExtendedTextMessage != nil:
		src.ExtendedTextMessage.ContextInfo = info
		return &waE2E.Message{ExtendedTextMessage: src.ExtendedTextMessage}, nil
	case src.ImageMessage != nil:
		src.ImageMessage.ContextInfo = info
		return &waE2E.Message{ImageMessage: src.ImageMessage}, nil
	case src.VideoMessage != nil:
		src.VideoMessage.ContextInfo = info
		return &waE2E.Message{VideoMessage: src.VideoMessage}, nil
	case src.PtvMessage != nil:
		src.PtvMessage.ContextInfo = info
		return &waE2E.Message{PtvMessage: src.PtvMessage}, nil
	case src.AudioMessage != nil:
		src.AudioMessage.ContextInfo = info
		return &waE2E.Message{AudioMessage: src.AudioMessage}, nil
	case src.StickerMessage != nil:
		src.StickerMessage.ContextInfo = info
		return &waE2E.Message{StickerMessage: src.StickerMessage}, nil
	case src.DocumentMessage != nil:
		src.DocumentMessage.ContextInfo = info
		return &waE2E.Message{DocumentMessage: src.DocumentMessage}, nil
	case src.ContactMessage != nil:
		src.ContactMessage.ContextInfo = info
		return &waE2E.Message{ContactMessage: src.ContactMessage}, nil
	case src.ContactsArrayMessage != nil:
		src.ContactsArrayMessage.ContextInfo = info
		return &waE2E.Message{ContactsArrayMessage: src.ContactsArrayMessage}, nil
	case src.LocationMessage != nil:
		src.LocationMessage.ContextInfo = info
		return &waE2E.Message{LocationMessage: src.LocationMessage}, nil
	}
	return nil, errors.New("jenis pesan ini tidak bisa diteruskan")
}

func (c *Client) chatTarget(chat string) (types.JID, error) {
	to, err := address(chat)
	if err != nil {
		return to, err
	}
	if !c.Online() {
		return to, errors.New("sedang tidak tersambung ke WhatsApp")
	}
	return to, nil
}

func (c *Client) lastKey(chat string) (time.Time, *waCommon.MessageKey, error) {
	msgs, err := c.DB.Messages(chat, 1)
	if err != nil || len(msgs) == 0 {
		return time.Time{}, nil, err
	}
	m := msgs[0]
	to, sender := origin(m)
	key := &waCommon.MessageKey{
		RemoteJID: proto.String(to.String()),
		FromMe:    proto.Bool(m.FromMe),
		ID:        proto.String(m.ID),
	}
	if !m.FromMe && to.Server == types.GroupServer {
		key.Participant = proto.String(sender.String())
	}
	return time.Unix(m.TS, 0), key, nil
}

// PinChat menyematkan atau melepas sematan satu chat di daftar chat.
func (c *Client) PinChat(ctx context.Context, chat string, on bool) error {
	to, err := c.chatTarget(chat)
	if err != nil {
		return err
	}
	if err := c.wm.SendAppState(ctx, appstate.BuildPin(to, on)); err != nil {
		return fmt.Errorf("gagal menyematkan chat: %w", err)
	}
	return c.DB.SetPinned(chat, on)
}

// ArchiveChat mengarsipkan atau mengeluarkan satu chat dari arsip.
// Mengarsipkan otomatis melepas sematan, sama seperti di WhatsApp HP.
func (c *Client) ArchiveChat(ctx context.Context, chat string, on bool) error {
	to, err := c.chatTarget(chat)
	if err != nil {
		return err
	}
	lastTS, lastKey, err := c.lastKey(chat)
	if err != nil {
		return err
	}
	if err := c.wm.SendAppState(ctx, appstate.BuildArchive(to, on, lastTS, lastKey)); err != nil {
		return fmt.Errorf("gagal mengarsipkan chat: %w", err)
	}
	if err := c.DB.SetArchived(chat, on); err != nil {
		return err
	}
	if on {
		return c.DB.SetPinned(chat, false)
	}
	return nil
}

// DeleteChat menghapus satu chat di perangkat tertaut dan di database lokal.
func (c *Client) DeleteChat(ctx context.Context, chat string) error {
	to, err := c.chatTarget(chat)
	if err != nil {
		return err
	}
	lastTS, lastKey, err := c.lastKey(chat)
	if err != nil {
		return err
	}
	if err := c.wm.SendAppState(ctx, appstate.BuildDeleteChat(to, lastTS, lastKey, false)); err != nil {
		return fmt.Errorf("gagal menghapus chat: %w", err)
	}
	return c.DB.DeleteChat(chat)
}

// Blocked mengembalikan daftar JID yang sedang diblokir.
func (c *Client) Blocked(ctx context.Context) (map[string]bool, error) {
	if !c.Online() {
		return nil, errOffline
	}
	bl, err := c.wm.GetBlocklist(ctx, "")
	if err != nil {
		return nil, fmt.Errorf("gagal membaca daftar blokir: %w", err)
	}
	out := make(map[string]bool, len(bl.Items))
	for _, it := range bl.Items {
		if !it.PN.IsEmpty() {
			out[c.canon(it.PN)] = true
		}
		if !it.LID.IsEmpty() {
			out[c.canon(it.LID)] = true
		}
	}
	return out, nil
}

// SetBlocked memblokir atau membuka blokir satu kontak pribadi.
func (c *Client) SetBlocked(ctx context.Context, chat string, on bool) error {
	to, err := c.chatTarget(chat)
	if err != nil {
		return err
	}
	if to.Server != types.DefaultUserServer && to.Server != types.HiddenUserServer {
		return errors.New("cuma kontak pribadi yang bisa diblokir")
	}
	action := events.BlocklistChangeActionUnblock
	if on {
		action = events.BlocklistChangeActionBlock
	}
	if _, err := c.wm.UpdateBlocklist(ctx, to, action, ""); err != nil {
		return fmt.Errorf("gagal mengubah blokir: %w", err)
	}
	return nil
}
