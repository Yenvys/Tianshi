package tui

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"whatsli/internal/book"
	"whatsli/internal/store"
)

// about adalah halaman detail yang menutupi isi chat.
type about struct {
	store.About
	loaded  bool
	rows    []entry
	at, top int
	photo   *pic // nil kalau tidak ada fotonya
}

// entry adalah satu baris di halaman detail. run nil berarti cuma keterangan.
type entry struct {
	item
	who *store.Member // nil kalau bukan anggota
	pic *pic          // baris ini potongan ke-row dari foto profilnya
	row int
}

type aboutMsg struct {
	chat  string
	about store.About
	err   error
}

// openAbout membuka halaman detail, atau menutupnya kalau sudah terbuka.
func (m *model) openAbout() tea.Cmd {
	if m.about != nil {
		m.closeAbout()
		return nil
	}
	if m.chat == "" || m.isStory() {
		return nil
	}
	m.forward = store.Message{}
	m.input.Blur()
	m.about, m.focus = &about{}, onAbout
	m.layoutAbout()
	return tea.Batch(m.loadAbout(), m.loadPhoto())
}

func (m *model) closeAbout() {
	m.about, m.question = nil, ""
	m.query.Blur()
	if m.focus != onList {
		m.focus = onChat
	}
}

func (m *model) loadAbout() tea.Cmd {
	chat := m.chat
	return func() tea.Msg {
		a, err := m.About(chat)
		return aboutMsg{chat, a, err}
	}
}

func (m *model) showAbout(msg aboutMsg) {
	if m.about == nil || msg.chat != m.chat {
		return // halamannya sudah ditutup
	}
	if msg.err != nil {
		m.closeAbout()
		m.fail(msg.err)
		return
	}
	m.fail(m.refresh()) // nomor dan nama anggotanya bisa baru diketahui sekarang
	m.about.About, m.about.loaded = msg.about, true
	m.layoutAbout()
}

// layoutAbout menyusun ulang barisnya, setelah datanya datang atau lebar layar berubah.
func (m *model) layoutAbout() {
	a := m.about
	if a == nil {
		return
	}
	a.rows = []entry{{item: item{"← Kembali", func() tea.Cmd { m.closeAbout(); return nil }}}}
	w := max(1, m.paneW()-2)
	add := func(text string, run func() tea.Cmd) { a.rows = append(a.rows, entry{item: item{text, run}}) }
	note := func(text string) {
		text = strings.ReplaceAll(strings.TrimSpace(book.Clean(text)), "\t", "    ")
		for _, s := range strings.Split(ansi.Wrap(text, w, ""), "\n") {
			add(s, nil)
		}
	}
	if p := a.photo; p != nil && p.cols <= w {
		for y := range p.rows {
			a.rows = append(a.rows, entry{pic: p, row: y})
		}
		note("")
	}
	number, person := strings.CutSuffix(m.chat, "@s.whatsapp.net")
	switch {
	case !a.loaded:
		note("Mengambil detail…")
	case !strings.HasSuffix(m.chat, "@g.us"):
		if person {
			note("Nomor   +" + number)
		}
		note("Info    " + cmp.Or(strings.TrimSpace(book.Clean(a.Text)), "kosong atau disembunyikan"))
	default:
		if a.Text != "" {
			note(a.Text)
			note("")
		}
		if !a.Created.IsZero() {
			note("Dibuat  " + date(a.Created))
			note("")
		}
		if a.CanRename {
			add("Ganti nama", m.askName)
		}
		if a.CanAdd {
			add("Tambah anggota", m.askMember)
		}
		add("Keluar dari grup", func() tea.Cmd {
			chat := m.chat
			m.confirm(m.rowY(), "Ya, keluar dari grup", "Sudah keluar dari "+m.book.Name(chat), func() error { return m.Leave(chat) })
			return nil
		})
		note("")
		note(fmt.Sprintf("%d anggota", a.Count))
		m.layoutMembers()
	}
	if a.at = min(a.at, len(a.rows)-1); a.rows[a.at].pic != nil {
		a.at = 0
	}
	m.scrollAbout(0)
}

// layoutMembers mengurutkan anggota: kita sendiri, admin, lalu sesuai nama. Yang cuma nomor paling akhir.
func (m *model) layoutMembers() {
	type named struct {
		store.Member
		rank      int
		name, key string
	}
	var list []named
	for _, who := range m.about.Members {
		x := named{who, 2, m.book.Name(who.JID), ""}
		x.key = strings.ToLower(strings.TrimPrefix(x.name, "~"))
		switch {
		case who.JID == m.Me:
			x.rank = 0
		case who.Admin:
			x.rank = 1
		case strings.HasPrefix(x.name, "+"):
			x.rank = 3
		}
		list = append(list, x)
	}
	slices.SortStableFunc(list, func(a, b named) int { return cmp.Or(a.rank-b.rank, strings.Compare(a.key, b.key)) })
	for _, x := range list {
		label := x.name
		if x.Owner {
			label += " · pembuat"
		} else if x.Admin {
			label += " · admin"
		}
		m.about.rows = append(m.about.rows, entry{item: item{label, func() tea.Cmd { m.visit(x.JID); return nil }}, who: &x.Member})
	}
}

// --- mengubah grup

func (m *model) askName() tea.Cmd {
	chat := m.chat
	return m.prompt("Nama baru:", m.book.Name(chat), func(name string) tea.Cmd {
		if name != "" && name != m.book.Name(chat) {
			m.confirm(m.sy(1), "Ganti jadi "+name, "Nama grup diganti", func() error { return m.Rename(chat, name) })
		}
		return nil
	})
}

func (m *model) askMember() tea.Cmd {
	chat := m.chat
	return m.prompt("Nama atau nomor:", "", func(q string) tea.Cmd {
		who, err := m.book.Resolve(q, true)
		switch {
		case err != nil:
			m.fail(err)
		case strings.HasSuffix(who, "@g.us"):
			m.notice = "Itu grup, bukan orang"
		case slices.ContainsFunc(m.about.Members, func(x store.Member) bool { return x.JID == who }):
			m.notice = m.book.Name(who) + " sudah jadi anggota"
		default:
			m.confirm(m.sy(1), "Tambah "+m.person(who), m.book.Name(who)+" ditambahkan", func() error { return m.SetMember(chat, who, true) })
		}
		return nil
	})
}

// memberMenu membuka menu untuk anggota yang disorot.
func (m *model) memberMenu() {
	a := m.about
	who := a.rows[a.at].who
	if who == nil {
		return
	}
	chat, y := m.chat, m.rowY()
	items := []item{{"Buka chat", a.rows[a.at].run}}
	if a.Admin && who.JID != m.Me && !who.Owner { // pembuat grup tidak bisa dikeluarkan
		items = append(items, item{"Keluarkan dari grup", func() tea.Cmd {
			m.confirm(y, "Keluarkan "+m.person(who.JID), m.book.Name(who.JID)+" dikeluarkan", func() error { return m.SetMember(chat, who.Addr, false) })
			return nil
		}})
	}
	m.show(m.paneX()+4, y, 0, items...)
}

// confirm bertanya dulu dengan Batal yang tersorot, karena perubahannya kelihatan ke semua anggota.
func (m *model) confirm(y int, label, note string, fn func() error) {
	m.show(m.paneX()+4, y, 1, item{label, func() tea.Cmd {
		m.closePrompt()
		m.notice = "Sebentar…"
		return func() tea.Msg { return doneMsg{err: fn(), note: note} }
	}}, item{label: "Batal"})
}

// person adalah nama beserta nomornya, supaya yang namanya sama tidak tertukar.
func (m *model) person(jid string) string {
	name := m.book.Name(jid)
	if number, ok := strings.CutSuffix(jid, "@s.whatsapp.net"); ok && name != "+"+number {
		name += " (+" + number + ")"
	}
	return name
}

// prompt membuka isian satu baris di tempat judul.
func (m *model) prompt(label, value string, submit func(string) tea.Cmd) tea.Cmd {
	m.question, m.answer, m.before, m.focus = label, submit, m.focus, onQuery
	m.query.SetValue(value)
	m.query.CursorEnd()
	return m.query.Focus()
}

func (m *model) closePrompt() {
	if m.question != "" {
		m.question, m.focus = "", m.before
		m.query.Blur()
	}
}

func (m *model) asking() bool { return m.question != "" && m.focus == onQuery }

// queryLabel adalah tulisan di depan kotak isian satu baris.
func (m *model) queryLabel() string {
	return cmp.Or(m.question, "Cari:")
}

// --- layar, keyboard, dan mouse

func (m *model) viewAbout(out []string) {
	a, w := m.about, m.paneW()
	out[0] = " " + bold.Render(m.book.Name(m.chat))
	for y := 1; y < len(out) && a.top+y-1 < len(a.rows); y++ {
		i := a.top + y - 1
		s := " " + fit(a.rows[i].label, max(0, w-2)) + " "
		if p := a.rows[i].pic; p != nil && a.rows[i].row < len(p.text) {
			s = " " + p.text[a.rows[i].row]
		}
		switch {
		case i == a.at && m.focus == onAbout:
			s = pick.Render(s)
		case a.rows[i].run != nil && a.rows[i].who == nil:
			s = accent2.Render(s)
		}
		out[y] = s
	}
}

// rowY adalah baris layar tepat di bawah yang disorot.
func (m *model) rowY() int { return m.sy(m.about.at - m.about.top + 2) }

func (m *model) stepAbout(n int) {
	a := m.about
	a.at = min(max(a.at+n, 0), len(a.rows)-1)
	for a.rows[a.at].pic != nil { // fotonya dilewati. Baris pertama dan terakhir tidak pernah foto
		a.at += cmp.Compare(n, 0)
	}
	a.top = follow(a.top, a.at, m.h-2, len(a.rows))
}

func (m *model) scrollAbout(n int) {
	m.about.top = max(0, min(m.about.top+n, len(m.about.rows)-(m.h-2)))
}

func (m *model) aboutKey(s string) tea.Cmd {
	switch s {
	case "esc":
		m.closeAbout()
	case "enter":
		return m.runAbout()
	case "m":
		m.memberMenu()
	case "pgup":
		m.stepAbout(2 - m.h)
	case "pgdown":
		m.stepAbout(m.h - 2)
	case "j", "down":
		m.stepAbout(1)
	case "k", "up":
		m.stepAbout(-1)
	}
	return nil
}

func (m *model) runAbout() tea.Cmd {
	if run := m.about.rows[m.about.at].run; run != nil {
		return run()
	}
	return nil
}

func (m *model) clickAbout(y int, b tea.MouseButton) tea.Cmd {
	at := m.about.top + y
	if at >= len(m.about.rows) {
		return nil
	}
	m.closePrompt()
	m.focus, m.about.at = onAbout, at
	switch b {
	case tea.MouseLeft:
		return m.runAbout()
	case tea.MouseRight:
		m.memberMenu()
	}
	return nil
}
