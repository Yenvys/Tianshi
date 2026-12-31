package tui

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"whatsli/internal/book"
	"whatsli/internal/store"
)

const listW = 30 // lebar daftar chat, garis pemisahnya satu kolom lagi

// Cuma warna bawaan terminal, jadi ikut tema yang dipakai.
var (
	faint   = lipgloss.NewStyle().Faint(true)
	bold    = lipgloss.NewStyle().Bold(true)
	reverse = lipgloss.NewStyle().Reverse(true)
	red     = lipgloss.NewStyle().Foreground(lipgloss.Color("1"))
	green   = lipgloss.NewStyle().Foreground(lipgloss.Color("2"))
	blue    = lipgloss.NewStyle().Foreground(lipgloss.Color("4"))
	yellow  = lipgloss.NewStyle().Foreground(lipgloss.Color("3"))
	cyan    = lipgloss.NewStyle().Foreground(lipgloss.Color("6"))
)

type line struct {
	msg  int // indeks di msgs, -1 untuk garis tanggal
	pad  int // lebar indentasi di baris lanjutan
	text string
	pic  bool // tempat gambar, lihat media.go
}

func (m *model) wide() bool { return m.w >= 80 }

func (m *model) paneX() int {
	if m.wide() {
		return listW + 1
	}
	return 0
}

func (m *model) paneW() int { return m.w - m.paneX() }

// paneShown: isi chat sedang kelihatan di layar.
func (m *model) paneShown() bool {
	return m.chat != "" && !m.searching && m.about == nil && (m.wide() || m.focus != onList) && m.bodyH() > 0
}

// bodyH adalah tinggi isi chat: layar dikurangi judul, garis, kotak tulis, dan baris status.
func (m *model) bodyH() int {
	h := m.h - 3 - m.input.Height()
	if m.reply.ID != "" || m.editing.ID != "" {
		h--
	}
	if m.attach != nil {
		h--
	}
	return max(0, h)
}

// anchor mencatat pesan di baris ke-at dan letaknya di layar, supaya posisinya bisa dikembalikan setelah isi berubah.
type anchor struct {
	id       string
	off, row int
}

func (m *model) anchor(at int) anchor {
	for i := max(at, 0); i < len(m.lines); i++ {
		if n := m.lines[i].msg; n >= 0 {
			first, _ := m.span(n)
			return anchor{m.msgs[n].ID, i - first, i - m.top}
		}
	}
	return anchor{}
}

// layout menyusun ulang baris dari msgs lalu mengembalikan posisi baca ke a.
func (m *model) layout(a anchor) {
	m.lines, m.block = m.lines[:0], nil
	w := max(1, m.paneW()-2)
	if p := m.player; p != nil && !slices.ContainsFunc(m.msgs, func(x store.Message) bool { return x.ID == p.id && !x.Revoked }) {
		m.stopPlayer() // pesannya sudah hilang atau jauh di luar layar
	}
	day := ""
	for i, x := range m.msgs {
		t := time.Unix(x.TS, 0)
		if d := date(t); d != day {
			day = d
			m.lines = append(m.lines, line{msg: -1, text: faint.Render(ansi.Truncate("── "+d+" ──", w, ""))})
		}
		if x.ID == a.id {
			m.top = len(m.lines) + a.off - a.row
		}
		for _, l := range m.render(x, t, w) {
			l.msg = i
			m.lines = append(m.lines, l)
		}
	}
	m.settle()
}

func (m *model) render(x store.Message, t time.Time, w int) []line {
	who := ansi.Truncate(m.book.Sender(x), 16, "…")
	pad := ansi.StringWidth(who) + 8
	color := cyan
	if x.FromMe {
		color = green
	}
	head := faint.Render(t.Format("15:04")) + " " + color.Render(who) + "  "
	var out []line
	if w-pad < 12 { // terlalu sempit, nama di baris sendiri
		out, head, pad = append(out, line{text: ansi.Truncate(head, w, "")}), "", 0
	}
	limit := w - pad
	var body []string
	if x.QuotedID != "" {
		body = append(body, faint.Render(ansi.Truncate("┃ "+m.quoted(x), limit, "…")))
	}
	text := strings.ReplaceAll(book.Body(x), "\t", "    ")
	if x.Revoked {
		body = append(body, faint.Render(ansi.Truncate(text, limit, "…")))
	} else {
		body = append(body, strings.Split(ansi.Wrap(text, limit, ""), "\n")...)
	}
	if s := marks(x); s != "" {
		if last := len(body) - 1; ansi.StringWidth(body[last])+1+ansi.StringWidth(s) <= limit {
			body[last] += " " + s
		} else {
			body = append(body, ansi.Truncate(s, limit, ""))
		}
	}
	if x.Reactions != "" {
		body = append(body, ansi.Truncate(tally(x.Reactions), limit, "…"))
	}
	for i, s := range body {
		if i == 0 && head != "" {
			out = append(out, line{text: head + s})
		} else {
			out = append(out, line{pad: pad, text: strings.Repeat(" ", pad) + s})
		}
	}
	if m.player != nil && m.player.id == x.ID {
		out = append(out, m.player.slot()...)
	}
	return out
}

func (m *model) quoted(x store.Message) string {
	for _, q := range m.msgs {
		if q.ID == x.QuotedID {
			return m.book.Sender(q) + ": " + oneLine(book.Body(q))
		}
	}
	if q, ok, err := m.DB.Get(x.Chat, x.QuotedID); ok && err == nil {
		return m.book.Sender(q) + ": " + oneLine(book.Body(q))
	}
	return "pesan yang tidak tersimpan"
}

// marks adalah tanda di ujung pesan: bintang, sematan, lalu centang.
func marks(x store.Message) string {
	var out []string
	if x.Starred {
		out = append(out, yellow.Render("★"))
	}
	if x.PinnedUntil > time.Now().Unix() {
		out = append(out, faint.Render("[disematkan]"))
	}
	if s := tick(x); s != "" {
		out = append(out, s)
	}
	return strings.Join(out, " ")
}

// tally menggabungkan reaksi yang sama: "👍 👍 😂" jadi "👍 2  😂".
func tally(s string) string {
	count, order := map[string]int{}, []string{}
	for _, e := range strings.Fields(book.Clean(s)) {
		if count[e]++; count[e] == 1 {
			order = append(order, e)
		}
	}
	for i, e := range order {
		if count[e] > 1 {
			order[i] = fmt.Sprint(e, " ", count[e])
		}
	}
	return strings.Join(order, "  ")
}

func tick(x store.Message) string {
	if !x.FromMe || x.Revoked {
		return ""
	}
	switch x.Status {
	case store.StatusFailed:
		return red.Render("gagal terkirim")
	case store.StatusPending:
		return faint.Render("…")
	case store.StatusSent:
		return faint.Render("✓")
	case store.StatusDelivered:
		return faint.Render("✓✓")
	case store.StatusRead:
		return blue.Render("✓✓")
	}
	return ""
}

func (m *model) info(x store.Message) []string {
	stamp := func(ts int64) string {
		t := time.Unix(ts, 0)
		return date(t) + " " + t.Format("15:04:05")
	}
	out := []string{"Dari    " + m.person(x.Sender), "Waktu   " + stamp(x.TS)}
	if x.FromMe {
		status := map[int]string{
			store.StatusFailed: "gagal terkirim", store.StatusPending: "sedang dikirim", store.StatusSent: "terkirim",
			store.StatusDelivered: "sampai", store.StatusRead: "dibaca",
		}[x.Status]
		if status != "" {
			out = append(out, "Status  "+status)
		}
	}
	if x.EditedTS > 0 {
		out = append(out, "Diedit  "+stamp(x.EditedTS))
	}
	if x.ExpiresTS > 0 {
		out = append(out, "Hilang  "+stamp(x.ExpiresTS))
	}
	out = append(out, "ID      "+oneLine(book.Clean(x.ID)))
	reactions, _ := m.DB.Reactions(x.Chat, x.ID)
	for _, r := range reactions {
		out = append(out, oneLine(book.Clean(r.Emoji))+" "+m.book.Name(r.Sender))
	}
	return out
}

// --- layar

func (m *model) View() tea.View {
	v := tea.NewView("")
	v.AltScreen, v.ReportFocus, v.MouseMode, v.WindowTitle = true, true, tea.MouseModeCellMotion, "whatsli"
	unread := 0
	for _, c := range m.book.Chats {
		unread += c.Unread
	}
	if unread > 0 { // kelihatan di judul tab walau sedang di jendela lain
		v.WindowTitle = fmt.Sprintf("(%d) whatsli", unread)
	}
	if m.w <= 0 || m.h <= 0 {
		return v
	}
	var lines []string
	switch {
	case m.wide():
		left, right := m.viewList(listW), m.viewPane()
		for i := range left {
			lines = append(lines, fit(left[i], listW)+faint.Render("│")+right[i])
		}
	case m.focus == onList:
		lines = m.viewList(m.w)
	default:
		lines = m.viewPane()
	}
	lines = append(lines, m.viewStatus())
	if m.popup != nil {
		m.popup.draw(lines, m.w)
	}
	for i := range lines {
		lines[i] = ansi.Truncate(lines[i], m.w, "")
	}
	v.Content = strings.Join(lines, "\n")
	v.Cursor = m.cursor()
	v.Images = m.pictures()
	return v
}

func (m *model) cursor() *tea.Cursor {
	var c *tea.Cursor
	switch {
	case m.popup != nil:
		return nil
	case m.focus == onInput:
		if c = m.input.Cursor(); c != nil {
			c.X += m.paneX() + 2
			c.Y += m.h - 1 - m.input.Height()
		}
	case m.focus == onQuery:
		if c = m.query.Cursor(); c != nil {
			c.X += m.paneX() + ansi.StringWidth(m.queryLabel()) + 1
		}
	}
	if c == nil || c.X >= m.w || c.Y < 0 {
		return nil
	}
	return c
}

func (m *model) viewList(w int) []string {
	out := make([]string, m.h-1)
	title := map[string]string{"": "Chat", rowArsip: "Arsip", rowStatus: "Status"}[m.folder]
	if len(out) > 0 {
		out[0] = " " + bold.Render(title)
	}
	for y := 1; y < len(out) && m.listTop+y-1 < len(m.rows); y++ {
		r := m.rows[m.listTop+y-1]
		right, count := r.when, ""
		if r.pinned {
			right = "^ " + right
		}
		if r.unread > 0 {
			count = fmt.Sprintf(" (%d)", r.unread)
		}
		room := max(0, w-3-ansi.StringWidth(right))
		name := ansi.Truncate(r.name, max(0, room-len(count)), "…")
		right = strings.Repeat(" ", max(0, room-len(count)-ansi.StringWidth(name))) + " " + right + " "
		s := " " + name + count + right
		switch {
		case r.id == m.cur && m.focus == onList:
			s = reverse.Render(s)
		case r.unread > 0:
			s = bold.Render(" "+name) + green.Bold(true).Render(count) + right
		case r.id == m.chat:
			s = bold.Render(s)
		}
		out[y] = s
	}
	return out
}

func (m *model) viewPane() []string {
	out := make([]string, m.h-1)
	w := m.paneW()
	put := func(y int, s string) {
		if y >= 0 && y < len(out) {
			out[y] = s
		}
	}
	switch {
	case m.searching:
		m.query.SetWidth(max(1, w-7))
		put(0, bold.Render("Cari:")+" "+m.query.View())
		put(2, "  "+book.Clean(m.noHits))
		for y := 1; y < len(out) && m.hitTop+y-1 < len(m.hits); y++ {
			s := " " + fit(m.hitLine(m.hits[m.hitTop+y-1]), w-2) + " "
			if m.hitTop+y-1 == m.hit && m.focus == onHits {
				s = reverse.Render(s)
			}
			out[y] = s
		}
		return out
	case m.chat == "":
		put(1, faint.Render("  Pilih chat di sebelah kiri"))
		return out
	case m.about != nil && len(out) > 0:
		m.viewAbout(out)
		return out
	}

	put(0, " "+bold.Render(m.book.Name(m.chat)))
	h := m.bodyH()
	for y := range h {
		if at := m.top + y; at < len(m.lines) {
			l, mark := m.lines[at], " "
			if l.msg >= 0 && m.msgs[l.msg].ID == m.sel {
				mark = cyan.Render("▌")
			}
			if m.selecting() {
				if from, to := m.cols(at); to > from {
					l.text = ansi.Cut(l.text, 0, from) + reverse.Render(ansi.Strip(ansi.Cut(l.text, from, to))) + ansi.Cut(l.text, to, w)
				}
			}
			put(y+1, mark+l.text)
		}
	}
	rule := ""
	if !m.follow {
		rule = "── G: ke pesan terbaru "
		if n := m.unread(); n > 0 {
			rule = fmt.Sprintf("── %d belum dibaca, G: ke pesan terbaru ", n)
		}
	}
	button := ""
	if m.hasButton() {
		button = cyan.Render(fileButton) + faint.Render("─")
	}
	room := w - ansi.StringWidth(button)
	rule = ansi.Truncate(rule, room, "")
	put(h+1, faint.Render(rule+strings.Repeat("─", max(0, room-ansi.StringWidth(rule))))+button)
	y := h + 2
	if m.reply.ID != "" {
		put(y, cyan.Render(ansi.Truncate(" Balas "+m.book.Sender(m.reply)+": "+oneLine(book.Body(m.reply)), w, "…")))
		y++
	} else if m.editing.ID != "" {
		put(y, cyan.Render(ansi.Truncate(" Edit: "+oneLine(m.editing.Text), w, "…")))
		y++
	}
	if a := m.attach; a != nil {
		name := book.Clean(filepath.Base(a.path))
		put(y, cyan.Render(ansi.Truncate(" Kirim ke "+m.book.Name(m.chat)+": "+name+" ("+a.size+")", w, "…")))
		y++
	}
	for i, s := range strings.Split(m.input.View(), "\n") {
		mark := "  "
		if i == 0 && m.focus == onInput {
			mark = green.Render(">") + " "
		}
		put(y+i, mark+s)
	}
	return out
}

func (m *model) hitLine(x store.Message) string {
	name := m.book.Name(x.Chat)
	if who := m.book.Sender(x); who != name {
		name += " · " + who
	}
	return fmt.Sprintf("%-6s  %s: %s", short(x.TS), name, oneLine(book.Body(x)))
}

func (m *model) viewStatus() string {
	state := red.Render("○ menyambung")
	if m.online {
		state = green.Render("● tersambung")
	}
	if n := len(m.outbox); n > 0 {
		state += fmt.Sprintf("  mengirim %d pesan", n)
	}
	help := faint.Render(map[focus]string{
		onList:  "j/k gerak  Enter buka  / cari  q keluar",
		onChat:  "i tulis  f file  j/k pilih  m menu  d detail  PgUp/PgDn gulir  / cari  Esc daftar  q keluar",
		onInput: "Enter kirim  Shift+Enter baris baru  Ctrl+O file  Esc selesai",
		onQuery: "Enter cari  Esc batal",
		onHits:  "j/k pilih  Enter buka  / cari lagi  Esc tutup",
		onAbout: "j/k pilih  Enter buka  m menu  Esc tutup",
	}[m.focus])
	if m.focus == onQuery && m.about != nil {
		help = faint.Render("Enter lanjut  Esc batal")
	}
	if m.forward.ID != "" {
		help = bold.Render("Pilih tujuan  Enter teruskan  Esc batal")
	}
	if m.notice != "" {
		help = bold.Render(m.notice)
	}
	return " " + state + "  " + help
}

func (p *popup) width() int {
	w := 0
	for _, s := range p.items {
		w = max(w, ansi.StringWidth(s.label))
	}
	return w + 4
}

// draw menimpa popup di atas lines.
func (p *popup) draw(lines []string, w int) {
	inner := min(p.width(), w) - 4
	if inner < 1 {
		return
	}
	bar := strings.Repeat("─", inner+2)
	box := []string{"┌" + bar + "┐"}
	for i, it := range p.items {
		s := " " + fit(it.label, inner) + " "
		if p.menu && i == p.at {
			s = reverse.Render(s)
		}
		box = append(box, "│"+s+"│")
	}
	box = append(box, "└"+bar+"┘")
	for i, s := range box {
		if y := p.y + i; y < len(lines) {
			lines[y] = ansi.Cut(fit(lines[y], w), 0, p.x) + s + ansi.Cut(fit(lines[y], w), p.x+inner+4, w)
		}
	}
}

// fit memotong atau menambah spasi sampai lebarnya tepat w.
func fit(s string, w int) string {
	if n := ansi.StringWidth(s); n <= w {
		return s + strings.Repeat(" ", w-n)
	}
	s = ansi.Truncate(s, w, "…")
	return s + strings.Repeat(" ", max(0, w-ansi.StringWidth(s))) // huruf lebar yang terpotong menyisakan satu kolom
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

var months = [...]string{"Jan", "Feb", "Mar", "Apr", "Mei", "Jun", "Jul", "Agu", "Sep", "Okt", "Nov", "Des"}

func date(t time.Time) string {
	return fmt.Sprintf("%d %s %d", t.Day(), months[t.Month()-1], t.Year())
}

// short: jam kalau hari ini, tanggal kalau tahun ini, selain itu tahunnya ikut.
func short(ts int64) string {
	t, now := time.Unix(ts, 0), time.Now()
	switch {
	case date(t) == date(now):
		return t.Format("15:04")
	case t.Year() == now.Year():
		return strings.TrimSuffix(date(t), fmt.Sprintf(" %d", t.Year()))
	}
	return t.Format("02/01/06")
}
