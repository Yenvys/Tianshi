// Package book menerjemahkan JID ke nama dan pesan ke teks yang aman ditampilkan.
package book

import (
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/Yenvys/tianshi/internal/store"
)

// Book menerjemahkan JID ke nama, dan nama yang diketik user ke JID.
type Book struct {
	Names map[string]string // "~" di depan berarti nama buatan orangnya sendiri, bukan dari kontak kita
	Chats []store.Chat
	Alias func(user string) string // angka di satu tag (nomor atau LID) ke JID orangnya. Boleh nil
}

func Open(db *store.DB, names func() (map[string]string, error), alias func(string) string) (b Book, err error) {
	b.Alias = alias
	if b.Chats, err = db.Chats(); err != nil {
		return b, err
	}
	if b.Names, err = names(); err != nil {
		return b, err
	}
	for _, chat := range b.Chats {
		if chat.Name != "" {
			b.Names[chat.JID] = chat.Name
		}
	}
	return b, nil
}

func (b Book) Name(jid string) string {
	if who, ok := strings.CutPrefix(jid, store.Story); ok {
		return "Status " + b.Name(who)
	}
	if n := b.Names[jid]; n != "" {
		return strings.Join(strings.Fields(Clean(n)), " ")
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

// Resolve tidak pernah menebak: kalau yang cocok lebih dari satu, hasilnya error berisi daftarnya.
// Untuk mengirim, nama buatan orang lain ditolak karena siapa pun bisa memakai nama "Mama".
func (b Book) Resolve(q string, send bool) (string, error) {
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
		number, err := Digits(q)
		if err != nil {
			return "", err
		}
		return number + "@s.whatsapp.net", nil
	}

	pool := map[string]string{}
	for _, c := range b.Chats {
		pool[c.JID] = b.Name(c.JID)
	}
	if send {
		for jid := range b.Names {
			pool[jid] = b.Name(jid)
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

func (b Book) list(jids []string) (s string) {
	for i, jid := range jids {
		if i == 10 {
			return s + fmt.Sprintf("\n  ... dan %d lagi", len(jids)-i)
		}
		s += "\n  " + b.Name(jid) + "  " + strings.TrimSuffix(jid, "@s.whatsapp.net")
	}
	return s
}

var labels = map[string]string{
	"image": "[foto]", "video": "[video]", "audio": "[suara]", "doc": "[file]", "sticker": "[stiker]", "viewonce": "[pesan sekali lihat]",
	"contact": "[kontak]", "location": "[lokasi]", "poll": "[polling]", "event": "[acara]", "invite": "[undangan grup]", "pack": "[paket stiker]",
}

var tags = regexp.MustCompile(`(^|[^\w.])@(\d{5,20})\b`)

// Text membersihkan isi pesan dan mengganti angka di tiap tag dengan nama orangnya. Tag yang sudah jadi dilewatkan ke paint, kalau ada.
func (b Book) Text(s string, paint func(string) string) string {
	if s = Clean(s); !strings.Contains(s, "@") {
		return s
	}
	return tags.ReplaceAllStringFunc(s, func(found string) string {
		before, user, _ := strings.Cut(found, "@")
		jid := user + "@s.whatsapp.net"
		if b.Names[jid] == "" && b.Alias != nil {
			jid = b.Alias(user)
		}
		if b.Names[jid] == "" && (strings.HasSuffix(jid, "@lid") || strings.HasPrefix(jid, user+"@")) {
			return found // tidak tahu siapa
		}
		tag := "@" + b.Name(jid)
		if paint != nil {
			tag = paint(tag)
		}
		return before + tag
	})
}

// Body adalah isi pesan yang siap ditampilkan, tanpa nama pengirim.
func (b Book) Body(m store.Message) string { return b.Paint(m, nil) }

// Paint sama dengan Body, dengan tiap tag dilewatkan ke paint.
func (b Book) Paint(m store.Message, paint func(string) string) string {
	body := strings.TrimSpace(labels[m.Kind] + " " + b.Text(m.Text, paint))
	switch {
	case m.Revoked:
		return "[pesan ditarik]"
	case body == "":
		body = "[pesan lain]"
	}
	if m.EditedTS > 0 {
		body += " [diedit]"
	}
	return body
}

// Sender adalah nama pengirim pesan.
func (b Book) Sender(m store.Message) string {
	if m.FromMe {
		return "Anda"
	}
	return b.Name(m.Sender)
}

// Line menulis satu pesan untuk CLI. Baris lanjutan menjorok supaya isi pesan tidak bisa menyamar jadi pesan lain.
func (b Book) Line(m store.Message) string {
	body := b.Body(m)
	switch m.Status {
	case store.StatusPending:
		body += " [belum terkirim]"
	case store.StatusFailed:
		body += " [gagal terkirim]"
	}
	return b.Sender(m) + ": " + strings.ReplaceAll(body, "\n", "\n      ")
}

// Clean membuang karakter kontrol, karena isi pesan dan nama ditulis orang lain dan bisa berisi perintah terminal.
func Clean(s string) string {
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

// Digits merapikan nomor seperti "+62 812-3456" jadi "628123456".
func Digits(phone string) (string, error) {
	out := strings.NewReplacer("+", "", " ", "", "-", "").Replace(phone)
	if strings.Trim(out, "0123456789") != "" {
		return "", fmt.Errorf("nomor tidak valid: %q", phone)
	}
	if strings.HasPrefix(out, "0") {
		return "", errors.New("pakai kode negara, misalnya 62812xxxx, bukan 0812xxxx")
	}
	return out, nil
}
