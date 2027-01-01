package book

import (
	"strings"
	"testing"

	"github.com/Yenvys/tianshi/internal/store"
)

func TestResolve(t *testing.T) {
	b := Book{
		Names: map[string]string{
			"1@s.whatsapp.net": "Budi", "2@s.whatsapp.net": "Budi Kantor", "3@s.whatsapp.net": "~Mama", "4@s.whatsapp.net": "Ani",
			"5@s.whatsapp.net": "~budi",
		},
		Chats: []store.Chat{{JID: "9@g.us", Name: "Keluarga Budi"}, {JID: "3@s.whatsapp.net"}, {JID: "2@s.whatsapp.net"}},
	}
	for _, tc := range []struct {
		q       string
		send    bool
		jid, er string
	}{
		{"budi", true, "1@s.whatsapp.net", ""},       // nama persis menang, nama buatan orang lain diabaikan
		{"kantor", true, "2@s.whatsapp.net", ""},     // satu-satunya yang mengandung kata itu
		{"bud", true, "", "lebih dari satu"},         // jangan menebak
		{"mama", true, "", "bukan kontak tersimpan"}, // nama buatan sendiri bisa dipalsukan
		{"mama", false, "3@s.whatsapp.net", ""},      // untuk baca boleh
		{"ani", false, "", "tidak ada"},              // kontak tanpa chat tidak bisa dibaca
		{"628123456789", true, "628123456789@s.whatsapp.net", ""},
		{"+62 812-3456-789", true, "628123456789@s.whatsapp.net", ""},
		{"08123456789", true, "", "kode negara"},
		{"9@g.us", true, "9@g.us", ""},
		{"x@newsletter", true, "", "tidak ada"},
		{"", true, "", "kosong"},
	} {
		jid, err := b.Resolve(tc.q, tc.send)
		if jid != tc.jid || (err == nil) != (tc.er == "") || err != nil && !strings.Contains(err.Error(), tc.er) {
			t.Errorf("resolve(%q, %v) = %q, %v", tc.q, tc.send, jid, err)
		}
	}
}

// Isi pesan ditulis orang lain, jadi tidak boleh bisa mengendalikan terminal.
func TestNamaStatus(t *testing.T) {
	b := Book{Names: map[string]string{"62811@s.whatsapp.net": "Budi"}}
	if got := b.Name(store.Story + "62811@s.whatsapp.net"); got != "Status Budi" {
		t.Fatalf("%q", got)
	}
}

func TestClean(t *testing.T) {
	if got := Clean("a\x1b[2J\x07b\u202ec\u009bd\r\ne\t👨‍👩‍👧"); got != "a[2Jbcd\ne\t👨‍👩‍👧" {
		t.Fatalf("%q", got)
	}
}

func TestLine(t *testing.T) {
	b := Book{Names: map[string]string{"1@s.whatsapp.net": "Budi"}}
	m := store.Message{Sender: "1@s.whatsapp.net", Kind: "text", Text: "satu\n12:00 Gw: palsu"}
	if got := b.Line(m); got != "Budi: satu\n      12:00 Gw: palsu" {
		t.Fatalf("%q", got)
	}
	if got := b.Name("0@s.whatsapp.net"); got != "WhatsApp" {
		t.Errorf("akun resmi = %q", got)
	}
	for want, m := range map[string]store.Message{
		"Anda: [foto] pantai":         {FromMe: true, Kind: "image", Text: "pantai"},
		"Anda: halo [gagal terkirim]": {FromMe: true, Kind: "text", Text: "halo", Status: store.StatusFailed},
		"Budi: [pesan ditarik]":     {Sender: "1@s.whatsapp.net", Kind: "text", Revoked: true},
		"+62811: halo [diedit]":     {Sender: "62811@s.whatsapp.net", Kind: "text", Text: "halo", EditedTS: 1},
	} {
		if got := b.Line(m); got != want {
			t.Errorf("%q, mau %q", got, want)
		}
	}
}

func TestDigits(t *testing.T) {
	if got, err := Digits("+62 812-3456"); got != "628123456" || err != nil {
		t.Fatalf("%q %v", got, err)
	}
	for _, bad := range []string{"0812345", "62abc"} {
		if got, err := Digits(bad); err == nil {
			t.Fatalf("%q diterima sebagai %q", bad, got)
		}
	}
}

// Di pesan aslinya, tag cuma berupa "@" dan angka: nomor telepon atau LID.
func TestTag(t *testing.T) {
	b := Book{
		Names: map[string]string{"62811@s.whatsapp.net": "Budi Santoso", "62822@s.whatsapp.net": "~ani\x1b[31m", "777000@lid": "~Tamu"},
		Alias: func(user string) string {
			if user == "9990001" {
				return "62811@s.whatsapp.net"
			}
			if user == "9990002" {
				return "62833@s.whatsapp.net"
			}
			return user + "@lid"
		},
	}
	for in, want := range map[string]string{
		"@9990001 sini":               "<@Budi Santoso> sini",
		"@62822, @777000!":            "<@~ani[31m>, <@~Tamu>!",
		"tahu nomornya saja @9990002": "tahu nomornya saja <@+62833>",
		"tidak dikenal @123456789":    "tidak dikenal @123456789",
		"a@62811 @semua @12 @62811x":  "a@62811 @semua @12 @62811x", // bukan tag
		"bersih\x1b[2J":               "bersih[2J",
	} {
		if got := b.Text(in, func(s string) string { return "<" + s + ">" }); got != want {
			t.Errorf("%q jadi %q, mau %q", in, got, want)
		}
	}
	if got := b.Line(store.Message{FromMe: true, Kind: "image", Text: "buat @9990001"}); got != "Anda: [foto] buat @Budi Santoso" {
		t.Errorf("di CLI: %q", got)
	}
	if got := (Book{}).Text("@62811", nil); got != "@62811" {
		t.Errorf("tanpa kontak: %q", got)
	}
}
