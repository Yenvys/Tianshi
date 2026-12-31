package cli

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"unicode"

	"whatsli/internal/store"
	"whatsli/internal/wa"
)

// book menerjemahkan JID ke nama, dan nama yang diketik user ke JID.
type book struct {
	names map[string]string // "~" di depan berarti nama buatan orangnya sendiri, bukan dari kontak kita
	chats []store.Chat
}

func openBook(ctx context.Context, c *wa.Client) (b book, err error) {
	if b.chats, err = c.DB.Chats(); err != nil {
		return b, err
	}
	if b.names, err = c.Names(ctx); err != nil {
		return b, err
	}
	for _, chat := range b.chats {
		if chat.Name != "" {
			b.names[chat.JID] = chat.Name
		}
	}
	return b, nil
}

func (b book) name(jid string) string {
	if n := b.names[jid]; n != "" {
		return strings.Join(strings.Fields(clean(n)), " ")
	}
	user, server, _ := strings.Cut(jid, "@")
	if user == "0" {
		return "WhatsApp" // akun pengumuman resmi
	}
	if server == "s.whatsapp.net" {
		return "+" + user
	}
	return jid
}

// resolve tidak pernah menebak: kalau yang cocok lebih dari satu, hasilnya error berisi daftarnya.
// Untuk mengirim, nama buatan orang lain ditolak karena siapa pun bisa memakai nama "Mama".
func (b book) resolve(q string, send bool) (string, error) {
	q = strings.TrimSpace(q)
	if q == "" {
		return "", errors.New("tujuannya kosong")
	}
	if _, server, ok := strings.Cut(q, "@"); ok {
		if server == "s.whatsapp.net" || server == "g.us" || server == "lid" {
			return q, nil
		}
		return "", fmt.Errorf("tidak ada chat %q", q)
	}
	if strings.Trim(q, "+-0123456789 ") == "" && len(q) >= 8 {
		number, err := digits(q)
		if err != nil {
			return "", err
		}
		return number + "@s.whatsapp.net", nil
	}

	pool := map[string]string{}
	for _, c := range b.chats {
		pool[c.JID] = b.name(c.JID)
	}
	if send {
		for jid := range b.names {
			pool[jid] = b.name(jid)
		}
	}
	want := strings.ToLower(q)
	var exact, partial, fake []string
	for _, jid := range slices.Sorted(maps.Keys(pool)) {
		name := strings.ToLower(pool[jid])
		bare := strings.TrimPrefix(name, "~")
		switch {
		case !strings.Contains(bare, want):
		case send && bare != name:
			fake = append(fake, jid)
		case bare == want:
			exact = append(exact, jid)
		default:
			partial = append(partial, jid)
		}
	}
	found := exact
	if len(found) == 0 {
		found = partial
	}
	switch {
	case len(found) == 1:
		return found[0], nil
	case len(found) > 1:
		return "", fmt.Errorf("%q cocok dengan lebih dari satu, pakai nama lengkap atau nomornya:%s", q, b.list(found))
	case len(fake) > 0:
		return "", fmt.Errorf("%q bukan kontak tersimpan, pakai nomornya:%s", q, b.list(fake))
	}
	return "", fmt.Errorf("tidak ada chat atau kontak %q", q)
}

func (b book) list(jids []string) (s string) {
	for i, jid := range jids {
		if i == 10 {
			return s + fmt.Sprintf("\n  ... dan %d lagi", len(jids)-i)
		}
		s += "\n  " + b.name(jid) + "  " + strings.TrimSuffix(jid, "@s.whatsapp.net")
	}
	return s
}

var labels = map[string]string{
	"image": "[foto]", "video": "[video]", "audio": "[suara]", "doc": "[file]", "sticker": "[stiker]", "viewonce": "[pesan sekali lihat]",
}

// line menulis satu pesan. Baris lanjutan menjorok supaya isi pesan tidak bisa menyamar jadi pesan lain.
func (b book) line(m store.Message) string {
	who := "Gw"
	if !m.FromMe {
		who = b.name(m.Sender)
	}
	body := strings.TrimSpace(labels[m.Kind] + " " + clean(m.Text))
	switch {
	case m.Revoked:
		body = "[pesan ditarik]"
	case body == "":
		body = "[pesan lain]"
	}
	if m.EditedTS > 0 && !m.Revoked {
		body += " [diedit]"
	}
	switch m.Status {
	case store.StatusPending:
		body += " [belum terkirim]"
	case store.StatusFailed:
		body += " [gagal terkirim]"
	}
	return who + ": " + strings.ReplaceAll(body, "\n", "\n      ")
}

// clean membuang karakter kontrol, karena isi pesan dan nama ditulis orang lain dan bisa berisi perintah terminal.
func clean(s string) string {
	return strings.Map(func(r rune) rune {
		if r == '\n' || r == '\t' {
			return r
		}
		if unicode.IsControl(r) || r >= 0x202a && r <= 0x202e || r >= 0x2066 && r <= 0x2069 {
			return -1
		}
		return r
	}, s)
}
