package wa

import (
	"context"
	"fmt"
	"strings"
	"testing"

	waBinary "go.mau.fi/whatsmeow/binary"
	"go.mau.fi/whatsmeow/types"

	"github.com/Yenvys/tianshi/internal/store"
)

func TestTagKeOrangnya(t *testing.T) {
	c := client(t)
	c.wm.Store.LIDs.PutLIDMapping(context.Background(), budiLID, budi)
	if got := fmt.Sprint(c.Alias("999"), " ", c.Alias("888")); got != budi.String()+" 888@lid" {
		t.Fatalf("%s", got)
	}
}

func TestPrivasiStatus(t *testing.T) {
	c := client(t)
	c.wm.Store.LIDs.PutLIDMapping(context.Background(), budiLID, budi)

	// Bentuknya sama dengan jawaban server waktu dibaca.
	list, err := audienceList(store.Audience{Mode: store.AudienceExcept, List: []string{budi.String()}})
	if err != nil || list.Tag != "list" || list.Attrs["type"] != "blacklist" {
		t.Fatalf("%v %v", list, err)
	}
	if users := list.Content.([]waBinary.Node); len(users) != 1 || users[0].Tag != "user" || users[0].Attrs["jid"] != budi {
		t.Fatalf("%v", users)
	}
	for _, bad := range []store.Audience{{}, {Mode: "semua"}, {Mode: store.AudienceOnly}, {Mode: store.AudienceExcept}, {Mode: store.AudienceOnly, List: []string{grup.String()}}} {
		if _, err := audienceList(bad); err == nil {
			t.Errorf("%+v diterima", bad)
		}
	}

	got := c.audience(types.StatusPrivacy{Type: types.StatusPrivacyTypeWhitelist, List: []types.JID{budiLID, budi}})
	if fmt.Sprint(got) != fmt.Sprint(store.Audience{Mode: store.AudienceOnly, List: []string{budi.String()}}) {
		t.Fatalf("dibaca sebagai %v", got)
	}
	if !same(got, store.Audience{Mode: store.AudienceOnly, List: []string{budi.String()}}) || same(got, store.Audience{Mode: store.AudienceExcept, List: got.List}) ||
		same(got, store.Audience{Mode: store.AudienceOnly, List: []string{me.String()}}) {
		t.Fatal("hasil baca ulangnya salah dibandingkan")
	}
}

// whatsmeow mencocokkan yang dikecualikan apa adanya dengan kontak, yang tersimpan sebagai nomor. LID tidak akan pernah cocok.
func TestStatusTidakBocorKeYangDikecualikan(t *testing.T) {
	for _, tc := range []struct {
		p    types.StatusPrivacy
		leak bool
	}{
		{types.StatusPrivacy{Type: types.StatusPrivacyTypeContacts}, false},
		{types.StatusPrivacy{Type: types.StatusPrivacyTypeBlacklist, List: []types.JID{budi}}, false},
		{types.StatusPrivacy{Type: types.StatusPrivacyTypeBlacklist, List: []types.JID{budi, budiLID}}, true},
		{types.StatusPrivacy{Type: types.StatusPrivacyTypeWhitelist, List: []types.JID{budiLID}}, false},
	} {
		if err := leaks(tc.p); (err != nil) != tc.leak || err != nil && !strings.Contains(err.Error(), "dari HP") {
			t.Errorf("%v: %v", tc.p, err)
		}
	}
}
