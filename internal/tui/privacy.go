package tui

import (
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/Yenvys/tianshi/internal/store"
)

type audienceMsg struct {
	who store.Audience
	err error
}

const audienceSaved = "Privasi status disimpan"

func (m *model) loadAudience() tea.Cmd {
	return func() tea.Msg {
		who, err := m.Audience()
		return audienceMsg{who, err}
	}
}

func (m *model) gotAudience(r audienceMsg) {
	if m.fail(r.err); r.err == nil {
		m.audience = &r.who
		m.layoutAbout()
	}
}

func (m *model) sheetPrivacy(s *sheet) {
	if !m.wide() || m.folder != rowSetelan {
		s.back(m.leaveAbout)
	}
	s.open("Pesan", "")
	m.toggleRow(s, "Centang biru", "Tampilkan saat pesan telah dibaca", m.Receipts, func() tea.Cmd {
		m.flip(&m.Receipts, m.SetReceipts)
		return nil
	})
	s.close()
	s.open("Status orang lain", "")
	m.toggleRow(s, "Lihat status diam-diam", "Sembunyikan nama Anda dari daftar pelihat status", !m.Seen, func() tea.Cmd {
		m.flip(&m.Seen, m.SetSeen)
		return nil
	})
	s.close()

	s.open("Pemirsa status saya", "")
	if m.audience == nil {
		s.note("Mengambil dari WhatsApp…", faint)
		s.close()
		return
	}
	now := m.audience
	count := func(mode string) string {
		if now.Mode != mode {
			return "›"
		}
		return people(len(now.List)) + "  ›"
	}
	m.radio(s, "Semua kontak", "", now.Mode == store.AudienceAll, func() tea.Cmd {
		if now.Mode != store.AudienceAll {
			m.confirm(m.rowY(), "Ya, bagikan ke semua kontak", audienceSaved, func() error { return m.SetAudience(store.Audience{Mode: store.AudienceAll}) })
		}
		return nil
	})
	for _, mode := range []string{store.AudienceExcept, store.AudienceOnly} {
		m.radio(s, audienceNames[mode], count(mode), now.Mode == mode, func() tea.Cmd { m.choosePeople(mode); return nil })
	}
	s.close()
}

var audienceNames = map[string]string{store.AudienceExcept: "Semua kontak kecuali…", store.AudienceOnly: "Hanya kontak tertentu…"}

// flip membalik satu setelan, kecuali kalau gagal disimpan.
func (m *model) flip(on *bool, save func(bool) error) {
	if err := save(!*on); err != nil {
		m.fail(err)
		return
	}
	*on = !*on
	m.buildRows()
	m.layoutAbout()
}

// --- memilih orang

func (m *model) choosePeople(mode string) {
	picked := map[string]bool{}
	if m.audience.Mode == mode {
		for _, jid := range m.audience.List {
			picked[jid] = true
		}
	}
	m.about = &about{page: rowPilih, mode: mode, picked: picked}
	m.layoutAbout()
}

func (m *model) sheetPeople(s *sheet) {
	a := m.about
	s.back(m.leaveAbout)
	s.center(bold.Render(audienceNames[a.mode]))
	var list []string
	people := m.contacts()
	for jid, on := range a.picked { // yang sudah dipilih dari HP bisa saja bukan kontak yang tersimpan di sini
		if on {
			list = append(list, jid)
			if !slices.ContainsFunc(people, func(r row) bool { return r.id == jid }) {
				people = append(people, row{id: jid, name: m.book.Name(jid)})
			}
		}
	}
	slices.Sort(list)
	s.open(fmt.Sprintf("%d dipilih", len(list)), "")
	s.button(m.glyph("\uf00c", "»"), "Simpan", accent2, func() tea.Cmd {
		if len(list) == 0 {
			m.notice = "Pilih minimal satu orang"
			return nil
		}
		m.notice = "Menyimpan…"
		return func() tea.Msg {
			return doneMsg{err: m.SetAudience(store.Audience{Mode: a.mode, List: list}), note: audienceSaved}
		}
	})
	find := "Cari kontak"
	if a.filter != "" {
		find = "Cari kontak: " + a.filter
	}
	s.button(m.glyph("\uf002", "/"), find, accent2, m.askFilter)
	s.close()
	s.open("Kontak", "")
	n := 0
	for _, r := range people {
		if r.id == m.Me || !strings.Contains(strings.ToLower(r.name+" "+r.text), strings.ToLower(a.filter)) {
			continue
		}
		n++
		m.radio(s, r.name, r.text, a.picked[r.id], func() tea.Cmd {
			a.picked[r.id] = !a.picked[r.id]
			m.layoutAbout()
			return nil
		})
	}
	if n == 0 {
		s.note("Tidak ada hasil yang cocok", faint)
	}
	s.close()
}

func (m *model) askFilter() tea.Cmd {
	return m.prompt("Cari kontak:", m.about.filter, func(q string) tea.Cmd {
		m.about.filter = q
		m.closePrompt()
		m.layoutAbout()
		return nil
	})
}
