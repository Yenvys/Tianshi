package wa

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"time"

	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"

	"github.com/Yenvys/Tianshi/internal/store"
)

// wanted: hanya chat pribadi dan grup. Status dan channel diurus terpisah.
func wanted(chat types.JID) bool {
	switch chat.Server {
	case types.DefaultUserServer, types.LegacyUserServer, types.HiddenUserServer, types.GroupServer:
		return true
	}
	return false
}

// canon menyamakan identitas: nomor telepon kalau diketahui, LID kalau belum.
func (c *Client) canon(jid types.JID) string {
	jid = jid.ToNonAD()
	switch jid.Server {
	case types.LegacyUserServer:
		jid.Server = types.DefaultUserServer
	case types.HiddenUserServer:
		if pn, err := c.wm.Store.LIDs.GetPNForLID(context.Background(), jid); err == nil && !pn.IsEmpty() {
			jid = pn.ToNonAD()
		}
	}
	return jid.String()
}

func (c *Client) base(info types.MessageInfo, kind string) store.Message {
	sender := info.Sender
	if info.IsFromMe {
		sender = c.wm.Store.GetJID() // aman walau perangkat baru saja dicabut
	}
	m := store.Message{
		Chat: c.canon(info.Chat), Sender: c.canon(sender), ID: info.ID,
		FromMe: info.IsFromMe, TS: info.Timestamp.Unix(), Kind: kind,
	}
	if info.Chat == types.StatusBroadcastJID {
		m.Chat, m.ExpiresTS = store.Story+m.Sender, m.TS+24*60*60
	}
	if addr := info.Chat.ToNonAD().String() + " " + info.Sender.ToNonAD().String(); addr != m.Chat+" "+m.Sender {
		m.Addr = addr
	}
	return m
}

// address menerjemahkan chat ke alamat tujuan. ParseJID saja akan membaca chat status sebagai nomor biasa.
func address(chat string) (types.JID, error) {
	if strings.HasPrefix(chat, store.Story) {
		return types.StatusBroadcastJID, nil
	}
	return types.ParseJID(chat)
}

// origin mengembalikan alamat chat dan pengirim seperti yang dikenal server.
func origin(m store.Message) (chat, sender types.JID) {
	c, s, ok := strings.Cut(m.Addr, " ")
	if !ok {
		c, s = m.Chat, m.Sender
	}
	chat, _ = types.ParseJID(c)
	sender, _ = types.ParseJID(s)
	return chat, sender
}

// quote membuat kutipan untuk membalas m.
func quote(m store.Message) *waE2E.ContextInfo {
	_, sender := origin(m)
	quoted := &waE2E.Message{}
	if m.Media == nil || proto.Unmarshal(m.Media, quoted) != nil {
		quoted = &waE2E.Message{Conversation: proto.String(m.Text)}
	}
	return &waE2E.ContextInfo{StanzaID: proto.String(m.ID), Participant: proto.String(sender.String()), QuotedMessage: quoted}
}

func (c *Client) ingest(e *events.Message) error {
	if e.Info.Chat.Server == types.NewsletterServer {
		m, ok := c.convert(e)
		if !ok {
			return nil
		}
		return c.DB.Save(m)
	}
	story := e.Info.Chat == types.StatusBroadcastJID
	if !story && !wanted(e.Info.Chat) {
		return nil
	}
	if err := c.DB.PurgeExpired(); err != nil {
		return err
	}
	pm := e.Message.GetProtocolMessage()
	if story && (e.Message.GetReactionMessage() != nil || e.Message.GetPinInChatMessage() != nil) {
		return nil
	}
	if r := e.Message.GetReactionMessage(); r.GetKey().GetID() != "" {
		who := c.base(e.Info, "")
		return c.DB.React(who.Chat, store.Reaction{ID: r.GetKey().GetID(), Sender: who.Sender, Emoji: r.GetText(), TS: r.GetSenderTimestampMS()})
	}
	if e.Message.GetPollUpdateMessage() != nil {
		return c.votedLive(e)
	}
	if e.Message.GetPinInChatMessage() != nil {
		id, until := pinned(e.Message, e.Info.Timestamp.Unix())
		return c.DB.Pin(c.canon(e.Info.Chat), id, until)
	}
	if pm == nil {
		m, ok := c.convert(e)
		if !ok {
			return nil
		}
		if err := c.DB.Save(m); err != nil {
			return err
		}
		// Pesan lama yang baru sampai setelah lama terputus cukup kelihatan dari jumlahnya.
		if !story && !m.FromMe && time.Since(e.Info.Timestamp) < time.Minute && !c.muted(context.Background(), e.Info.Chat) {
			c.Incoming(m)
		}
		return nil
	}
	who, id := c.base(e.Info, ""), pm.GetKey().GetID()
	switch pm.GetType() {
	case waE2E.ProtocolMessage_REVOKE:
		if story { // chat-nya milik pengirimnya sendiri, jadi orang lain tidak bisa menghapusnya
			return c.DB.Delete(who.Chat, id)
		}
		author := who.Sender
		if e.Info.Edit == types.EditAttributeAdminRevoke {
			jid, err := types.ParseJID(pm.GetKey().GetParticipant())
			if err != nil {
				return nil
			}
			author = c.canon(jid)
		}
		return c.DB.Revoke(who.Chat, author, id)
	case waE2E.ProtocolMessage_MESSAGE_EDIT:
		_, text, _ := content(pm.GetEditedMessage())
		return c.DB.Edit(who.Chat, who.Sender, id, text, who.TS)
	case waE2E.ProtocolMessage_EPHEMERAL_SETTING:
		return c.DB.SetEphemeral(who.Chat, int64(pm.GetEphemeralExpiration()))
	}
	return nil
}

// pinned membaca satu sematan yang dibuat pada at: pesan yang mana, dan sampai kapan. 0 berarti dilepas.
func pinned(m *waE2E.Message, at int64) (id string, until int64) {
	p := m.GetPinInChatMessage()
	if p.GetType() == waE2E.PinInChatMessage_PIN_FOR_ALL {
		until = at + int64(cmp.Or(m.GetMessageContextInfo().GetMessageAddOnDurationInSecs(), 7*24*60*60)) // tujuh hari adalah bawaan WhatsApp
	}
	return p.GetKey().GetID(), until
}

// convert mengembalikan false untuk yang bukan isi chat, misalnya reaction dan pertukaran kunci.
func (c *Client) convert(e *events.Message) (store.Message, bool) {
	kind, text, ctx := content(e.Message)
	if kind == "" {
		return store.Message{}, false
	}
	if e.IsViewOnce {
		return c.base(e.Info, "viewonce"), true
	}
	m := c.base(e.Info, kind)
	m.Text, m.QuotedID = text, ctx.GetStanzaID()
	if secs := ctx.GetExpiration(); secs > 0 && m.ExpiresTS == 0 {
		m.ExpiresTS = m.TS + int64(secs)
	}
	if web := e.SourceWebMsg; web.GetEphemeralDuration() > 0 {
		m.ExpiresTS = max(m.TS, int64(web.GetEphemeralStartTimestamp())) + int64(web.GetEphemeralDuration())
	}
	if kind != "text" {
		m.Media, _ = proto.Marshal(e.Message) // hasil parse, jadi pasti bisa di-marshal lagi
	}
	return m, true
}

func content(m *waE2E.Message) (kind, text string, ctx *waE2E.ContextInfo) {
	if child := m.GetAssociatedChildMessage().GetMessage(); child != nil { // foto di dalam album
		m = child
	}
	switch {
	case m.GetConversation() != "":
		return "text", m.GetConversation(), nil
	case m.GetExtendedTextMessage() != nil:
		return "text", m.GetExtendedTextMessage().GetText(), m.GetExtendedTextMessage().GetContextInfo()
	case m.GetImageMessage() != nil:
		return "image", m.GetImageMessage().GetCaption(), m.GetImageMessage().GetContextInfo()
	case m.GetVideoMessage() != nil:
		return "video", m.GetVideoMessage().GetCaption(), m.GetVideoMessage().GetContextInfo()
	case m.GetPtvMessage() != nil:
		return "video", "", m.GetPtvMessage().GetContextInfo()
	case m.GetAudioMessage() != nil:
		return "audio", "", m.GetAudioMessage().GetContextInfo()
	case m.GetStickerMessage() != nil:
		return "sticker", "", m.GetStickerMessage().GetContextInfo()
	case m.GetDocumentMessage() != nil:
		doc := m.GetDocumentMessage()
		if text = doc.GetCaption(); text == "" {
			text = doc.GetFileName()
		}
		return "doc", text, doc.GetContextInfo()
	}
	if kind, text, ctx = card(m); kind != "" {
		return kind, text, ctx
	}
	// Pesan tombol dari bot dan jenis lain yang jarang.
	r, fields := m.ProtoReflect(), m.ProtoReflect().Descriptor().Fields()
	var parts []string
	for i := range fields.Len() {
		f := fields.Get(i)
		if !r.Has(f) || notChat[f.Name()] || f.Message() == nil {
			continue
		}
		kind = "other"
		sub := r.Get(f).Message()
		parts = collect(sub, parts)
		if cf := sub.Descriptor().Fields().ByName("contextInfo"); cf != nil && sub.Has(cf) {
			ctx, _ = sub.Get(cf).Message().Interface().(*waE2E.ContextInfo)
		}
	}
	return kind, strings.Join(parts, "\n"), ctx
}

// collect mengambil semua teks yang terlihat di layar, urut sesuai proto-nya.
func collect(m protoreflect.Message, out []string) []string {
	fields := m.Descriptor().Fields()
	for i := range fields.Len() {
		f := fields.Get(i)
		if !m.Has(f) || f.IsMap() || f.Name() == "contextInfo" || f.Name() == "nativeFlowMessage" {
			continue
		}
		values := []protoreflect.Value{m.Get(f)}
		if f.IsList() {
			values = values[:0]
			for list, i := m.Get(f).List(), 0; i < list.Len(); i++ {
				values = append(values, list.Get(i))
			}
		}
		for _, v := range values {
			if f.Message() != nil {
				out = collect(v.Message(), out)
			} else if t := v.String(); visible[f.Name()] && t != "" && !slices.Contains(out, t) {
				out = append(out, t)
			}
		}
	}
	return out
}

var visible = map[protoreflect.Name]bool{
	"title": true, "text": true, "description": true, "contentText": true, "footerText": true, "hydratedTitleText": true,
	"hydratedContentText": true, "hydratedFooterText": true, "selectedDisplayText": true, "displayText": true, "displayName": true,
	"name": true, "address": true, "optionName": true, "messageText": true, "caption": true,
}

// retext membaca ulang jenis dan teks pesan `other` yang sudah tersimpan.
func retext(media []byte) (kind, text string) {
	var m waE2E.Message
	if proto.Unmarshal(media, &m) != nil {
		return "", ""
	}
	kind, text, _ = content(&m)
	return kind, text
}

var notChat = map[protoreflect.Name]bool{
	"messageContextInfo": true, "senderKeyDistributionMessage": true, "fastRatchetKeySenderKeyDistributionMessage": true,
	"protocolMessage": true, "reactionMessage": true, "encReactionMessage": true, "pollUpdateMessage": true,
	"keepInChatMessage": true, "pinInChatMessage": true, "encCommentMessage": true, "encEventResponseMessage": true,
	"secretEncryptedMessage": true, "stickerSyncRmrMessage": true, "messageHistoryBundle": true, "messageHistoryNotice": true,
	"placeholderMessage": true, "groupRootKeyShare": true, "rootSecretDistributeMessage": true, "albumMessage": true,
	"groupStatusMentionMessage": true,
}
