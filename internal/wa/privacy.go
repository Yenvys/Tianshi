package wa

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"go.mau.fi/whatsmeow"
	waBinary "go.mau.fi/whatsmeow/binary"
	"go.mau.fi/whatsmeow/types"

	"github.com/Yenvys/Tianshi/internal/store"
)

// Audience membaca siapa yang bisa melihat status kita, dari setelan yang sama dengan di HP.
func (c *Client) Audience(ctx context.Context) (a store.Audience, err error) {
	if !c.wm.WaitForConnection(30 * time.Second) {
		return a, errOffline
	}
	all, err := c.wm.GetStatusPrivacy(ctx)
	if err != nil {
		return a, fmt.Errorf("gagal membaca privasi status: %w", err)
	}
	return c.audience(all[0]), nil
}

func (c *Client) audience(p types.StatusPrivacy) store.Audience {
	a := store.Audience{Mode: string(p.Type)}
	for _, jid := range p.List {
		if who := c.canon(jid); !slices.Contains(a.List, who) {
			a.List = append(a.List, who)
		}
	}
	return a
}

// SetAudience mengubahnya. whatsmeow cuma bisa membaca setelan ini, jadi permintaannya disusun sendiri dan
// hasilnya dibaca ulang: lebih baik gagal daripada status dilihat orang yang salah.
func (c *Client) SetAudience(ctx context.Context, a store.Audience) error {
	list, err := audienceList(a)
	if err != nil {
		return err
	}
	if !c.wm.WaitForConnection(30 * time.Second) {
		return errOffline
	}
	_, err = c.wm.DangerousInternals().SendIQ(ctx, whatsmeow.DangerousInfoQuery{
		Namespace: "status", Type: "set", To: types.ServerJID,
		Content: []waBinary.Node{{Tag: "privacy", Content: []waBinary.Node{list}}},
	})
	if err != nil {
		return fmt.Errorf("WhatsApp menolak perubahannya, ganti dari HP saja: %w", err)
	}
	if now, err := c.Audience(ctx); err != nil {
		return err
	} else if !same(now, a) {
		return errors.New("WhatsApp tidak memakai perubahannya, ganti dari HP saja")
	}
	return nil
}

func audienceList(a store.Audience) (n waBinary.Node, err error) {
	switch a.Mode {
	case store.AudienceAll:
		a.List = nil
	case store.AudienceExcept, store.AudienceOnly:
		if len(a.List) == 0 {
			return n, errors.New("pilih minimal satu orang")
		}
	default:
		return n, fmt.Errorf("pilihan tidak dikenal: %q", a.Mode)
	}
	var users []waBinary.Node
	for _, who := range a.List {
		jid, err := types.ParseJID(who)
		if err != nil || jid.Server != types.DefaultUserServer && jid.Server != types.HiddenUserServer {
			return n, fmt.Errorf("bukan orang: %q", who)
		}
		users = append(users, waBinary.Node{Tag: "user", Attrs: waBinary.Attrs{"jid": jid}})
	}
	n = waBinary.Node{Tag: "list", Attrs: waBinary.Attrs{"type": a.Mode}}
	if users != nil {
		n.Content = users
	}
	return n, nil
}

// same membandingkan dua setelan tanpa melihat urutan orangnya.
func same(a, b store.Audience) bool {
	if a.Mode != b.Mode {
		return false
	}
	if a.Mode == store.AudienceAll {
		return true
	}
	x, y := slices.Clone(a.List), slices.Clone(b.List)
	slices.Sort(x)
	slices.Sort(y)
	return slices.Equal(slices.Compact(x), slices.Compact(y))
}

// leaks menolak memasang status kalau ada yang dikecualikan memakai LID: whatsmeow mencocokkannya apa adanya dengan
// kontak yang tersimpan sebagai nomor, jadi orang itu akan tetap kebagian.
func leaks(p types.StatusPrivacy) error {
	if p.Type == types.StatusPrivacyTypeBlacklist && slices.ContainsFunc(p.List, func(j types.JID) bool { return j.Server != types.DefaultUserServer }) {
		return errors.New("status tidak dipasang, karena yang dikecualikan bisa ikut melihat. Pasang dari HP saja")
	}
	return nil
}
