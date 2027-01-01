package wa

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/types"

	"github.com/Yenvys/tianshi/internal/store"
)

// About mengambil detail grup dan anggotanya, atau info di profil orangnya.
func (c *Client) About(ctx context.Context, chat string) (a store.About, err error) {
	if to, err := types.ParseJID(chat); err == nil && to.Server == types.NewsletterServer {
		return c.aboutChannel(ctx, to)
	}
	to, err := c.reach(chat)
	if err != nil {
		return a, err
	}
	if to.Server == types.GroupServer {
		info, err := c.wm.GetGroupInfo(ctx, to)
		if err != nil {
			return a, groupError(err)
		}
		return c.about(info), nil
	}
	users, err := c.wm.GetUserInfo(ctx, []types.JID{to})
	if err != nil {
		return a, fmt.Errorf("gagal mengambil detail: %w", err)
	}
	for _, u := range users { // cuma satu, tapi alamatnya bisa beda dari yang diminta
		a.Text = u.Status
	}
	if c.canon(to) == c.canon(c.wm.Store.GetJID()) {
		a.Name = c.wm.Store.PushName
		// GetUserInfo sering mengembalikan spasi/karakter kosong dari node <status> lama,
		// jadi pakai Info ephemeral yang terakhir dipasang dari whatsli selama belum kedaluwarsa.
		if cached, err := c.DB.SelfInfo(); err == nil && cached != "" {
			a.Text = cached
		}
	}
	return a, nil
}

func (c *Client) about(g *types.GroupInfo) store.About {
	a := store.About{Text: g.Topic, Created: g.GroupCreated, Count: max(g.ParticipantCount, len(g.Participants))}
	me := c.canon(c.wm.Store.GetJID())
	for _, p := range g.Participants {
		jid := p.JID
		if !p.PhoneNumber.IsEmpty() { // jadi tidak perlu mencari nomor dari LID-nya satu per satu
			jid = p.PhoneNumber
		}
		m := store.Member{JID: c.canon(jid), Addr: p.JID.String(), Admin: p.IsAdmin, Owner: p.IsSuperAdmin}
		a.Admin = a.Admin || m.Admin && m.JID == me
		a.Members = append(a.Members, m)
	}
	a.CanRename = a.Admin || !g.IsLocked
	a.CanAdd = a.Admin || g.MemberAddMode == types.GroupMemberAddModeAllMember
	return a
}

func (c *Client) RenameGroup(ctx context.Context, chat, name string) error {
	to, err := c.group(chat)
	if err != nil {
		return err
	}
	if err := c.wm.SetGroupName(ctx, to, name); err != nil {
		return groupError(err)
	}
	return c.DB.SetName(chat, name)
}

// LeaveGroup keluar dari grup. Riwayatnya tetap ada di sini.
func (c *Client) LeaveGroup(ctx context.Context, chat string) error {
	to, err := c.group(chat)
	if err != nil {
		return err
	}
	return groupError(c.wm.LeaveGroup(ctx, to))
}

// SetMember menambah atau mengeluarkan satu orang.
func (c *Client) SetMember(ctx context.Context, chat, who string, in bool) error {
	person, err := types.ParseJID(who)
	if err != nil || !wanted(person) || person.Server == types.GroupServer {
		return fmt.Errorf("bukan orang: %q", who)
	}
	to, err := c.group(chat)
	if err != nil {
		return err
	}
	action := whatsmeow.ParticipantChangeRemove
	if in {
		action = whatsmeow.ParticipantChangeAdd
	}
	result, err := c.wm.UpdateGroupParticipants(ctx, to, []types.JID{person}, action)
	if err != nil {
		return groupError(err)
	}
	for _, p := range result {
		if p.Error != 0 {
			return memberError(p.Error)
		}
	}
	return nil
}

func (c *Client) group(chat string) (types.JID, error) {
	if !strings.HasSuffix(chat, "@"+types.GroupServer) {
		return types.JID{}, fmt.Errorf("bukan grup: %q", chat)
	}
	return c.reach(chat)
}

func groupError(err error) error {
	switch {
	case errors.Is(err, whatsmeow.ErrNotInGroup), errors.Is(err, whatsmeow.ErrGroupNotFound):
		return errors.New("sudah bukan anggota grup ini, atau grupnya sudah tidak ada")
	case errors.Is(err, whatsmeow.ErrIQForbidden), errors.Is(err, whatsmeow.ErrIQNotAuthorized):
		return errors.New("ditolak WhatsApp, kemungkinan cuma admin yang boleh")
	case errors.Is(err, whatsmeow.ErrIQNotAcceptable):
		return errors.New("ditolak WhatsApp, kemungkinan namanya kepanjangan")
	}
	return err
}

// memberError menerjemahkan alasan server menolak satu anggota. whatsmeow cuma meneruskan kodenya.
func memberError(code int) error {
	if why := map[int]string{
		403: "setelan privasinya tidak mengizinkan ditambahkan, kirim undangan dari HP",
		404: "nomornya tidak terdaftar di WhatsApp",
		408: "orangnya baru saja keluar dari grup, coba lagi nanti",
		409: "pengguna sudah menjadi anggota",
		419: "grupnya penuh",
	}[code]; why != "" {
		return errors.New(why)
	}
	return fmt.Errorf("ditolak WhatsApp (kode %d)", code)
}
