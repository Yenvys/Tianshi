package wa

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/types"
)

func TestDetailGrup(t *testing.T) {
	c := client(t)
	made := time.Unix(1700000000, 0)
	info := &types.GroupInfo{
		GroupTopic: types.GroupTopic{Topic: "Rapat tiap Jumat"}, GroupLocked: types.GroupLocked{IsLocked: true}, GroupCreated: made,
		MemberAddMode: types.GroupMemberAddModeAdmin, ParticipantCount: 3,
		Participants: []types.GroupParticipant{
			{JID: budiLID, LID: budiLID, PhoneNumber: budi, IsAdmin: true, IsSuperAdmin: true},
			{JID: c.wm.Store.LID, LID: c.wm.Store.LID, PhoneNumber: me},
			{JID: types.NewJID("555", types.HiddenUserServer)},
		},
	}
	a := c.about(info)
	if a.Text != "Rapat tiap Jumat" || !a.Created.Equal(made) || a.Count != 3 {
		t.Fatalf("detail = %+v", a)
	}
	var got []string
	for _, m := range a.Members {
		got = append(got, fmt.Sprint(m.JID, " ", m.Addr, " ", m.Admin, " ", m.Owner))
	}
	eq(t, "anggota", got, "62811@s.whatsapp.net 999@lid true true", "62800@s.whatsapp.net 111@lid false false", "555@lid 555@lid false false")
	if a.Admin || a.CanRename || a.CanAdd {
		t.Fatalf("anggota biasa di grup terkunci: %+v", a)
	}

	info.IsLocked, info.MemberAddMode = false, types.GroupMemberAddModeAllMember
	if a := c.about(info); a.Admin || !a.CanRename || !a.CanAdd {
		t.Fatalf("anggota biasa di grup terbuka: %+v", a)
	}
	info.IsLocked, info.MemberAddMode, info.Participants[1].IsAdmin = true, types.GroupMemberAddModeAdmin, true
	if a := c.about(info); !a.Admin || !a.CanRename || !a.CanAdd {
		t.Fatalf("admin: %+v", a)
	}
}

func TestUbahGrupDitolak(t *testing.T) {
	c, ctx, begin := client(t), context.Background(), time.Now()
	for what, err := range map[string]error{
		"ganti nama chat pribadi": c.RenameGroup(ctx, budi.String(), "x"),
		"keluar chat pribadi":     c.LeaveGroup(ctx, budi.String()),
		"anggota chat pribadi":    c.SetMember(ctx, budi.String(), me.String(), true),
		"menambah grup ke grup":   c.SetMember(ctx, grup.String(), grup.String(), true),
	} {
		if err == nil || errors.Is(err, errOffline) {
			t.Fatalf("%s: %v", what, err)
		}
	}
	if time.Since(begin) > 5*time.Second {
		t.Fatal("menunggu koneksi dulu padahal sudah pasti salah")
	}

	for err, want := range map[error]string{
		whatsmeow.ErrNotInGroup:        "bukan anggota",
		whatsmeow.ErrGroupNotFound:     "bukan anggota",
		whatsmeow.ErrIQForbidden:       "admin",
		whatsmeow.ErrIQNotAuthorized:   "admin",
		whatsmeow.ErrIQNotAcceptable:   "kepanjangan",
		errors.New("koneksi terputus"): "koneksi terputus",
	} {
		if got := groupError(fmt.Errorf("x: %w", err)); !strings.Contains(got.Error(), want) {
			t.Fatalf("%v jadi %q, mau berisi %q", err, got, want)
		}
	}
	for code, want := range map[int]string{403: "privasi", 404: "tidak terdaftar", 408: "baru saja keluar", 409: "sudah menjadi anggota", 419: "penuh", 500: "500"} {
		if got := memberError(code); !strings.Contains(got.Error(), want) {
			t.Fatalf("kode %d jadi %q, mau berisi %q", code, got, want)
		}
	}
}
