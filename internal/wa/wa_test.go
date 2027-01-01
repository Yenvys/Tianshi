package wa

import (
	"bytes"
	"compress/zlib"
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"go.mau.fi/whatsmeow/proto/waAdv"
	"go.mau.fi/whatsmeow/proto/waCommon"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/proto/waHistorySync"
	"go.mau.fi/whatsmeow/proto/waSyncAction"
	"go.mau.fi/whatsmeow/proto/waWeb"
	wmstore "go.mau.fi/whatsmeow/store"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"

	"github.com/Yenvys/tianshi/internal/store"
)

var (
	me      = types.NewJID("62800", types.DefaultUserServer)
	budi    = types.NewJID("62811", types.DefaultUserServer)
	budiLID = types.NewJID("999", types.HiddenUserServer)
	grup    = types.NewJID("1203", types.GroupServer)
	s       = proto.String
)

// client membuat Client dengan sesi palsu, tanpa koneksi.
func client(t *testing.T) *Client {
	t.Helper()
	c, err := Open(context.Background(), t.TempDir(), t.Output(), false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	id := me
	id.Device = 5
	c.wm.Store.ID = &id
	c.wm.Store.LID = types.NewJID("111", types.HiddenUserServer) // diisi server saat pairing
	c.wm.Store.Account = &waAdv.ADVSignedDeviceIdentity{
		Details: []byte{}, AccountSignature: make([]byte, 64), AccountSignatureKey: make([]byte, 32), DeviceSignature: make([]byte, 64)}
	if err := c.wm.Store.Save(context.Background()); err != nil {
		t.Fatal(err)
	}
	return c
}

func (c *Client) rows(t *testing.T, q string) (out []string) {
	t.Helper()
	rows, err := c.DB.Query(q)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			t.Fatal(err)
		}
		out = append(out, v)
	}
	return out
}

func eq(t *testing.T, what string, got []string, want ...string) {
	t.Helper()
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("%s:\n dapat %q\n mau   %q", what, got, want)
	}
}

func live(chat, sender types.JID, id string, m *waE2E.Message) *events.Message {
	e := &events.Message{RawMessage: m, Info: types.MessageInfo{ID: id, Timestamp: time.Now(),
		MessageSource: types.MessageSource{Chat: chat, Sender: sender, IsFromMe: sender.User == me.User, IsGroup: chat.Server == types.GroupServer}}}
	return e.UnwrapRaw()
}

func proto_(typ waE2E.ProtocolMessage_Type, id string, edited *waE2E.Message) *waE2E.Message {
	return &waE2E.Message{ProtocolMessage: &waE2E.ProtocolMessage{Type: typ.Enum(), Key: &waCommon.MessageKey{ID: &id, Participant: s(budi.String())}, EditedMessage: edited}}
}

const dump = `SELECT chat_jid||'|'||sender_jid||'|'||id||'|'||kind||'|'||text||'|'||quoted_id||'|'||revoked FROM messages ORDER BY id`

func TestPesanLangsung(t *testing.T) {
	c := client(t)
	ani := types.NewJID("62822", types.DefaultUserServer)
	send := func(e *events.Message) {
		t.Helper()
		if !c.handle(e) {
			t.Fatal("handler gagal")
		}
	}
	text := func(v string) *waE2E.Message { return &waE2E.Message{Conversation: &v} }

	send(live(budi, budi, "A", text("halo")))
	send(live(budi, budi, "A", text("halo")))
	send(live(budi, me, "B", &waE2E.Message{ExtendedTextMessage: &waE2E.ExtendedTextMessage{Text: s("ya"), ContextInfo: &waE2E.ContextInfo{StanzaID: s("A")}}}))
	send(live(budi, budi, "C", &waE2E.Message{ImageMessage: &waE2E.ImageMessage{Caption: s("foto")}}))
	send(live(budi, budi, "D", &waE2E.Message{ViewOnceMessage: &waE2E.FutureProofMessage{Message: &waE2E.Message{ImageMessage: &waE2E.ImageMessage{Caption: s("rahasia")}}}}))
	send(live(budi, budi, "E", &waE2E.Message{ReactionMessage: &waE2E.ReactionMessage{Text: s("x"), Key: &waCommon.MessageKey{ID: s("A")}}}))
	send(live(budi, budi, "F", &waE2E.Message{LocationMessage: &waE2E.LocationMessage{Name: s("Monas")}}))
	send(live(types.StatusBroadcastJID, budi, "S", text("status")))
	send(live(types.NewJID("1", types.NewsletterServer), budi, "N", text("channel")))
	eq(t, "pesan", c.rows(t, dump),
		"62811@s.whatsapp.net|62811@s.whatsapp.net|A|text|halo||0",
		"62811@s.whatsapp.net|62800@s.whatsapp.net|B|text|ya|A|0",
		"62811@s.whatsapp.net|62811@s.whatsapp.net|C|image|foto||0",
		"62811@s.whatsapp.net|62811@s.whatsapp.net|D|viewonce|||0",
		"62811@s.whatsapp.net|62811@s.whatsapp.net|F|location|Monas\nhttps://maps.google.com/?q=0.000000,0.000000||0",
		"1@newsletter|62811@s.whatsapp.net|N|text|channel||0",
		"status:62811@s.whatsapp.net|62811@s.whatsapp.net|S|text|status||0")
	eq(t, "media", c.rows(t, `SELECT id FROM messages WHERE media IS NOT NULL ORDER BY id`), "C", "F")

	edit := &waE2E.Message{EditedMessage: &waE2E.FutureProofMessage{Message: proto_(waE2E.ProtocolMessage_MESSAGE_EDIT, "A", text("halo juga"))}}
	send(live(budi, budi, "A2", edit))
	send(live(budi, budi, "C2", proto_(waE2E.ProtocolMessage_REVOKE, "C", nil)))
	eq(t, "setelah edit dan tarik", c.rows(t, `SELECT text||revoked FROM messages WHERE id IN ('A','C') ORDER BY id`), "halo juga0", "1")

	// Di grup, cuma pengirim atau admin yang bisa menarik pesan.
	send(live(grup, budi, "G", text("grup")))
	tarik := live(grup, ani, "G2", proto_(waE2E.ProtocolMessage_REVOKE, "G", nil))
	send(tarik)
	eq(t, "ditarik orang lain", c.rows(t, `SELECT text FROM messages WHERE id='G'`), "grup")
	tarik.Info.Edit = types.EditAttributeAdminRevoke
	send(tarik)
	eq(t, "ditarik admin", c.rows(t, `SELECT text FROM messages WHERE id='G'`), "")
}

func TestPesanSementara(t *testing.T) {
	c := client(t)
	m := &waE2E.Message{EphemeralMessage: &waE2E.FutureProofMessage{Message: &waE2E.Message{ExtendedTextMessage: &waE2E.ExtendedTextMessage{
		Text: s("sebentar"), ContextInfo: &waE2E.ContextInfo{Expiration: proto.Uint32(60)}}}}}
	e := live(budi, budi, "A", m)
	c.handle(e)
	eq(t, "sisa waktu", c.rows(t, `SELECT expires_ts - ts FROM messages`), "60")
	e.Info.ID, e.Info.Timestamp = "B", time.Now().Add(-time.Hour)
	c.handle(e)
	c.handle(live(budi, budi, "C", &waE2E.Message{Conversation: s("biasa")}))
	eq(t, "setelah kedaluwarsa", c.rows(t, `SELECT id FROM messages ORDER BY id`), "A", "C")
}

func history(chats, msgs int) *waHistorySync.HistorySync {
	hs := &waHistorySync.HistorySync{
		SyncType:                 waHistorySync.HistorySync_RECENT.Enum(),
		PhoneNumberToLidMappings: []*waHistorySync.PhoneNumberToLIDMapping{{PnJID: s(budi.String()), LidJID: s(budiLID.String())}},
		StatusV3Messages:         []*waWeb.WebMessageInfo{{Key: &waCommon.MessageKey{ID: s("ST"), RemoteJID: s("status@broadcast")}}},
	}
	jids := []string{budiLID.String(), grup.String(), "status@broadcast"}
	for i := len(jids); i < chats; i++ {
		jids = append(jids, fmt.Sprintf("6281%06d@s.whatsapp.net", i))
	}
	for i, jid := range jids {
		conv := &waHistorySync.Conversation{ID: &jid, Name: s("Nama " + jid), UnreadCount: proto.Uint32(uint32(i)), Pinned: proto.Uint32(uint32(i % 2))}
		for j := range msgs {
			id := fmt.Sprintf("%d-%d", i, j)
			conv.Messages = append(conv.Messages, &waHistorySync.HistorySyncMsg{Message: &waWeb.WebMessageInfo{
				Key:              &waCommon.MessageKey{RemoteJID: &jid, FromMe: proto.Bool(j%3 == 0), ID: &id, Participant: s(budiLID.String())},
				MessageTimestamp: proto.Uint64(uint64(1700000000 + j)),
				MessageSecret:    bytes.Repeat([]byte{byte(j)}, 32),
				Message:          &waE2E.Message{Conversation: s("isi pesan nomor " + id)},
			}})
		}
		hs.Conversations = append(hs.Conversations, conv)
	}
	return hs
}

func pack(t *testing.T, hs *waHistorySync.HistorySync) []byte {
	t.Helper()
	raw, err := proto.Marshal(hs)
	if err != nil {
		t.Fatal(err)
	}
	var z bytes.Buffer
	w := zlib.NewWriter(&z)
	w.Write(raw)
	w.Close()
	return z.Bytes()
}

// Hasil streaming harus sama dengan parse utuh bawaan whatsmeow.
func TestHistoryStreaming(t *testing.T) {
	hs := history(60, 100) // lebih dari satu batch
	c := client(t)
	if !c.handle(live(me, me, "H1", &waE2E.Message{ProtocolMessage: &waE2E.ProtocolMessage{
		HistorySyncNotification: &waE2E.HistorySyncNotification{InitialHistBootstrapInlinePayload: pack(t, hs)}}})) {
		t.Fatal("notifikasi tidak tersimpan")
	}
	eq(t, "antrean", c.rows(t, `SELECT id FROM pending_history`), "H1")
	if err := c.drainHistory(context.Background()); err != nil {
		t.Fatal(err)
	}
	eq(t, "antrean habis", c.rows(t, `SELECT id FROM pending_history`))

	var want []string
	for _, conv := range hs.Conversations {
		jid, _ := types.ParseJID(conv.GetID())
		if jid == types.StatusBroadcastJID {
			continue
		}
		for _, hm := range conv.Messages {
			k, chat, sender := hm.GetMessage().GetKey(), jid.String(), jid.String()
			if jid == budiLID { // mapping-nya ada di belakang chat, tapi harus tetap terpakai
				chat, sender = budi.String(), budi.String()
			} else if jid == grup {
				sender = budi.String()
			}
			if k.GetFromMe() {
				sender = me.String()
			}
			want = append(want, chat+"|"+sender+"|"+k.GetID()+"|text|"+hm.GetMessage().GetMessage().GetConversation()+"||0")
		}
	}
	got := map[string]bool{}
	for _, r := range c.rows(t, dump) {
		got[r] = true
	}
	if len(got) != len(want) {
		t.Fatalf("pesan = %d, mau %d", len(got), len(want))
	}
	for _, w := range want {
		if !got[w] {
			t.Fatalf("hilang: %s", w)
		}
	}
	eq(t, "nama grup", c.rows(t, `SELECT name FROM chats WHERE name != ''`), "Nama "+grup.String())

	// Data internal whatsmeow ikut tersimpan.
	ctx := context.Background()
	names := &waHistorySync.HistorySync{SyncType: waHistorySync.HistorySync_PUSH_NAME.Enum(),
		Pushnames: []*waHistorySync.Pushname{{ID: s(budi.String()), Pushname: s("Budi")}}}
	if err := c.processHistory(ctx, bytes.NewReader(pack(t, names))); err != nil {
		t.Fatal(err)
	}
	if ct, err := c.wm.Store.Contacts.GetContact(ctx, budi); err != nil || ct.PushName != "Budi" {
		t.Fatalf("push name = %q %v", ct.PushName, err)
	}
	if sec, _, err := c.wm.Store.MsgSecrets.GetMessageSecret(ctx, budiLID, budiLID, "0-1"); err != nil || len(sec) != 32 {
		t.Fatalf("message secret = %d byte, %v", len(sec), err)
	}
}

func TestHistoryRusak(t *testing.T) {
	c := client(t)
	good := pack(t, history(3, 2))
	for name, blob := range map[string][]byte{"bukan zlib": []byte("xxxx"), "terpotong": good[:len(good)/2]} {
		if err := c.processHistory(context.Background(), bytes.NewReader(blob)); !errors.Is(err, errBlob) {
			t.Fatalf("%s: %v, mau errBlob", name, err)
		}
	}
	// Blob rusak tidak boleh menahan antrean di belakangnya.
	c.queueHistory("X", &waE2E.HistorySyncNotification{InitialHistBootstrapInlinePayload: []byte("xxxx")})
	c.queueHistory("Y", &waE2E.HistorySyncNotification{InitialHistBootstrapInlinePayload: good})
	if err := c.drainHistory(context.Background()); err != nil {
		t.Fatal(err)
	}
	eq(t, "chat dari blob Y", c.rows(t, `SELECT count(*) FROM chats`), "2")
}

// Pesan yang masuk sebelum nomornya diketahui harus menyatu, bukan jadi chat kedua.
func TestLIDBelakangan(t *testing.T) {
	c := client(t)
	c.handle(live(budiLID, budiLID, "A", &waE2E.Message{Conversation: s("halo")}))
	eq(t, "sebelum", c.rows(t, `SELECT jid FROM chats`), budiLID.String())
	if err := c.wm.Store.LIDs.PutLIDMapping(context.Background(), budiLID, budi); err != nil {
		t.Fatal(err)
	}
	c.handle(live(budi, budi, "A", &waE2E.Message{Conversation: s("halo")}))
	if err := c.mergeLIDs(); err != nil {
		t.Fatal(err)
	}
	eq(t, "sesudah", c.rows(t, dump), "62811@s.whatsapp.net|62811@s.whatsapp.net|A|text|halo||0")
}

// Arsip dan sematan yang diubah di HP harus ikut berubah di sini.
func TestArsipDanSematan(t *testing.T) {
	c := client(t)
	c.wm.Store.LIDs.PutLIDMapping(context.Background(), budiLID, budi)
	c.handle(live(budi, budi, "A", &waE2E.Message{Conversation: s("halo")}))
	set := func(on bool) {
		c.handle(&events.Archive{JID: budiLID, Action: &waSyncAction.ArchiveChatAction{Archived: &on}})
		c.handle(&events.Pin{JID: budi, Action: &waSyncAction.PinAction{Pinned: &on}})
	}
	set(true)
	eq(t, "dinyalakan", c.rows(t, `SELECT archived||pinned FROM chats`), "11")
	set(false)
	eq(t, "dimatikan", c.rows(t, `SELECT archived||pinned FROM chats`), "00")
}

func TestGagalSimpanTidakDiAck(t *testing.T) {
	c := client(t)
	c.DB.Close()
	if c.handle(live(budi, budi, "A", &waE2E.Message{Conversation: s("halo")})) {
		t.Fatal("handler bilang sukses padahal pesan tidak tersimpan")
	}
}

func TestBelumLogin(t *testing.T) {
	c, err := Open(context.Background(), t.TempDir(), t.Output(), false)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if err := c.Sync(context.Background(), false, 0); !errors.Is(err, ErrNotLoggedIn) {
		t.Fatalf("Sync = %v", err)
	}
}

func TestTeksPesanInteraktif(t *testing.T) {
	quoted := &waE2E.ContextInfo{StanzaID: s("Q"), Expiration: proto.Uint32(60), QuotedMessage: &waE2E.Message{Conversation: s("JANGAN IKUT")}}
	for name, tc := range map[string]struct {
		m    *waE2E.Message
		want string
	}{
		"interaktif": {&waE2E.Message{InteractiveMessage: &waE2E.InteractiveMessage{
			Header: &waE2E.InteractiveMessage_Header{Title: s("Menu")}, Body: &waE2E.InteractiveMessage_Body{Text: s("Pilih satu")}, ContextInfo: quoted,
			InteractiveMessage: &waE2E.InteractiveMessage_NativeFlowMessage_{NativeFlowMessage: &waE2E.InteractiveMessage_NativeFlowMessage{
				Buttons: []*waE2E.InteractiveMessage_NativeFlowMessage_NativeFlowButton{{Name: s("quick_reply")}}}}}}, "Menu\nPilih satu"},
		"balasan tombol": {&waE2E.Message{TemplateButtonReplyMessage: &waE2E.TemplateButtonReplyMessage{
			SelectedID: s("id-1"), SelectedDisplayText: s("Cek saldo"), ContextInfo: quoted}}, "Cek saldo"},
	} {
		kind, text, ctx := content(tc.m)
		if kind != "other" || text != tc.want || ctx.GetStanzaID() != "Q" || ctx.GetExpiration() != 60 {
			t.Errorf("%s: %q %q %v", name, kind, text, ctx)
		}
	}
}

func TestNames(t *testing.T) {
	c, ctx := client(t), context.Background()
	st := c.wm.Store
	st.LIDs.PutLIDMapping(ctx, budiLID, budi)
	st.Contacts.PutPushName(ctx, budiLID, "budi_gaming")
	st.Contacts.PutContactName(ctx, budi, "Budi", "Budi Santoso")
	ani := types.NewJID("62822", types.DefaultUserServer)
	st.Contacts.PutPushName(ctx, ani, "Ani")
	names, err := c.Names(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if names[budi.String()] != "Budi Santoso" || names[ani.String()] != "~Ani" || names[me.String()] != "Anda" || len(names) != 3 {
		t.Fatalf("%q", names)
	}
}

func TestTandaTerimaMasuk(t *testing.T) {
	c := client(t)
	c.wm.Store.LIDs.PutLIDMapping(context.Background(), budiLID, budi)
	changed := 0
	c.Changed = func() { changed++ }
	c.handle(live(budi, me, "A", &waE2E.Message{Conversation: s("halo")}))
	c.handle(live(grup, me, "G", &waE2E.Message{Conversation: s("halo grup")}))
	receipt := func(chat types.JID, id string, typ types.ReceiptType) {
		c.handle(&events.Receipt{MessageSource: types.MessageSource{Chat: chat, Sender: budiLID}, MessageIDs: []string{id}, Type: typ})
	}
	receipt(budiLID, "A", types.ReceiptTypeRead)
	receipt(grup, "G", types.ReceiptTypeRead) // satu anggota membaca bukan berarti semua sudah
	eq(t, "status", c.rows(t, `SELECT id||status FROM messages ORDER BY id`), "A4", "G0")
	if changed != 4 {
		t.Fatalf("Changed dipanggil %d kali, mau 4", changed)
	}
}

// Tanda terima dan reply harus memakai alamat asli pesannya, bukan nomor hasil penyamaan.
func TestAlamatAsli(t *testing.T) {
	c := client(t)
	c.wm.Store.LIDs.PutLIDMapping(context.Background(), budiLID, budi)
	c.handle(live(grup, budiLID, "G", &waE2E.Message{Conversation: s("dari LID")}))
	c.handle(live(budi, budi, "A", &waE2E.Message{Conversation: s("dari nomor")}))
	g, _, _ := c.DB.Get(grup.String(), "G")
	a, _, _ := c.DB.Get(budi.String(), "A")
	for _, tc := range []struct {
		m            store.Message
		chat, sender types.JID
	}{{g, grup, budiLID}, {a, budi, budi}} {
		if chat, sender := origin(tc.m); chat != tc.chat || sender != tc.sender {
			t.Errorf("origin(%s) = %s %s, mau %s %s", tc.m.ID, chat, sender, tc.chat, tc.sender)
		}
	}
	ctx := quote(g)
	if ctx.GetStanzaID() != "G" || ctx.GetParticipant() != budiLID.String() || ctx.GetQuotedMessage().GetConversation() != "dari LID" {
		t.Fatalf("quote = %v", ctx)
	}
}

func TestReaksiBintangSematMasuk(t *testing.T) {
	c := client(t)
	c.handle(live(grup, budi, "G", &waE2E.Message{Conversation: s("halo")}))
	key := &waCommon.MessageKey{ID: s("G")}
	c.handle(live(grup, me, "R", &waE2E.Message{ReactionMessage: &waE2E.ReactionMessage{Key: key, Text: s("👍"), SenderTimestampMS: proto.Int64(5)}}))
	pin := func(typ waE2E.PinInChatMessage_Type) {
		c.handle(live(grup, budi, "P", &waE2E.Message{
			PinInChatMessage:   &waE2E.PinInChatMessage{Key: key, Type: typ.Enum()},
			MessageContextInfo: &waE2E.MessageContextInfo{MessageAddOnDurationInSecs: proto.Uint32(3600)}}))
	}
	pin(waE2E.PinInChatMessage_PIN_FOR_ALL)
	c.handle(&events.Star{ChatJID: grup, SenderJID: budi, MessageID: "G", Action: &waSyncAction.StarAction{Starred: proto.Bool(true)}})
	m, _, _ := c.DB.Get(grup.String(), "G")
	if m.Reactions != "👍" || !m.Starred || m.PinnedUntil-m.TS < 3599 || m.PinnedUntil-m.TS > 3601 {
		t.Fatalf("%+v", m)
	}
	pin(waE2E.PinInChatMessage_UNPIN_FOR_ALL)
	if m, _, _ = c.DB.Get(grup.String(), "G"); m.PinnedUntil != 0 {
		t.Fatal("sematannya tidak lepas")
	}
	eq(t, "jumlah pesan dan unread", c.rows(t, `SELECT (SELECT count(*) FROM messages)||'-'||unread FROM chats`), "1-1")
	c.handle(&events.DeleteForMe{ChatJID: grup, SenderJID: budi, MessageID: "G"})
	eq(t, "dihapus dari HP", c.rows(t, `SELECT id FROM messages`))
}

func TestIsiTerusan(t *testing.T) {
	media, _ := proto.Marshal(&waE2E.Message{
		MessageContextInfo: &waE2E.MessageContextInfo{MessageSecret: []byte("rahasia")},
		ImageMessage:       &waE2E.ImageMessage{Caption: s("foto"), ContextInfo: &waE2E.ContextInfo{StanzaID: s("lama"), ForwardingScore: proto.Uint32(2)}}})
	contact, _ := proto.Marshal(contactCard("Budi", "62811"))
	for _, tc := range []struct {
		m     store.Message
		score uint32
	}{
		{store.Message{Kind: "text", Text: "halo"}, 1},
		{store.Message{Kind: "text", Text: "punya gw", FromMe: true}, 0},
		{store.Message{Kind: "image", Text: "foto", Media: media}, 3},
		{store.Message{Kind: "contact", Text: "Budi\n+62811", Media: contact}, 1},
	} {
		msg, err := forwarded(tc.m, 60)
		if err != nil {
			t.Fatal(err)
		}
		kind, text, ctx := content(msg)
		if kind != tc.m.Kind || text != tc.m.Text || ctx.GetForwardingScore() != tc.score || ctx.GetIsForwarded() != (tc.score > 0) ||
			ctx.GetExpiration() != 60 || ctx.GetStanzaID() != "" || msg.MessageContextInfo != nil {
			t.Errorf("%s: %v", tc.m.Kind, msg)
		}
	}
	for _, kind := range []string{"viewonce", "other"} {
		if _, err := forwarded(store.Message{Kind: kind}, 0); err == nil {
			t.Errorf("%s seharusnya ditolak", kind)
		}
	}
}

// Letak pengirim di index app state harus sama dengan yang dipakai HP, kalau tidak HP mengabaikannya.
func TestAlamatDiAppState(t *testing.T) {
	for _, tc := range []struct {
		m    store.Message
		want string
	}{
		{store.Message{Chat: budi.String(), Sender: budi.String(), ID: "A"}, "[deleteMessageForMe 62811@s.whatsapp.net A 0 0]"},
		{store.Message{Chat: budi.String(), Sender: me.String(), ID: "A", FromMe: true}, "[deleteMessageForMe 62811@s.whatsapp.net A 1 0]"},
		{store.Message{Chat: grup.String(), Sender: budi.String(), ID: "A", Addr: grup.String() + " " + budiLID.String()}, "[deleteMessageForMe 1203@g.us A 0 999@lid]"},
		{store.Message{Chat: grup.String(), Sender: me.String(), ID: "A", FromMe: true}, "[deleteMessageForMe 1203@g.us A 1 0]"},
	} {
		if got := fmt.Sprint(deletePatch(tc.m).Mutations[0].Index); got != tc.want {
			t.Errorf("dapat %s, mau %s", got, tc.want)
		}
	}
}

func TestRiwayatReaksiDanBintang(t *testing.T) {
	c := client(t)
	key := &waCommon.MessageKey{ID: s("G"), RemoteJID: s(grup.String()), Participant: s(budi.String()), FromMe: proto.Bool(false)}
	hs := &waHistorySync.HistorySync{SyncType: waHistorySync.HistorySync_RECENT.Enum(), Conversations: []*waHistorySync.Conversation{{
		ID: s(grup.String()), Messages: []*waHistorySync.HistorySyncMsg{{Message: &waWeb.WebMessageInfo{
			Key: key, Message: &waE2E.Message{Conversation: s("halo")}, MessageTimestamp: proto.Uint64(100), Starred: proto.Bool(true),
			Reactions: []*waWeb.Reaction{
				{Key: &waCommon.MessageKey{FromMe: proto.Bool(true)}, Text: s("👍"), SenderTimestampMS: proto.Int64(1)},
				{Key: &waCommon.MessageKey{Participant: s(budi.String())}, Text: s("😂"), SenderTimestampMS: proto.Int64(2)},
			}}}}}}}
	if err := c.processHistory(context.Background(), bytes.NewReader(pack(t, hs))); err != nil {
		t.Fatal(err)
	}
	m, _, _ := c.DB.Get(grup.String(), "G")
	if !m.Starred || m.Reactions != "👍 😂" {
		t.Fatalf("%+v", m)
	}
	eq(t, "siapa", c.rows(t, `SELECT sender_jid FROM reactions ORDER BY ts`), me.String(), budi.String())
}

func TestFileDiPesan(t *testing.T) {
	c := client(t)
	key := []byte("kunci")
	for id, m := range map[string]*waE2E.Message{
		"A": {ImageMessage: &waE2E.ImageMessage{Mimetype: s("image/jpeg"), MediaKey: key}},
		"B": {AudioMessage: &waE2E.AudioMessage{Mimetype: s("audio/ogg; codecs=opus"), MediaKey: key}},
		"C": {DocumentMessage: &waE2E.DocumentMessage{FileName: s("a.pdf"), MediaKey: key}},
		"D": {AssociatedChildMessage: &waE2E.FutureProofMessage{Message: &waE2E.Message{VideoMessage: &waE2E.VideoMessage{Mimetype: s("video/mp4"), MediaKey: key}}}},
		"E": {Conversation: s("teks")},
	} {
		c.handle(live(budi, budi, id, m))
		got, _, err := c.DB.Get(budi.String(), id)
		if err != nil {
			t.Fatal(err)
		}
		file := attachment(got)
		if id == "E" {
			if file != nil {
				t.Fatal("teks tidak punya file")
			}
			continue
		}
		want := map[string]string{"A": ".jpg", "B": ".ogg", "C": "a.pdf", "D": ".mp4"}[id]
		if file == nil || !bytes.Equal(file.GetMediaKey(), key) || !strings.HasSuffix(fileName(got, file), want) {
			t.Fatalf("%s: %v", id, file)
		}
	}
	if _, _, err := c.Download(context.Background(), budi.String(), "A", false); err == nil || !strings.Contains(err.Error(), "tidak tersambung") {
		t.Fatalf("tanpa koneksi = %v", err)
	}
}

func TestPesanYangDiberitahukan(t *testing.T) {
	c := client(t)
	var got []string
	c.Incoming = func(m store.Message) { got = append(got, m.ID) }
	text := func(chat, sender types.JID, id string, age time.Duration) {
		e := live(chat, sender, id, &waE2E.Message{Conversation: s("x")})
		e.Info.Timestamp = time.Now().Add(-age)
		c.handle(e)
	}
	text(budi, budi, "baru", 0)
	text(budi, budi, "lama", time.Hour)
	text(budi, me, "sendiri", 0)
	text(grup, budi, "grup", 0)
	c.wm.Store.ChatSettings.PutMutedUntil(context.Background(), grup, wmstore.MutedForever)
	text(grup, budi, "bisu", 0)
	// Setelan bisunya tercatat sebagai LID, pesannya datang dari nomor.
	c.wm.Store.LIDs.PutLIDMapping(context.Background(), budiLID, budi)
	c.wm.Store.ChatSettings.PutMutedUntil(context.Background(), budiLID, time.Now().Add(time.Hour))
	text(budi, budi, "bisu2", 0)
	c.wm.Store.ChatSettings.PutMutedUntil(context.Background(), budiLID, time.Now().Add(-time.Hour))
	text(budi, budi, "bisunya habis", 0)
	eq(t, "yang diberitahukan", got, "baru", "grup", "bisunya habis")
}

func TestStatusMasuk(t *testing.T) {
	c := client(t)
	c.wm.Store.LIDs.PutLIDMapping(context.Background(), budiLID, budi)
	c.Incoming = func(m store.Message) { t.Errorf("status %s diberitahukan", m.ID) }
	all := types.StatusBroadcastJID
	text := func(v string) *waE2E.Message { return &waE2E.Message{Conversation: &v} }
	c.handle(live(all, budiLID, "A", text("liburan")))
	c.handle(live(all, budiLID, "B", &waE2E.Message{ImageMessage: &waE2E.ImageMessage{Caption: s("pantai"), ContextInfo: &waE2E.ContextInfo{Expiration: proto.Uint32(7776000)}}}))
	c.handle(live(all, me, "C", text("dari HP gw")))
	c.handle(live(all, me, "D", &waE2E.Message{ReactionMessage: &waE2E.ReactionMessage{Text: s("x"), Key: &waCommon.MessageKey{ID: s("A")}}}))
	const q = `SELECT chat_jid||'|'||id||'|'||(expires_ts - ts) FROM messages ORDER BY id`
	eq(t, "tersimpan", c.rows(t, q), "status:62811@s.whatsapp.net|A|86400", "status:62811@s.whatsapp.net|B|86400", "status:62800@s.whatsapp.net|C|86400")
	eq(t, "reaksi", c.rows(t, `SELECT msg_id FROM reactions`))

	// Tanda "sudah dilihat" harus dikirim ke alamat aslinya.
	a, _, _ := c.DB.Get(store.Story+budi.String(), "A")
	if chat, sender := origin(a); chat != all || sender != budiLID {
		t.Fatalf("origin = %s %s", chat, sender)
	}

	seen := func(who types.JID) {
		c.handle(&events.Receipt{MessageSource: types.MessageSource{Chat: all, Sender: me, IsFromMe: true, IsGroup: true}, MessageSender: who, MessageIDs: []string{"B"}, Type: types.ReceiptTypeReadSelf})
	}
	const unread = `SELECT unread FROM chats WHERE jid LIKE 'status:62811%'`
	seen(grup)
	eq(t, "orang lain yang dilihat", c.rows(t, unread), "2")
	seen(budiLID)
	eq(t, "dilihat di HP", c.rows(t, unread), "0")

	// Status yang dihapus hilang, tapi cuma pemiliknya yang bisa menghapus.
	c.handle(live(all, me, "X", proto_(waE2E.ProtocolMessage_REVOKE, "A", nil)))
	c.handle(live(all, budiLID, "Y", proto_(waE2E.ProtocolMessage_REVOKE, "B", nil)))
	eq(t, "setelah dihapus", c.rows(t, `SELECT id FROM messages ORDER BY id`), "A", "C")
}

func TestStatusDariLID(t *testing.T) {
	c := client(t)
	c.handle(live(types.StatusBroadcastJID, budiLID, "A", &waE2E.Message{Conversation: s("x")}))
	c.wm.Store.LIDs.PutLIDMapping(context.Background(), budiLID, budi)
	if err := c.mergeLIDs(); err != nil {
		t.Fatal(err)
	}
	eq(t, "setelah nomornya diketahui", c.rows(t, `SELECT chat_jid||' '||sender_jid FROM messages`), "status:62811@s.whatsapp.net 62811@s.whatsapp.net")
}

func TestPasangStatus(t *testing.T) {
	c := client(t)
	ctx, mine := context.Background(), store.Story+me.String()
	// "status:62811@s.whatsapp.net" terbaca whatsmeow sebagai nomor biasa, jadi harus ditolak sebelum dikirim.
	if _, err := c.Send(ctx, store.Story+budi.String(), "halo", ""); err == nil || !strings.Contains(err.Error(), "tujuan tidak valid") {
		t.Fatalf("mengirim ke status orang lain: %v", err)
	}
	if _, _, err := c.DB.Get(mine, "x"); err != nil {
		t.Fatal(err)
	}
	if _, err := c.post(ctx, types.StatusBroadcastJID, mine, storyText("halo semua")); err == nil {
		t.Fatal("tidak ada koneksi, tapi dianggap terkirim")
	}
	eq(t, "yang tersimpan", c.rows(t, `SELECT chat_jid||'|'||text||'|'||status||'|'||(expires_ts - ts)||'|'||addr FROM messages`),
		mine+"|halo semua|-1|86400|status@broadcast "+me.String())
	if to, err := address(mine); to != types.StatusBroadcastJID || err != nil {
		t.Fatalf("address = %s %v", to, err)
	}
}
