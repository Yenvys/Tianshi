package tui

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/Yenvys/tianshi/internal/book"
	"github.com/Yenvys/tianshi/internal/store"
)

// about adalah halaman yang menutupi isi chat: detail chat itu sendiri, atau satu halaman setelan.
type about struct {
	store.About
	page    string // kosong untuk detail chat, selain itu rowProfil, rowPrivasi, atau rowPilih
	loaded  bool
	rows    []entry
	at, top int
	photo   *pic // nil kalau layarnya terlalu pendek

	mode   string          // rowPilih: siapa yang sedang dipilihkan, AudienceExcept atau AudienceOnly
	picked map[string]bool // rowPilih: yang sudah dicentang
	filter string
}

type aboutMsg struct {
	chat  string
	about store.About
	err   error
}

// openAbout membuka halaman detail, atau menutupnya kalau sudah terbuka.
func (m *model) openAbout() tea.Cmd {
	if m.about != nil {
		if m.about.page == "" {
			m.closeAbout()
		}
		return nil
	}
	if m.chat == "" || m.isStory() {
		return nil
	}
	m.forward = store.Message{}
	m.input.Blur()
	dropArt("kompas")
	m.about, m.focus = &about{}, onAbout
	return tea.Batch(m.loadAbout(), m.loadPhoto())
}

// leaveAbout mundur satu halaman.
func (m *model) leaveAbout() tea.Cmd {
	switch m.about.page {
	case "":
		m.closeAbout()
	case rowPilih:
		return m.openPage(rowPrivasi)
	default:
		if m.focus = onList; !m.wide() || m.folder != rowSetelan { // di Setelan halamannya tetap tampil di samping daftarnya
			m.about = nil
		}
	}
	return nil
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
	if m.about == nil || m.about.page != "" || msg.chat != m.chat {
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
	id := 0
	if len(a.rows) > 0 {
		id = a.rows[a.at].id
	}
	s := &sheet{w: m.sheetW(), airy: m.h >= 34}
	switch a.page {
	case rowProfil:
		m.sheetProfile(s)
	case rowPrivasi:
		m.sheetPrivacy(s)
	case rowPilih:
		m.sheetPeople(s)
	default:
		m.sheetChat(s)
	}
	a.rows = s.rows
	m.settleAbout(id)
}

func (m *model) sheetChat(s *sheet) {
	a, name := m.about, m.book.Name(m.chat)
	s.back(m.leaveAbout)
	s.photo(a.photo)
	s.center(bold.Render(name))
	number, person := strings.CutSuffix(m.chat, "@s.whatsapp.net")
	switch {
	case !a.loaded:
		s.center(faint.Render("Mengambil detail…"))
	case m.isChannel():
		info := []string{"Channel"}
		if a.Count > 0 {
			info = append(info, fmt.Sprintf("%d pengikut", a.Count))
		}
		if !a.Created.IsZero() {
			info = append(info, "dibuat "+date(a.Created))
		}
		s.center(faint.Render(strings.Join(info, "  •  ")))
		s.open("Deskripsi", "")
		if strings.TrimSpace(book.Clean(a.Text)) == "" {
			s.note("Tidak ada deskripsi", faint)
		} else {
			s.note(a.Text, lipgloss.NewStyle())
		}
		s.close()
	case !strings.HasSuffix(m.chat, "@g.us"):
		if person && name != "+"+number {
			s.center(faint.Render("+" + number))
		}
		s.open("Info", "")
		if strings.TrimSpace(book.Clean(a.Text)) == "" {
			s.note("Tidak tersedia atau disembunyikan", faint)
		} else {
			s.note(a.Text, lipgloss.NewStyle())
		}
		s.close()
	default:
		about := []string{"Grup", fmt.Sprintf("%d anggota", a.Count)}
		if !a.Created.IsZero() {
			about = append(about, "dibuat "+date(a.Created))
		}
		s.center(faint.Render(strings.Join(about, "  •  ")))
		if strings.TrimSpace(book.Clean(a.Text)) != "" {
			s.open("Deskripsi", "")
			s.note(a.Text, lipgloss.NewStyle())
			s.close()
		}
		s.open("Kelola", "")
		if a.CanRename {
			s.button(m.glyph("\uf040", "»"), "Ubah nama", accent2, m.askName)
		}
		if a.CanAdd {
			s.button(m.glyph("\uf234", "+"), "Tambah anggota", accent2, m.askMember)
		}
		s.button(m.glyph("\uf08b", "×"), "Keluar dari grup", red, func() tea.Cmd {
			chat := m.chat
			m.confirm(m.rowY(), "Ya, keluar dari grup", "Sudah keluar dari "+m.book.Name(chat), func() error { return m.Leave(chat) })
			return nil
		})
		s.close()
		s.open("Anggota", fmt.Sprint(a.Count))
		m.sheetMembers(s)
		s.close()
	}
}

// sheetMembers mengurutkan anggota: kita sendiri, admin, lalu sesuai nama. Yang cuma nomor paling akhir.
func (m *model) sheetMembers(s *sheet) {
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
		role := ""
		if x.Owner {
			role = mine.Render("pembuat")
		} else if x.Admin {
			role = accent2.Render("admin")
		}
		number := ""
		if n, ok := strings.CutSuffix(x.JID, "@s.whatsapp.net"); ok && x.name != "+"+n {
			number = "+" + n
		}
		left, under := m.badge(row{face: x.JID, name: x.name}, lipgloss.NewStyle())
		e := s.choice(func() tea.Cmd { m.visit(x.JID); return nil },
			spread(left+"  "+lipgloss.NewStyle().Foreground(cBright).Render(x.name), role, s.inner()), under+"  "+faint.Render(number))
		e.who, e.face = &x.Member, x.JID
	}
}

// --- mengubah grup

func (m *model) askName() tea.Cmd {
	chat := m.chat
	return m.prompt("Nama baru:", m.book.Name(chat), func(name string) tea.Cmd {
		if name != "" && name != m.book.Name(chat) {
			m.confirm(m.sy(1), "Ubah menjadi "+name, "Nama grup diperbarui", func() error { return m.Rename(chat, name) })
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
			m.notice = "Tujuan merupakan grup, bukan kontak"
		case slices.ContainsFunc(m.about.Members, func(x store.Member) bool { return x.JID == who }):
			m.notice = m.book.Name(who) + " sudah menjadi anggota"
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
