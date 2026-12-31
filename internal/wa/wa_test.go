package wa

import (
	"bytes"
	"compress/zlib"
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"go.mau.fi/whatsmeow/proto/waAdv"
	"go.mau.fi/whatsmeow/proto/waCommon"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/proto/waHistorySync"
	"go.mau.fi/whatsmeow/proto/waSyncAction"
	"go.mau.fi/whatsmeow/proto/waWeb"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"

	"whatsli/internal/store"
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
	send(live(budi, budi, "E", &waE2E.Message{ReactionMessage: &waE2E.ReactionMessage{Text: s("x")}}))
	send(live(budi, budi, "F", &waE2E.Message{LocationMessage: &waE2E.LocationMessage{}}))
	send(live(types.StatusBroadcastJID, budi, "S", text("status")))
	send(live(types.NewJID("1", types.NewsletterServer), budi, "N", text("channel")))
	eq(t, "pesan", c.rows(t, dump),
		"62811@s.whatsapp.net|62811@s.whatsapp.net|A|text|halo||0",
		"62811@s.whatsapp.net|62800@s.whatsapp.net|B|text|ya|A|0",
		"62811@s.whatsapp.net|62811@s.whatsapp.net|C|image|foto||0",
		"62811@s.whatsapp.net|62811@s.whatsapp.net|D|viewonce|||0",
		"62811@s.whatsapp.net|62811@s.whatsapp.net|F|other|||0")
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
		"polling": {&waE2E.Message{PollCreationMessageV3: &waE2E.PollCreationMessage{Name: s("Makan apa?"), ContextInfo: quoted,
			Options: []*waE2E.PollCreationMessage_Option{{OptionName: s("Bakso")}, {OptionName: s("Soto")}}}}, "Makan apa?\nBakso\nSoto"},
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
	if names[budi.String()] != "Budi Santoso" || names[ani.String()] != "~Ani" || names[me.String()] != "Gw" || len(names) != 3 {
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
