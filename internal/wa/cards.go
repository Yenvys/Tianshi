package wa

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"

	"github.com/Yenvys/Tianshi/internal/store"
)

// card membaca pesan yang isinya bukan teks atau file. Baris pertama teksnya adalah judul, dan tiap keterangan
// satu baris, supaya tetap terbaca di CLI dan bisa dicari. kind kosong berarti bukan salah satunya.
func card(m *waE2E.Message) (kind, text string, ctx *waE2E.ContextInfo) {
	var rows []string
	add := func(texts ...string) {
		for _, s := range texts {
			if s = flat(s); s != "" {
				rows = append(rows, s)
			}
		}
	}
	switch poll := pollOf(m); {
	case poll != nil:
		kind, ctx = "poll", poll.GetContextInfo()
		add(cmp.Or(flat(poll.GetName()), "Polling"))
		for _, o := range poll.GetOptions() {
			rows = append(rows, flat(o.GetOptionName())) // yang kosong tetap ikut, karena suaranya memakai nomor urut
		}
	case m.GetContactMessage() != nil:
		kind, ctx = "contact", m.GetContactMessage().GetContextInfo()
		add(person(m.GetContactMessage())...)
	case m.GetContactsArrayMessage() != nil:
		kind, ctx = "contact", m.GetContactsArrayMessage().GetContextInfo()
		for _, p := range m.GetContactsArrayMessage().GetContacts() {
			add(person(p)...)
		}
	case m.GetLocationMessage() != nil:
		p := m.GetLocationMessage()
		kind, ctx = "location", p.GetContextInfo()
		add(cmp.Or(flat(p.GetName()), "Lokasi"), p.GetAddress(), p.GetComment(), mapLink(p.GetDegreesLatitude(), p.GetDegreesLongitude()))
	case m.GetLiveLocationMessage() != nil:
		p := m.GetLiveLocationMessage()
		kind, ctx = "location", p.GetContextInfo()
		add("Lokasi langsung", p.GetCaption(), mapLink(p.GetDegreesLatitude(), p.GetDegreesLongitude()))
	case m.GetEventMessage() != nil:
		p := m.GetEventMessage()
		kind, ctx = "event", p.GetContextInfo()
		add(cmp.Or(flat(p.GetName()), "Acara"))
		if p.GetStartTime() > 0 {
			add(time.Unix(p.GetStartTime(), 0).Format("02/01/2006 15:04"))
		}
		add(p.GetLocation().GetName(), p.GetDescription(), p.GetJoinLink())
	case m.GetGroupInviteMessage() != nil:
		p := m.GetGroupInviteMessage()
		kind, ctx = "invite", p.GetContextInfo()
		add(p.GetGroupName(), p.GetCaption())
	case m.GetStickerPackMessage() != nil:
		p := m.GetStickerPackMessage()
		kind, ctx = "pack", p.GetContextInfo()
		add(p.GetName(), p.GetPublisher())
	}
	return kind, strings.Join(rows, "\n"), ctx
}

func flat(s string) string { return strings.Join(strings.Fields(s), " ") }

func mapLink(lat, lng float64) string {
	return fmt.Sprintf("https://maps.google.com/?q=%.6f,%.6f", lat, lng)
}

// pollOf mengembalikan isi polling, yang alamatnya di protobuf beda-beda menurut versi WhatsApp pembuatnya.
func pollOf(m *waE2E.Message) *waE2E.PollCreationMessage {
	if inner := m.GetPollCreationMessageV4().GetMessage(); inner != nil {
		m = inner
	}
	return cmp.Or(m.GetPollCreationMessage(), m.GetPollCreationMessageV2(), m.GetPollCreationMessageV3(), m.GetPollCreationMessageV5(), m.GetPollCreationMessageV6())
}

var (
	phoneRow = regexp.MustCompile(`(?im)^(?:item\d+\.)?TEL([^:\r\n]*):([^\r\n]*)`)
	phoneID  = regexp.MustCompile(`waid=(\d+)`)
)

// person mengembalikan nama lalu semua nomor di satu kartu kontak. Nomor yang ada di WhatsApp ditulis lengkap dengan +.
func person(p *waE2E.ContactMessage) []string {
	out := []string{cmp.Or(flat(p.GetDisplayName()), "Kontak")}
	for _, f := range phoneRow.FindAllStringSubmatch(p.GetVcard(), -1) {
		number := f[2]
		if id := phoneID.FindStringSubmatch(f[1]); id != nil {
			number = "+" + id[1]
		}
		if !slices.Contains(out, number) {
			out = append(out, number)
		}
	}
	return out
}

func contactCard(name, number string) *waE2E.Message {
	safe := strings.NewReplacer(`\`, `\\`, ";", `\;`, ",", `\,`).Replace(flat(name))
	return &waE2E.Message{ContactMessage: &waE2E.ContactMessage{DisplayName: &name, Vcard: proto.String(fmt.Sprintf(
		"BEGIN:VCARD\nVERSION:3.0\nN:;%s;;;\nFN:%s\nTEL;type=CELL;waid=%s:+%s\nEND:VCARD", safe, safe, number, number))}}
}

// SendContact mengirim kartu kontak. number cuma angka, dengan kode negaranya.
func (c *Client) SendContact(ctx context.Context, chat, replyTo, name, number string) error {
	msg := contactCard(name, number)
	return c.sendCard(ctx, chat, replyTo, msg, func(info *waE2E.ContextInfo) { msg.ContactMessage.ContextInfo = info })
}

// SendPlace mengirim satu titik di peta.
func (c *Client) SendPlace(ctx context.Context, chat, replyTo string, lat, lng float64) error {
	if lat < -90 || lat > 90 || lng < -180 || lng > 180 {
		return errors.New("koordinatnya di luar peta")
	}
	msg := &waE2E.Message{LocationMessage: &waE2E.LocationMessage{DegreesLatitude: &lat, DegreesLongitude: &lng}}
	return c.sendCard(ctx, chat, replyTo, msg, func(info *waE2E.ContextInfo) { msg.LocationMessage.ContextInfo = info })
}

// SendPoll mengirim polling. many berarti boleh memilih lebih dari satu.
func (c *Client) SendPoll(ctx context.Context, chat, replyTo, question string, options []string, many bool) error {
	if n := len(options); question == "" || n < 2 || n > 12 {
		return errors.New("polling butuh pertanyaan dan 2 sampai 12 pilihan")
	}
	for i, o := range options {
		if o == "" || slices.Contains(options[:i], o) { // suaranya memakai hash dari tulisannya, jadi yang kembar tidak bisa dibedakan
			return errors.New("pilihannya tidak boleh kosong atau kembar")
		}
	}
	most := 1
	if many {
		most = 0
	}
	msg := c.wm.BuildPollCreation(question, options, most)
	return c.sendCard(ctx, chat, replyTo, msg, func(info *waE2E.ContextInfo) { msg.PollCreationMessage.ContextInfo = info })
}

func (c *Client) sendCard(ctx context.Context, chat, replyTo string, msg *waE2E.Message, set func(*waE2E.ContextInfo)) error {
	to, info, err := c.outgoing(ctx, chat, replyTo)
	if err != nil {
		return err
	}
	if to == types.StatusBroadcastJID {
		return errors.New("status hanya mendukung teks, foto, atau video")
	}
	set(info)
	_, err = c.post(ctx, to, chat, msg)
	return err
}

// --- suara polling

// Vote memilih atau membatalkan satu pilihan di polling. option adalah nomor urutnya mulai dari 0.
func (c *Client) Vote(ctx context.Context, chat, id string, option int) error {
	to, m, err := c.target(chat, id)
	if err != nil {
		return err
	}
	src := &waE2E.Message{}
	if err := proto.Unmarshal(m.Media, src); err != nil {
		return err
	}
	poll := pollOf(src)
	if option < 0 || option >= len(poll.GetOptions()) {
		return errors.New("pilihannya tidak ada")
	}
	votes, err := c.DB.Votes(chat, id)
	if err != nil {
		return err
	}
	me, old := c.canon(c.wm.Store.GetJID()), ""
	for _, v := range votes {
		if v.Sender == me {
			old = v.Emoji
		}
	}
	choice := toggled(old, option, poll.GetSelectableOptionsCount())
	var names []string
	for _, n := range strings.Fields(choice) {
		i, _ := strconv.Atoi(n)
		names = append(names, poll.GetOptions()[i].GetOptionName())
	}
	from, sender := origin(m)
	msg, err := c.wm.BuildPollVote(ctx, &types.MessageInfo{ID: id, MessageSource: types.MessageSource{
		Chat: from, Sender: sender, IsFromMe: m.FromMe, IsGroup: from.Server == types.GroupServer}}, names)
	if err == nil {
		_, err = c.wm.SendMessage(ctx, to, msg)
	}
	if errors.Is(err, whatsmeow.ErrOriginalMessageSecretNotFound) {
		return errors.New("kunci pollingnya tidak ada di sini, pilih dari HP saja")
	} else if err != nil {
		return fmt.Errorf("gagal memilih: %w", err)
	}
	return c.DB.Vote(chat, store.Reaction{ID: id, Sender: me, Emoji: choice, TS: msg.PollUpdateMessage.GetSenderTimestampMS()})
}

// toggled menambah atau mencabut satu pilihan. most 1 berarti cuma boleh satu.
func toggled(old string, option int, most uint32) string {
	picks, n := strings.Fields(old), strconv.Itoa(option)
	at := slices.Index(picks, n)
	switch {
	case at >= 0:
		picks = slices.Delete(picks, at, at+1)
	case most == 1:
		picks = []string{n}
	default:
		picks = append(picks, n)
		slices.SortFunc(picks, func(a, b string) int { return cmp.Or(len(a)-len(b), strings.Compare(a, b)) })
	}
	return strings.Join(picks, " ")
}

// votedLive menghitung suara yang baru masuk. Isinya dienkripsi dengan kunci dari pesan pollingnya.
func (c *Client) votedLive(e *events.Message) error {
	who, u := c.base(e.Info, ""), e.Message.GetPollUpdateMessage()
	v, err := c.wm.DecryptPollVote(context.Background(), e)
	if err != nil { // biasanya karena pollingnya dibuat sebelum perangkat ini ditautkan
		c.log.Warnf("Suara polling di %s tidak bisa dibuka: %v", who.Chat, err)
		return nil
	}
	return c.voted(who.Chat, u.GetPollCreationMessageKey().GetID(), who.Sender, v, u.GetSenderTimestampMS())
}

// voted mencocokkan hash di satu suara dengan pilihan pollingnya, lalu menyimpannya.
func (c *Client) voted(chat, id, sender string, v *waE2E.PollVoteMessage, ts int64) error {
	m, ok, err := c.DB.Get(chat, id)
	src := &waE2E.Message{}
	if err != nil || !ok || proto.Unmarshal(m.Media, src) != nil {
		return err
	}
	var picks []string
	for i, o := range pollOf(src).GetOptions() {
		hash := whatsmeow.HashPollOptions([]string{o.GetOptionName()})[0]
		if slices.ContainsFunc(v.GetSelectedOptions(), func(h []byte) bool { return string(h) == string(hash) }) {
			picks = append(picks, strconv.Itoa(i))
		}
	}
	return c.DB.Vote(chat, store.Reaction{ID: id, Sender: sender, Emoji: strings.Join(picks, " "), TS: ts})
}
