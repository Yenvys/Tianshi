package tui

import (
	"fmt"
	"image/color"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/Yenvys/tianshi/internal/book"
	"github.com/Yenvys/tianshi/internal/store"
)

const maxSheet = 76 // lebih lebar dari ini, isi dan nilainya terlalu berjauhan

// entry adalah satu baris di halaman yang menutupi isi chat.
type entry struct {
	text  string // sudah berwarna
	boxed bool
	id    int // baris dengan nomor yang sama dipilih bersama. 0 berarti cuma keterangan
	run   func() tea.Cmd
	who   *store.Member // nil kalau bukan anggota
	face  string        // foto profil yang dipasang di baris ini dan di bawahnya
	pic   *pic          // baris ini potongan ke-row dari foto besar
	row   int
}

// sheet menyusun satu halaman dari beberapa kotak, seperti halaman info dan setelan di HP.
type sheet struct {
	rows []entry
	w    int
	ids  int
	airy bool // layarnya cukup tinggi untuk memberi jarak antar isian
}

func (m *model) sheetW() int { return max(1, min(m.paneW()-2, maxSheet)) }

func (m *model) sheetX() int { return (m.paneW() - m.sheetW()) / 2 }

func (s *sheet) inner() int { return max(1, s.w-4) }

func (s *sheet) center(text string) {
	text = ansi.Truncate(text, s.w, "…")
	s.rows = append(s.rows, entry{text: strings.Repeat(" ", (s.w-ansi.StringWidth(text))/2) + text})
}

func (s *sheet) back(run func() tea.Cmd) {
	s.ids++
	s.rows = append(s.rows, entry{text: " " + accent2.Render("← Kembali") + " ", id: s.ids, run: run})
}

func (s *sheet) photo(p *pic) {
	if p != nil {
		for y := range p.rows {
			s.rows = append(s.rows, entry{pic: p, row: y})
		}
		s.rows = append(s.rows, entry{})
	}
}

// open memulai satu kotak dengan kapital tiang di kedua sisinya. note ditulis di ujung kanan judulnya.
func (s *sheet) open(title, note string) {
	if note != "" {
		note = " " + note + " "
	}
	title = ansi.Truncate(title, max(0, s.w-10-ansi.StringWidth(note)), "…")
	line := strings.Repeat("─", max(0, s.w-10-ansi.StringWidth(title+note)))
	s.rows = append(s.rows, entry{}, entry{text: accent2.Render("╭┬") + edgeS.Render("─ ") + accent2.Render("✦ ") + bold.Render(title) + edgeS.Render(" "+line) + faint.Render(note) + edgeS.Render("─") + accent2.Render("┬╮")})
}

func (s *sheet) close() {
	inner := max(0, s.w-2)
	if inner >= 16 {
		left := (inner - 5) / 2
		s.rows = append(s.rows, entry{text: accent2.Render("╰┴") + edgeS.Render("─") + accent2.Render("✦") + edgeS.Render(strings.Repeat("─", max(0, left-2))) + accent.Render("╴") + accent2.Render("✦") + accent.Render("╶") + edgeS.Render(strings.Repeat("─", max(0, inner-left-7))) + accent2.Render("✦") + edgeS.Render("─") + accent2.Render("┴╯")})
		return
	}
	s.rows = append(s.rows, entry{text: accent2.Render("╰") + edgeS.Render(strings.Repeat("─", inner)) + accent2.Render("╯")})
}

func (s *sheet) boxed(text string) entry {
	return entry{text: " " + fit(text, s.inner()) + " ", boxed: true}
}

// note menulis keterangan di dalam kotak. Isinya bisa dari orang lain, jadi dibersihkan dulu.
func (s *sheet) note(text string, style lipgloss.Style) {
	text = strings.ReplaceAll(strings.TrimSpace(book.Clean(text)), "\t", "    ")
	for _, l := range strings.Split(ansi.Wrap(text, s.inner(), ""), "\n") {
		s.rows = append(s.rows, s.boxed(style.Render(l)))
	}
}

// space memberi jarak ke isian sebelumnya di kotak yang sama.
func (s *sheet) space() {
	if s.airy && s.rows[len(s.rows)-1].boxed {
		s.rows = append(s.rows, s.boxed(""))
	}
}

// choice adalah satu pilihan di dalam kotak, satu baris atau lebih.
func (s *sheet) choice(run func() tea.Cmd, lines ...string) *entry {
	if s.ids++; len(lines) > 1 {
		s.space()
	}
	at := len(s.rows)
	for _, l := range lines {
		e := s.boxed(l)
		e.id, e.run = s.ids, run
		s.rows = append(s.rows, e)
	}
	return &s.rows[at]
}

// spread menaruh right di ujung kanan.
func spread(left, right string, w int) string {
	return fit(left, max(0, w-ansi.StringWidth(right))) + right
}

// field adalah nama satu isian dengan nilainya di bawahnya.
func (s *sheet) field(icon, name, value string, run func() tea.Cmd) {
	mark := ""
	if run != nil {
		mark = accent2.Render("›")
	}
	top, bottom := accent2.Render(fit(icon, 4))+faint.Render(name), "    "+value
	if run == nil {
		s.space()
		s.rows = append(s.rows, s.boxed(top), s.boxed(bottom))
		return
	}
	s.choice(run, spread(top, mark, s.inner()), bottom)
}

func (s *sheet) button(icon, label string, style lipgloss.Style, run func() tea.Cmd) {
	s.choice(run, style.Render(fit(icon, 4)+label))
}

// toggleRow adalah setelan nyala atau mati, dengan keterangannya di bawahnya.
func (m *model) toggleRow(s *sheet, label, note string, on bool, run func() tea.Cmd) {
	name := lipgloss.NewStyle().Foreground(cBright)
	lines := []string{spread(name.Render(label), m.knob(on), s.inner())}
	for _, l := range strings.Split(ansi.Wrap(note, max(1, s.inner()-10), ""), "\n") {
		lines = append(lines, faint.Render(l))
	}
	s.choice(run, lines...)
}

// knob adalah sakelar: bulatannya di kanan kalau nyala.
func (m *model) knob(on bool) string {
	if on {
		return m.pill("  ●", cBadge, cBright)
	}
	return m.pill("●  ", cTile, cDim)
}

// pill adalah tulisan di atas warna dengan ujung bulat. Bulatnya dari Nerd Font, yang tidak ada di terminal VS Code.
func (m *model) pill(s string, back, text color.Color) string {
	body := lipgloss.NewStyle().Background(back).Foreground(text).Bold(true)
	if m.vscode {
		return body.Render(" " + s + " ")
	}
	end := lipgloss.NewStyle().Foreground(back)
	return end.Render("\ue0b6") + body.Render(s) + end.Render("\ue0b4")
}

func (m *model) radio(s *sheet, label, note string, on bool, run func() tea.Cmd) {
	mark, style := faint.Render("○ "), lipgloss.NewStyle()
	if on {
		mark, style = mine.Render("● "), lipgloss.NewStyle().Foreground(cBright)
	}
	s.choice(run, spread(mark+style.Render(label), faint.Render(note), s.inner()))
}

// --- keyboard dan mouse, sama untuk semua halaman

func (m *model) viewAbout(out []string) {
	a, w, sx, sw := m.about, m.paneW(), m.sheetX(), m.sheetW()
	out[0] = m.title()
	indent := strings.Repeat(" ", sx)
	var wall []string
	if !m.Lite && w >= 30 && len(out) >= 8 {
		wall = wallpaper(w, len(out)-1)
	}
	wrapWall := func(row string, y, keepL, keepR int) string {
		if y-1 >= len(wall) {
			return row
		}
		bg := wall[y-1]
		keepL = max(0, keepL)
		keepR = min(w, keepR)
		if keepR <= keepL {
			return bg
		}
		if len(m.aboutMemo) < y {
			grown := make([]rowMemo, y)
			copy(grown, m.aboutMemo)
			m.aboutMemo = grown
		}
		memo := &m.aboutMemo[y-1]
		if memo.src == row && memo.bg == bg && memo.l == keepL && memo.r == keepR {
			return memo.out
		}
		out := ansi.Cut(bg, 0, keepL) + ansi.Cut(fit(row, w), keepL, keepR) + ansi.Cut(bg, keepR, w)
		*memo = rowMemo{src: row, bg: bg, l: keepL, r: keepR, out: out}
		return out
	}
	for y := 1; y < len(out); y++ {
		if a.top+y-1 >= len(a.rows) {
			if y-1 < len(wall) {
				out[y] = wall[y-1]
			}
			continue
		}
		r := a.rows[a.top+y-1]
		if p := r.pic; p != nil {
			if r.row < len(p.text) {
				pad := (w - p.cols) / 2
				row := strings.Repeat(" ", max(0, pad)) + p.text[r.row]
				out[y] = wrapWall(row, y, pad-2, pad+p.cols+2)
			} else if y-1 < len(wall) {
				out[y] = wall[y-1]
			}
			continue
		}
		s := r.text
		if r.id > 0 && r.id == a.rows[a.at].id && m.focus == onAbout {
			s = onto(shadeBack, accent2.Render("▌")+ansi.Cut(s, 1, w))
		}
		if r.boxed {
			bar := pillar(a.top+y-1, len(a.rows), "│")
			s = bar + s + bar
		}
		row := indent + s
		if strings.TrimSpace(ansi.Strip(s)) == "" {
			if y-1 < len(wall) {
				out[y] = wall[y-1]
			}
			continue
		}
		if r.boxed || strings.Contains(s, "╭") || strings.Contains(s, "╰") {
			out[y] = wrapWall(row, y, sx-1, sx+sw+1)
			continue
		}
		txt := strings.TrimSpace(ansi.Strip(s))
		tw := ansi.StringWidth(txt)
		lead := sx + (ansi.StringWidth(ansi.Strip(s)) - tw)
		if strings.Contains(ansi.Strip(s), "←") {
			out[y] = wrapWall(row, y, sx-1, sx+ansi.StringWidth(ansi.Strip(s))+1)
		} else {
			out[y] = wrapWall(row, y, lead-2, lead+tw+2)
		}
	}
}

// settleAbout dipanggil setelah barisnya disusun ulang. Yang tersorot tetap pilihan ke-id.
func (m *model) settleAbout(id int) {
	a := m.about
	a.at = -1
	for i, r := range a.rows {
		if r.id > 0 && (a.at < 0 || r.id == id && a.rows[a.at].id != id) {
			a.at = i
		}
	}
	a.at = max(a.at, 0)
	m.scrollAbout(0)
}

// rowY adalah baris layar tepat di bawah yang disorot.
func (m *model) rowY() int { return m.sy(m.about.at - m.about.top + 2) }

// stepAbout pindah ke pilihan berikutnya searah n. Yang masih jauh didekati dulu, supaya tulisan panjang di antaranya terbaca.
func (m *model) stepAbout(n int) {
	a, h := m.about, m.h-2
	at := a.at
	for at += n; at >= 0 && at < len(a.rows) && (a.rows[at].id == 0 || a.rows[at].id == a.rows[a.at].id); at += n {
	}
	if at < 0 || at >= len(a.rows) {
		m.scrollAbout(3 * n)
		return
	}
	first, last := a.span(a.rows[at].id)
	if first < a.top-4 || last >= a.top+h+4 {
		m.scrollAbout(3 * n)
		return
	}
	a.at = first
	a.top = follow(follow(a.top, last, h, len(a.rows)), first, h, len(a.rows))
}

func (a *about) span(id int) (first, last int) {
	first = -1
	for i, r := range a.rows {
		if r.id == id {
			if last = i; first < 0 {
				first = i
			}
		}
	}
	return first, last
}

func (m *model) scrollAbout(n int) {
	m.about.top = max(0, min(m.about.top+n, len(m.about.rows)-(m.h-2)))
}

// pageAbout menggulir satu layar, lalu menyorot pilihan pertama atau terakhir yang kelihatan.
func (m *model) pageAbout(n int) {
	a, h := m.about, m.h-2
	m.scrollAbout(n * h)
	for i := range h {
		at := a.top + i
		if n > 0 {
			at = a.top + h - 1 - i
		}
		if at >= 0 && at < len(a.rows) && a.rows[at].id > 0 {
			a.at, _ = a.span(a.rows[at].id)
			return
		}
	}
}

func (m *model) aboutKey(s string) tea.Cmd {
	switch s {
	case "esc":
		return m.leaveAbout()
	case "enter", "space":
		return m.runAbout()
	case "m":
		m.memberMenu()
	case "pgup":
		m.pageAbout(-1)
	case "pgdown":
		m.pageAbout(1)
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
	a := m.about
	at := a.top + y
	if at >= len(a.rows) {
		return nil
	}
	m.closePrompt()
	if m.focus = onAbout; a.rows[at].id == 0 {
		return nil
	}
	a.at, _ = a.span(a.rows[at].id)
	switch b {
	case tea.MouseLeft:
		return m.runAbout()
	case tea.MouseRight:
		m.memberMenu()
	}
	return nil
}

func people(n int) string { return fmt.Sprintf("%d orang", n) }
