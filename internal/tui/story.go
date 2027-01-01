package tui

import (
	"fmt"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/Yenvys/Tianshi/internal/store"
)

const tickEvery = 125 * time.Millisecond // jarak antar gambar ornamen, sekaligus hitungan waktu status

type tickMsg struct{}

// tick membangunkan layar terus-menerus, cuma selama ada yang bergerak dan jendelanya dilihat.
func (m *model) tick() tea.Cmd {
	if m.ticking || m.blurred || !m.playing() && !m.ornate() {
		return nil
	}
	m.ticking = true
	return m.after(tickEvery, func(time.Time) tea.Msg { return tickMsg{} })
}

// ornate: animasi ornamen jalan hanya di layar awal (welcome screen) supaya RAM dan CPU di dalam chat/profil ~0%.
func (m *model) ornate() bool {
	return !m.Lite && m.chat == "" && m.about == nil && !m.searching && m.wide() && m.compassW() > 0
}

// playing: status yang terbuka sedang berjalan sendiri.
func (m *model) playing() bool {
	return m.isStory() && len(m.msgs) > 0 && !m.paused && m.popup == nil && m.block == nil && m.focus == onChat && m.paneShown()
}

// story adalah nomor status yang sedang tampil, -1 kalau kosong.
func (m *model) story() int {
	if at := slices.IndexFunc(m.msgs, func(x store.Message) bool { return x.ID == m.sel }); at >= 0 {
		return at
	}
	return len(m.msgs) - 1
}

// length adalah lama satu status tampil.
func (m *model) length(x store.Message) time.Duration {
	if p := m.pics[x.ID]; p != nil && x.Kind == "video" && p.Secs > 0 && p.state != lost {
		return time.Duration(p.Secs) * time.Second
	}
	return 5*time.Second + time.Duration(len(x.Text)/20)*time.Second
}

// step memajukan status yang sedang tampil, dan pindah ke berikutnya kalau waktunya habis.
func (m *model) step() tea.Cmd {
	if m.blurred || !m.playing() {
		return nil
	}
	x := m.msgs[m.story()]
	p := m.pics[x.ID]
	if p != nil && p.auto() && (p.state == waiting || p.state == loading) {
		return nil // waktunya belum jalan sebelum gambarnya tampil
	}
	if p != nil && p.state != lost && (x.Kind == "video" || x.Kind == "audio") {
		if m.player == nil {
			return m.toggle(x)
		}
		if m.player.img != nil || x.Kind == "audio" {
			m.shown += tickEvery
		}
		return nil // pindahnya menunggu videonya habis, lihat played
	}
	if m.shown += tickEvery; m.shown < m.length(x) {
		return nil
	}
	return m.turnStory(1)
}

// turnStory pindah n status. Setelah yang terakhir lanjut ke orang berikutnya yang punya status baru.
func (m *model) turnStory(n int) tea.Cmd {
	m.stopPlayer()
	m.shown, m.paused = 0, false
	at := m.story() + n
	if at < len(m.msgs) {
		if at >= 0 {
			m.sel = m.msgs[at].ID
		}
		m.layout(anchor{})
		return nil
	}
	if m.canWrite() { // status sendiri: tetap di yang terakhir
		m.paused = true
		m.layout(anchor{})
		return nil
	}
	if m.online && m.folder == rowStatus { // tanpa koneksi tidak ada yang bisa ditandai, jadi akan berputar terus
		for _, r := range m.rows {
			if strings.HasPrefix(r.id, store.Story) && r.unread > 0 && r.id != m.chat {
				m.cur = r.id
				m.reveal()
				m.open(r.id)
				return nil
			}
		}
	}
	m.closeChat()
	return nil
}

func (m *model) pauseStory() {
	if m.paused = !m.paused; m.paused && m.player != nil { // video tidak bisa dijeda di tengah, jadi nanti diulang
		m.stopPlayer()
		m.shown = 0
	}
	m.layout(anchor{})
}

// startStory memilih status pertama yang belum dilihat. Status sendiri mulai dari yang terbaru.
func (m *model) startStory() {
	m.shown, m.paused = 0, false
	if n := len(m.msgs); n > 0 && !m.canWrite() {
		if at := n - m.unread(); at < n {
			m.sel = m.msgs[max(at, 0)].ID
		} else {
			m.sel = m.msgs[0].ID
		}
	}
	m.layout(anchor{})
}

// unseen: status yang tampil sekarang belum ditandai sudah dilihat.
func (m *model) unseen() bool {
	newer := 0
	for _, x := range m.msgs[m.story()+1:] {
		if !x.FromMe {
			newer++
		}
	}
	return m.unread() > newer
}

// Latar status teks, dipilih dari ID-nya supaya tidak berganti-ganti.
var storyColors = []string{"#3b2d6b", "#4d2a5e", "#24406b", "#1f4b4a", "#5a2f45", "#2d3a66"}

// layoutStory menyusun satu status sebesar layar: garis kemajuan, waktunya, isinya di tengah, lalu tulisannya.
func (m *model) layoutStory() {
	w, h := max(1, m.paneW()-2), m.bodyH()
	m.top, m.follow, m.lines = 0, true, m.lines[:0]
	at := m.story()
	for range h {
		m.lines = append(m.lines, line{msg: at})
	}
	center := func(y int, s string) {
		if y >= 0 && y < h {
			m.lines[y].pad = max(0, (w-ansi.StringWidth(s))/2)
			m.lines[y].text = strings.Repeat(" ", m.lines[y].pad) + s
			m.lines[y].end = ansi.StringWidth(m.lines[y].text)
		}
	}
	if at < 0 {
		center(h/2, faint.Render("Belum ada status. Tekan i untuk menulis"))
		return
	}
	x := m.msgs[at]
	m.sel = x.ID
	t := time.Unix(x.TS, 0)
	info := []string{ago(t), fmt.Sprintf("%d dari %d", at+1, len(m.msgs))}
	if s := marks(x); s != "" {
		info = append(info, s)
	}
	if x.Reactions != "" {
		info = append(info, tally(x.Reactions))
	}
	if m.paused {
		info = append(info, bold.Render("dijeda"))
	}
	if h > 1 {
		m.lines[1].text = ansi.Truncate(faint.Render(strings.Join(info, "  •  ")), w, "")
	}

	body := m.book.Text(x.Text, nil)
	wrap := func(width int) []string {
		if strings.TrimSpace(body) == "" {
			return nil
		}
		return strings.Split(ansi.Wrap(strings.ReplaceAll(body, "\t", "    "), max(1, width), ""), "\n")
	}
	if !opens(x.Kind) || x.Kind == "audio" || x.Revoked { // tulisan besar di atas warna
		if x.Kind != "text" {
			body = m.book.Body(x)
		}
		if x.Kind == "audio" {
			if p := m.picFor(x, 1, 1); p != nil {
				body = p.caption()
			}
		}
		sum := 0
		for _, c := range []byte(x.ID) {
			sum += int(c)
		}
		style := lipgloss.NewStyle().Background(lipgloss.Color(storyColors[sum%len(storyColors)])).Foreground(cBright).Bold(true)
		text := wrap(min(w-6, 60))
		room := h - 3
		text = text[:min(len(text), max(room, 0))]
		for y := range room {
			s := ""
			if i := y - (room-len(text))/2; i >= 0 && i < len(text) {
				s = text[i]
			}
			left := max(0, (w-ansi.StringWidth(s))/2)
			l := &m.lines[y+3]
			l.text, l.pad, l.end = style.Render(fit(strings.Repeat(" ", left)+s, w)), left, left+ansi.StringWidth(s)
		}
		return
	}

	text := wrap(w - 4)
	if n := max(0, min(3, h-8)); len(text) > n {
		text = text[:n]
	}
	room := h - 4 - len(text)
	p := m.picFor(x, w, max(room, 1))
	if note := p.caption(); note != "" && m.player == nil {
		text = append([]string{faint.Render(note)}, text...)
	}
	for i, s := range text {
		center(h-len(text)+i, s)
	}
	show := p
	if m.player != nil && m.player.id == x.ID {
		show = m.player.pic
	}
	for y := range show.rows {
		if row := 3 + max(0, (room-show.rows)/2) + y; row < h-len(text) {
			m.lines[row].pic, m.lines[row].row, m.lines[row].pad = show, y, max(0, (w-show.cols)/2)
		}
	}
}

// progress adalah garis di atas status: satu ruas untuk tiap status, yang sudah lewat terisi penuh.
func (m *model) progress(w int) string {
	n, at := len(m.msgs), m.story()
	if n == 0 || w < n*2 {
		return ""
	}
	done := min(1, float64(m.shown)/float64(m.length(m.msgs[at])))
	s := ""
	for i := range n {
		size := (w*(i+1))/n - (w*i)/n - 1
		full := 0
		if i < at {
			full = size
		} else if i == at {
			full = int(float64(size) * done)
		}
		s += mine.Render(strings.Repeat("━", full)) + edgeS.Render(strings.Repeat("━", size-full)) + " "
	}
	return s
}

// ago: status cuma bertahan sehari, jadi cukup menit atau jam.
func ago(t time.Time) string {
	switch d := time.Since(t); {
	case d < time.Minute:
		return "Baru saja"
	case d < time.Hour:
		return fmt.Sprintf("%d menit lalu", int(d.Minutes()))
	default:
		return fmt.Sprintf("%d jam lalu", int(d.Hours()))
	}
}
