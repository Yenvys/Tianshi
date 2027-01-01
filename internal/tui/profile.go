package tui

import (
	"cmp"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/Yenvys/tianshi/internal/book"
	"github.com/Yenvys/tianshi/internal/media"
	"github.com/Yenvys/tianshi/internal/store"
)

// Batas dari WhatsApp. Info/About baru mendukung durasi sementara (maks. 50 karakter).
const maxName, maxInfo = 25, 50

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
		return "Memuat…", "Memuat…"
	}
	return cmp.Or(oneLine(book.Clean(m.self.Name)), "Tanpa nama"), cmp.Or(oneLine(book.Clean(m.self.Text)), "Belum ada info")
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
	s.open("Profil", "Terlihat oleh semua orang")
	s.field(m.glyph("\uf007", "»"), "Nama", name, ask("Nama", maxName, func() string { return m.self.Name }, m.SetName))
	s.field(m.glyph("\uf05a", "»"), "Info", info, func() tea.Cmd {
		if m.self == nil {
			return m.loadSelf()
		}
		return m.askInfo(m.self.Text)
	})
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
		m.notice = "Format file bukan gambar"
	default:
		m.confirm(m.sy(1), "Pasang "+book.Clean(filepath.Base(r.path)), "Foto profil diperbarui", func() error { return m.SetPhoto(r.path) })
	}
}

// askProfile membuka isian untuk nama atau info, lalu bertanya sekali lagi karena semua orang bisa melihatnya.
func (m *model) askProfile(what, old string, limit int, save func(string) error) tea.Cmd {
	return m.prompt(what+" baru:", old, func(s string) tea.Cmd {
		switch n := len([]rune(s)); {
		case s == old:
			m.closePrompt()
		case n > limit:
			m.notice = fmt.Sprintf("Melebihi batas maksimal %d karakter", limit)
		case s == "" && what == "Nama":
			m.notice = "Nama tidak boleh kosong"
		default:
			label := "Ubah nama menjadi " + s
			m.confirm(m.sy(1), label, what+" diperbarui", func() error { return save(s) })
		}
		return nil
	})
}

var infoDurations = []struct {
	label string
	dur   time.Duration
}{
	{"1 jam", time.Hour},
	{"8 jam", 8 * time.Hour},
	{"1 hari", 24 * time.Hour},
	{"2 hari", 48 * time.Hour},
	{"1 minggu", 7 * 24 * time.Hour},
}

// askInfo membuka isian bio/about lalu meminta durasi sesuai format About baru WhatsApp.
func (m *model) askInfo(old string) tea.Cmd {
	return m.prompt("Info baru:", old, func(s string) tea.Cmd {
		switch {
		case s == old:
			m.closePrompt()
		case len([]rune(s)) > maxInfo:
			m.notice = fmt.Sprintf("Melebihi batas maksimal %d karakter", maxInfo)
		case s == "":
			m.confirm(m.sy(1), "Kosongkan info", "Info diperbarui", func() error { return m.SetInfo("", 0) })
		default:
			var items []item
			for _, opt := range infoDurations {
				d := opt.dur
				items = append(items, item{"Simpan · " + opt.label, func() tea.Cmd {
					m.closePrompt()
					return func() tea.Msg { return doneMsg{err: m.SetInfo(s, d), note: "Info diperbarui"} }
				}})
			}
			items = append(items, item{"Simpan · Kustom…", func() tea.Cmd {
				return m.prompt("Durasi (mis. 30m, 6 jam, 3 hari):", "", func(raw string) tea.Cmd {
					d, ok := parseInfoDur(raw)
					if !ok {
						m.notice = "Contoh: 30m, 6 jam, 3 hari, atau 1 minggu (maks. 30 hari)"
						return nil
					}
					m.closePrompt()
					return func() tea.Msg { return doneMsg{err: m.SetInfo(s, d), note: "Info diperbarui"} }
				})
			}})
			m.show(m.paneX()+2, m.sy(1), 2, append(items, item{label: "Batal"})...) // default: 1 hari
		}
		return nil
	})
}

func parseInfoDur(raw string) (time.Duration, bool) {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s == "" {
		return 0, false
	}
	unit := time.Hour
	switch {
	case strings.HasSuffix(s, "minggu"):
		s, unit = strings.TrimSuffix(s, "minggu"), 7*24*time.Hour
	case strings.HasSuffix(s, "hari"):
		s, unit = strings.TrimSuffix(s, "hari"), 24*time.Hour
	case strings.HasSuffix(s, "jam"):
		s, unit = strings.TrimSuffix(s, "jam"), time.Hour
	case strings.HasSuffix(s, "menit"):
		s, unit = strings.TrimSuffix(s, "menit"), time.Minute
	case strings.HasSuffix(s, "mnt"):
		s, unit = strings.TrimSuffix(s, "mnt"), time.Minute
	case strings.HasSuffix(s, "m"):
		s, unit = strings.TrimSuffix(s, "m"), time.Minute
	}
	n, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil || n < 1 {
		return 0, false
	}
	d := time.Duration(n) * unit
	if d > 30*24*time.Hour {
		return 0, false
	}
	return d, true
}
