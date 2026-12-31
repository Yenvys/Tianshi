package tui

import (
	"cmp"
	"fmt"
	"path/filepath"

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
	}
}

func (m *model) profileRows() []row {
	name, info := "memuat…", "memuat…"
	if m.self != nil {
		name = cmp.Or(oneLine(book.Clean(m.self.Name)), "belum ada")
		info = cmp.Or(oneLine(book.Clean(m.self.Text)), "kosong")
	}
	return []row{
		{id: rowPhoto, face: m.Me, name: "Foto profil", text: "ganti atau hapus"},
		{id: rowName, name: "Nama: " + name, text: "ganti nama profil"},
		{id: rowInfo, name: "Info: " + info, text: "ganti info profil"},
	}
}

func (m *model) photoMenu() tea.Cmd {
	m.show(m.paneX()+4, m.sy(1), 0, item{"Pilih foto…", m.pickPhoto}, item{"Hapus foto", func() tea.Cmd {
		m.confirm(m.sy(1), "Ya, hapus foto profil", "Foto profil dihapus", func() error { return m.SetPhoto("") })
		return nil
	}}, item{label: "Batal"})
	return nil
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
