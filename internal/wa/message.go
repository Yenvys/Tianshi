package wa

import (
	"context"

	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"

	"whatsli/internal/store"
)

// wanted: hanya chat pribadi dan grup. Status (M5) dan channel dilewati.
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
	return store.Message{
		Chat: c.canon(info.Chat), Sender: c.canon(sender), ID: info.ID,
		FromMe: info.IsFromMe, TS: info.Timestamp.Unix(), Kind: kind,
	}
}

func (c *Client) ingest(e *events.Message) error {
	if !wanted(e.Info.Chat) {
		return nil
	}
	if err := c.DB.PurgeExpired(); err != nil {
		return err
	}
	pm := e.Message.GetProtocolMessage()
	if pm == nil {
		m, ok := c.convert(e)
		if !ok {
			return nil
		}
		return c.DB.Save(m)
	}
	who, id := c.base(e.Info, ""), pm.GetKey().GetID()
	switch pm.GetType() {
	case waE2E.ProtocolMessage_REVOKE:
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
	if secs := ctx.GetExpiration(); secs > 0 {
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
	m.ProtoReflect().Range(func(f protoreflect.FieldDescriptor, _ protoreflect.Value) bool {
		if !notChat[f.Name()] {
			kind = "other" // polling, lokasi, kontak, dll.: isinya tetap ada di kolom media
		}
		return kind == ""
	})
	return kind, "", nil
}

var notChat = map[protoreflect.Name]bool{
	"messageContextInfo": true, "senderKeyDistributionMessage": true, "fastRatchetKeySenderKeyDistributionMessage": true,
	"protocolMessage": true, "reactionMessage": true, "encReactionMessage": true, "pollUpdateMessage": true,
	"keepInChatMessage": true, "pinInChatMessage": true, "encCommentMessage": true, "encEventResponseMessage": true,
	"secretEncryptedMessage": true, "stickerSyncRmrMessage": true, "messageHistoryBundle": true, "messageHistoryNotice": true,
	"placeholderMessage": true, "groupRootKeyShare": true, "rootSecretDistributeMessage": true, "albumMessage": true,
}
