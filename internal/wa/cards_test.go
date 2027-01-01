package wa

import (
	"bytes"
	"context"
	"testing"
	"time"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waCommon"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/proto/waHistorySync"
	"go.mau.fi/whatsmeow/proto/waWeb"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"

	"github.com/Yenvys/tianshi/internal/store"
)

func options(names ...string) (out []*waE2E.PollCreationMessage_Option) {
	for _, n := range names {
		out = append(out, &waE2E.PollCreationMessage_Option{OptionName: s(n)})
	}
	return out
}

func TestIsiKartu(t *testing.T) {
	quoted := &waE2E.ContextInfo{StanzaID: s("Q")}
	vcard := s("BEGIN:VCARD\r\nVERSION:3.0\r\nN:;Budi;;;\r\nFN:Budi\r\nitem1.TEL;waid=62811:+62 811\r\nitem1.X-ABLabel:Ponsel\r\nTEL;TYPE=HOME:(021) 555\r\nEND:VCARD")
	poll := &waE2E.PollCreationMessage{Name: s("Makan\napa?"), ContextInfo: quoted, Options: options("Bakso", "Soto")}
	begins := time.Date(2027, 1, 2, 19, 30, 0, 0, time.Local)
	for name, tc := range map[string]struct {
		m          *waE2E.Message
		kind, want string
	}{
		"kontak":        {&waE2E.Message{ContactMessage: &waE2E.ContactMessage{DisplayName: s("Budi"), Vcard: vcard, ContextInfo: quoted}}, "contact", "Budi\n+62811\n(021) 555"},
		"kontak kita":   {&waE2E.Message{ContactMessage: with(contactCard("Ani; Rumah, 2", "62822").ContactMessage, quoted)}, "contact", "Ani; Rumah, 2\n+62822"},
		"banyak kontak": {&waE2E.Message{ContactsArrayMessage: &waE2E.ContactsArrayMessage{ContextInfo: quoted, Contacts: []*waE2E.ContactMessage{{DisplayName: s("Budi"), Vcard: vcard}, {DisplayName: s("Kosong")}}}}, "contact", "Budi\n+62811\n(021) 555\nKosong"},
		"lokasi": {&waE2E.Message{LocationMessage: &waE2E.LocationMessage{DegreesLatitude: proto.Float64(-6.175392), DegreesLongitude: proto.Float64(106.827153),
			Name: s("Monas"), Address: s("Jl. Merdeka"), ContextInfo: quoted}}, "location", "Monas\nJl. Merdeka\nhttps://maps.google.com/?q=-6.175392,106.827153"},
		"lokasi langsung": {&waE2E.Message{LiveLocationMessage: &waE2E.LiveLocationMessage{DegreesLatitude: proto.Float64(-6.1), DegreesLongitude: proto.Float64(106.8),
			Caption: s("otw"), ContextInfo: quoted}}, "location", "Lokasi langsung\notw\nhttps://maps.google.com/?q=-6.100000,106.800000"},
		"polling":            {&waE2E.Message{PollCreationMessageV3: poll}, "poll", "Makan apa?\nBakso\nSoto"},
		"polling terbungkus": {&waE2E.Message{PollCreationMessageV4: &waE2E.FutureProofMessage{Message: &waE2E.Message{PollCreationMessage: poll}}}, "poll", "Makan apa?\nBakso\nSoto"},
		"acara": {&waE2E.Message{EventMessage: &waE2E.EventMessage{Name: s("Bukber"), Description: s("bawa takjil"), StartTime: proto.Int64(begins.Unix()),
			Location: &waE2E.LocationMessage{Name: s("Rumah Ani")}, ContextInfo: quoted}}, "event", "Bukber\n02/01/2027 19:30\nRumah Ani\nbawa takjil"},
		"undangan":     {&waE2E.Message{GroupInviteMessage: &waE2E.GroupInviteMessage{GroupName: s("Futsal"), Caption: s("gabung ya"), ContextInfo: quoted}}, "invite", "Futsal\ngabung ya"},
		"paket stiker": {&waE2E.Message{StickerPackMessage: &waE2E.StickerPackMessage{Name: s("Kucing"), Publisher: s("Ani"), ContextInfo: quoted}}, "pack", "Kucing\nAni"},
	} {
		kind, text, ctx := content(tc.m)
		if kind != tc.kind || text != tc.want || ctx.GetStanzaID() != "Q" {
			t.Errorf("%s: %q %q %v", name, kind, text, ctx)
		}
	}
}

func with(m *waE2E.ContactMessage, info *waE2E.ContextInfo) *waE2E.ContactMessage {
	m.ContextInfo = info
	return m
}

func TestKeteranganFile(t *testing.T) {
	c := client(t)
	for id, m := range map[string]*waE2E.Message{
		"A": {AudioMessage: &waE2E.AudioMessage{PTT: proto.Bool(true), Seconds: proto.Uint32(7), Waveform: []byte{1, 50, 99}}},
		"B": {AudioMessage: &waE2E.AudioMessage{Seconds: proto.Uint32(200)}},
		"C": {PtvMessage: &waE2E.VideoMessage{Seconds: proto.Uint32(9)}},
		"D": {DocumentMessage: &waE2E.DocumentMessage{FileName: s("a.pdf"), PageCount: proto.Uint32(12), Caption: s("baca ya")}},
		"E": {VideoMessage: &waE2E.VideoMessage{}},
		"F": {StickerMessage: &waE2E.StickerMessage{IsAnimated: proto.Bool(true), Audio: &waE2E.StickerMessage_AudioMessage{AudioMessage: &waE2E.AudioMessage{Seconds: proto.Uint32(4)}}}},
		"G": {StickerMessage: &waE2E.StickerMessage{IsAnimated: proto.Bool(true)}},
	} {
		c.handle(live(budi, budi, id, m))
	}
	get := func(id string) store.Media {
		m, err := c.Media(budi.String(), id)
		if err != nil {
			t.Fatal(err)
		}
		return m
	}
	if m := get("A"); !m.Voice || !bytes.Equal(m.Wave, []byte{1, 50, 99}) || m.Secs != 7 {
		t.Errorf("pesan suara %+v", m)
	}
	if m := get("B"); m.Voice || m.Secs != 200 {
		t.Errorf("lagu %+v", m)
	}
	if m := get("C"); !m.Round || get("E").Round {
		t.Errorf("video note %+v", m)
	}
	if m := get("D"); m.Name != "a.pdf" || m.Pages != 12 {
		t.Errorf("dokumen %+v", m)
	}
	if m := get("F"); !m.HasAudio || m.Secs != 4 || get("G").HasAudio {
		t.Errorf("stiker audio %+v / %+v", m, get("G"))
	}
}

func TestSuaraPollingMasuk(t *testing.T) {
	c, ctx := client(t), context.Background()
	secret := bytes.Repeat([]byte{7}, 32)
	poll := c.wm.BuildPollCreation("Makan apa?", []string{"Bakso", "Soto", "Mie"}, 0)
	c.handle(live(grup, me, "P", poll))
	if err := c.wm.Store.MsgSecrets.PutMessageSecret(ctx, grup, me, "P", secret); err != nil {
		t.Fatal(err)
	}
	info := &types.MessageInfo{ID: "P", MessageSource: types.MessageSource{Chat: grup, Sender: me, IsFromMe: true, IsGroup: true}}
	vote := func(id string, names ...string) {
		m, err := c.wm.BuildPollVote(ctx, info, names)
		if err != nil {
			t.Fatal(err)
		}
		c.handle(live(grup, me, id, m))
	}
	vote("V1", "Mie", "Bakso")
	eq(t, "suara", c.rows(t, `SELECT sender_jid||' '||choice FROM votes`), me.String()+" 0 2")
	time.Sleep(2 * time.Millisecond)
	vote("V2")
	eq(t, "dicabut", c.rows(t, `SELECT choice FROM votes`), "")
	eq(t, "suara bukan isi chat", c.rows(t, `SELECT id FROM messages`), "P")

	// Suara di polling yang tidak tersimpan dilewati, bukan membuat pesannya diulang terus oleh server.
	if err := c.DB.Delete(grup.String(), "P"); err != nil {
		t.Fatal(err)
	}
	m, _ := c.wm.BuildPollVote(ctx, info, []string{"Mie"})
	if !c.handle(live(grup, me, "V3", m)) {
		t.Fatal("suara tanpa polling ditolak")
	}
}

func TestPilihanPolling(t *testing.T) {
	for _, tc := range []struct {
		old    string
		option int
		most   uint32
		want   string
	}{
		{"", 1, 1, "1"}, {"0", 1, 1, "1"}, {"1", 1, 1, ""},
		{"0", 2, 0, "0 2"}, {"0 2", 0, 0, "2"}, {"2", 0, 0, "0 2"},
	} {
		if got := toggled(tc.old, tc.option, tc.most); got != tc.want {
			t.Errorf("%q + %d (maks %d) = %q, mau %q", tc.old, tc.option, tc.most, got, tc.want)
		}
	}
}

func TestRiwayatPollingDanSematan(t *testing.T) {
	c := client(t)
	now := uint64(time.Now().Unix())
	key := func(id string) *waCommon.MessageKey {
		return &waCommon.MessageKey{ID: s(id), RemoteJID: s(grup.String()), Participant: s(budi.String()), FromMe: proto.Bool(false)}
	}
	pin := func(id string, typ waE2E.PinInChatMessage_Type) *waE2E.Message {
		return &waE2E.Message{PinInChatMessage: &waE2E.PinInChatMessage{Key: key(id), Type: typ.Enum()}, MessageContextInfo: &waE2E.MessageContextInfo{MessageAddOnDurationInSecs: proto.Uint32(3600)}}
	}
	add := waWeb.MessageAddOn_PIN_IN_CHAT.Enum()
	hs := &waHistorySync.HistorySync{SyncType: waHistorySync.HistorySync_RECENT.Enum(), Conversations: []*waHistorySync.Conversation{{ID: s(grup.String()), Messages: []*waHistorySync.HistorySyncMsg{
		{Message: &waWeb.WebMessageInfo{Key: key("X"), MessageTimestamp: &now, Message: pin("L", waE2E.PinInChatMessage_UNPIN_FOR_ALL)}}, // terbaru di depan
		{Message: &waWeb.WebMessageInfo{Key: key("Y"), MessageTimestamp: proto.Uint64(now - 5), Message: pin("L", waE2E.PinInChatMessage_PIN_FOR_ALL)}},
		{Message: &waWeb.WebMessageInfo{Key: key("Z"), MessageTimestamp: proto.Uint64(now - 6), Message: pin("S", waE2E.PinInChatMessage_PIN_FOR_ALL)}},
		{Message: &waWeb.WebMessageInfo{Key: key("P"), MessageTimestamp: proto.Uint64(now - 100),
			Message: &waE2E.Message{PollCreationMessageV3: &waE2E.PollCreationMessage{Name: s("Makan apa?"), Options: options("Bakso", "Soto")}},
			PollUpdates: []*waWeb.PollUpdate{{PollUpdateMessageKey: &waCommon.MessageKey{Participant: s(budi.String())}, SenderTimestampMS: proto.Int64(4),
				Vote: &waE2E.PollVoteMessage{SelectedOptions: whatsmeow.HashPollOptions([]string{"Soto"})}}},
			MessageAddOns: []*waWeb.MessageAddOn{{MessageAddOnType: add, MessageAddOn: pin("P", waE2E.PinInChatMessage_PIN_FOR_ALL), SenderTimestampMS: proto.Int64(int64(now) * 1000)}}}},
		{Message: &waWeb.WebMessageInfo{Key: key("S"), MessageTimestamp: proto.Uint64(now - 200), Message: &waE2E.Message{Conversation: s("disematkan")}}},
		{Message: &waWeb.WebMessageInfo{Key: key("L"), MessageTimestamp: proto.Uint64(now - 300), Message: &waE2E.Message{Conversation: s("sudah dilepas")}}},
	}}}}
	if err := c.processHistory(context.Background(), bytes.NewReader(pack(t, hs))); err != nil {
		t.Fatal(err)
	}
	eq(t, "suara", c.rows(t, `SELECT msg_id||' '||sender_jid||' '||choice FROM votes`), "P "+budi.String()+" 1")
	pins, err := c.DB.Pins(grup.String())
	if err != nil || len(pins) != 2 || pins[0].ID != "P" || pins[1].ID != "S" {
		t.Fatalf("sematan %+v %v", pins, err)
	}
}

func TestChannelMasuk(t *testing.T) {
	c := client(t)
	news := types.NewJID("120363", types.NewsletterServer)
	c.Incoming = func(store.Message) { t.Error("kiriman channel tidak perlu notifikasi") }
	post := &events.Message{RawMessage: &waE2E.Message{Conversation: s("kabar baru")}, Info: types.MessageInfo{ID: "N", Timestamp: time.Now(), MessageSource: types.MessageSource{Chat: news, Sender: news}}}
	c.handle(post.UnwrapRaw())
	eq(t, "tersimpan", c.rows(t, dump), "120363@newsletter|120363@newsletter|N|text|kabar baru||0")
	if err := c.MarkRead(context.Background(), news.String(), "", true); err != nil { // tanpa koneksi, karena tidak ada yang diberi tahu
		t.Fatal(err)
	}
	eq(t, "dibaca", c.rows(t, `SELECT unread FROM chats`), "0")
	if _, err := c.Send(context.Background(), news.String(), "halo", ""); err == nil {
		t.Fatal("tidak boleh mengirim ke channel")
	}
	if err := c.keepPosts(news.String(), []*types.NewsletterMessage{
		{MessageID: "N", Timestamp: time.Now(), Message: &waE2E.Message{Conversation: s("kabar baru")}},
		{MessageID: "M", Timestamp: time.Now().Add(-time.Hour), Message: &waE2E.Message{ImageMessage: &waE2E.ImageMessage{Caption: s("foto")}}},
		{MessageID: "K", Timestamp: time.Now().Add(-time.Hour)}, // isinya tidak bisa dibaca
	}); err != nil {
		t.Fatal(err)
	}
	eq(t, "kiriman lama", c.rows(t, `SELECT id||' '||kind FROM messages ORDER BY ts`), "M image", "N text")
	eq(t, "yang lama tidak dihitung baru", c.rows(t, `SELECT unread FROM chats`), "0")
}
