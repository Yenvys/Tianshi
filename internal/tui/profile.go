package tui

import (
	"cmp"
	"fmt"
	"path/filepath"
	"strings"

	tea "charm.land/bubbletea/v2"

	"whatsli/internal/book"
	"whatsli/internal/media"
	"whatsli/internal/store"
)

// Batas dari WhatsApp.
const maxName, maxInfo = 25, 139

type (
	selfMsg struct {
		about store.About
		err   error
	}
	photoPickedMsg struct {
		path string // kosong berarti batal memilih
		err  error
	}
)

func (m *model) loadSelf() tea.Cmd {
	return func() tea.Msg {
		a, err := m.About(m.Me)
		return selfMsg{a, err}
	}
}

func (m *model) gotSelf(r selfMsg) {
	if m.fail(r.err); r.err == nil {
		m.self = &r.about
		m.buildRows()
		m.layoutAbout()
	}
}

// openPage membuka satu halaman setelan di tempat isi chat.
func (m *model) openPage(id string) tea.Cmd {
	dropArt("kompas")
	m.forward, m.searching, m.hits = store.Message{}, false, nil
	m.about = &about{page: id}
	m.layoutAbout()
	if id == rowProfil {
		return tea.Batch(m.loadSelf(), m.loadPhoto())
	}
	return m.loadAudience()
}

// peek menampilkan halaman untuk baris Setelan yang ditunjuk, kalau tempatnya ada.
func (m *model) peek() tea.Cmd {
	if m.folder != rowSetelan || !m.wide() || m.about != nil && m.about.page == m.cur {
		return nil
	}
	return m.openPage(m.cur)
}

// profile mengembalikan nama dan info profil sendiri yang siap ditampilkan.
func (m *model) profile() (name, info string) {
	if m.self == nil {
		return "memuat…", "memuat…"
	}
	return cmp.Or(oneLine(book.Clean(m.self.Name)), "belum ada nama"), cmp.Or(oneLine(book.Clean(m.self.Text)), "info kosong")
}

func (m *model) sheetProfile(s *sheet) {
	name, info := m.profile()
	number, _, _ := strings.Cut(m.Me, "@")
	if !m.wide() {
		s.back(m.leaveAbout)
	}
	s.photo(m.about.photo)
	ask := func(what string, limit int, old func() string, save func(string) error) func() tea.Cmd {
		return func() tea.Cmd {
			if m.self == nil { // belum termuat, jadi isi lamanya belum diketahui
				return m.loadSelf()
			}
			return m.askProfile(what, old(), limit, save)
		}
	}
	s.open("Profil", "kelihatan ke semua orang")
	s.field(m.glyph("\uf007", "»"), "Nama", name, ask("Nama", maxName, func() string { return m.self.Name }, m.SetName))
	s.field(m.glyph("\uf05a", "»"), "Info", info, ask("Info", maxInfo, func() string { return m.self.Text }, m.SetInfo))
	s.field(m.glyph("\uf095", "#"), "Nomor", "+"+number, nil)
	s.close()
	s.open("Foto", "")
	s.button(m.glyph("\uf030", "»"), "Ganti foto", accent2, m.pickPhoto)
	s.button(m.glyph("\uf1f8", "×"), "Hapus foto", red, func() tea.Cmd {
		m.confirm(m.rowY(), "Ya, hapus foto profil", "Foto profil dihapus", func() error { return m.SetPhoto("") })
		return nil
	})
	s.close()
}

func (m *model) pickPhoto() tea.Cmd {
	if m.picking {
		return nil
	}
	m.picking = true
	return func() tea.Msg {
		path, err := m.PickFile()
		return photoPickedMsg{path, err}
	}
}

func (m *model) photoPicked(r photoPickedMsg) {
	m.picking = false
	switch m.fail(r.err); {
	case r.path == "" || r.err != nil:
	case media.Kind(r.path) != "image":
		m.notice = "Itu bukan foto"
	default:
		m.confirm(m.sy(1), "Pasang "+book.Clean(filepath.Base(r.path)), "Foto profil diganti", func() error { return m.SetPhoto(r.path) })
	}
}

// askProfile membuka isian untuk nama atau info, lalu bertanya sekali lagi karena semua orang bisa melihatnya.
func (m *model) askProfile(what, old string, limit int, save func(string) error) tea.Cmd {
	return m.prompt(what+" baru:", old, func(s string) tea.Cmd {
		switch n := len([]rune(s)); {
		case s == old:
			m.closePrompt()
		case n > limit:
			m.notice = fmt.Sprintf("Terlalu panjang, maksimal %d karakter", limit)
		case s == "" && what == "Nama":
			m.notice = "Namanya tidak boleh kosong"
		default:
			label := "Kosongkan info"
			if s != "" {
				label = "Ganti " + map[string]string{"Nama": "nama", "Info": "info"}[what] + " jadi " + s
			}
			m.confirm(m.sy(1), label, what+" diganti", func() error { return save(s) })
		}
		return nil
	})
}
