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

// Warna dari gambar rancangannya. Latar dan warna teks biasa dipasang ke terminalnya sendiri, lihat View.
var (
	cBack   = lipgloss.Color("#040309")
	cText   = lipgloss.Color("#b3a9dc")
	cBright = lipgloss.Color("#ddd5fa")
	cDim    = lipgloss.Color("#7a7299")
	cEdge   = lipgloss.Color("#544c7d")
	cAccent = lipgloss.Color("#7467ac")
	cShade  = lipgloss.Color("#221d34")
	cTile   = lipgloss.Color("#3a3160")
	cBadge  = lipgloss.Color("#8254da")
	cRing   = lipgloss.Color("#a583f0") // status yang belum dilihat
	cFace   = lipgloss.Color("#9d92d6")

	faint   = lipgloss.NewStyle().Foreground(cDim)
	bold    = lipgloss.NewStyle().Foreground(cBright).Bold(true)
	edgeS   = lipgloss.NewStyle().Foreground(cEdge)
	accent  = lipgloss.NewStyle().Foreground(cAccent)
	shade   = lipgloss.NewStyle().Foreground(cShade)
	pick    = lipgloss.NewStyle().Foreground(cBack).Background(cAccent)
	badge   = lipgloss.NewStyle().Foreground(cBright).Background(cBadge).Bold(true)
	red     = lipgloss.NewStyle().Foreground(lipgloss.Color("#e0637f"))
	green   = lipgloss.NewStyle().Foreground(lipgloss.Color("#3aa584"))
	blue    = lipgloss.NewStyle().Foreground(lipgloss.Color("#7aa2f7"))
	yellow  = lipgloss.NewStyle().Foreground(lipgloss.Color("#d9b56b"))
	accent2 = lipgloss.NewStyle().Foreground(lipgloss.Color("#9d92d6"))
	mine    = lipgloss.NewStyle().Foreground(lipgloss.Color("#a583f0"))
	dimMine = lipgloss.NewStyle().Foreground(lipgloss.Color("#a59bd0")) // yang redup di gelembung sendiri
)

// Latar gelembung: pesan orang lain, dan pesan sendiri yang lebih terang.
const bubbleTheirs, bubbleMine, tileBack = "\x1b[48;2;27;22;46m", "\x1b[48;2;61;47;112m", "\x1b[48;2;58;49;96m"

// Tiap orang di grup dapat warna nama yang tetap.
var nameColors = []string{"#a49cf0", "#7fb8e8", "#e79ac0", "#8fd0b0", "#e0b780", "#c79bee"}

type line struct {
	msg  int // indeks di msgs, -1 untuk garis tanggal dan jarak
	left int // kolom pertama gelembungnya
	pad  int // kolom pertama tulisannya, setelah tepi gelembung
	end  int // kolom terakhir tulisannya, jam dan centang tidak ikut
	text string
	pic  *pic // baris ke-row dari gambar ini ditaruh di kolom pad
	row  int
	skip bool // jarak atau jam saja, tidak ikut waktu teksnya disalin
}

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
	if m.isStory() {
		m.layoutStory()
		return
	}
	day, last := "", ""
	for i, x := range m.msgs {
		t := time.Unix(x.TS, 0)
		changed := x.Sender != last
		if last = x.Sender; i > 0 && (changed || m.h >= 24) { // di layar pendek, pesan beruntun dari satu orang dirapatkan
			m.lines = append(m.lines, line{msg: -1, skip: true})
		}
		if d := date(t); d != day {
			day, changed = d, true
			s := ansi.Truncate("── "+d+" ──", w, "")
			s = strings.Repeat(" ", (w-ansi.StringWidth(s))/2) + s
			m.lines = append(m.lines, line{msg: -1, text: faint.Render(s), end: ansi.StringWidth(s), skip: true}, line{msg: -1, skip: true})
		}
		if x.ID == a.id {
			m.top = len(m.lines) + a.off - a.row
		}
		for _, l := range m.render(x, t, w, changed && !x.FromMe && strings.HasSuffix(m.chat, "@g.us")) {
			l.msg = i
			m.lines = append(m.lines, l)
		}
	}
	m.settle()
}

// render menyusun satu gelembung: pesan sendiri di kanan, orang lain di kiri. named: nama pengirimnya ikut ditulis.
func (m *model) render(x store.Message, t time.Time, w int, named bool) []line {
	limit := max(1, min(w*3/4, 90)-2)
	if w < 40 {
		limit = max(1, w-2)
	}
	var body []line // text belum diberi latar, dan end masih lebar tulisannya
	add := func(texts ...string) {
		for _, s := range texts {
			body = append(body, line{text: s, end: ansi.StringWidth(s)})
		}
	}
	dim := faint
	if x.FromMe {
		dim = dimMine
	}
	if named {
		sum := 0
		for _, c := range []byte(x.Sender) {
			sum += int(c)
		}
		add(bold.Foreground(lipgloss.Color(nameColors[sum%len(nameColors)])).Render(ansi.Truncate(m.book.Sender(x), limit, "…")))
	}
	if x.QuotedID != "" {
		add(dim.Render(ansi.Truncate("┃ "+m.quoted(x), limit, "…")))
	}
	text := strings.ReplaceAll(book.Body(x), "\t", "    ")
	p := m.picFor(x, min(limit, 44), min(max(m.bodyH()*3/5, 3), 14))
	if p != nil {
		show := p
		if m.player != nil && m.player.id == x.ID {
			show = m.player.pic
		}
		for y := range show.rows {
			body = append(body, line{pic: show, row: y, end: min(show.cols, w-2)})
		}
		_, text, _ = strings.Cut(text, "]") // labelnya digantikan gambarnya
		text = strings.TrimSpace(text)
		note := p.caption()
		if m.player != nil && m.player.id == x.ID && m.player.note != "" {
			note = strings.TrimSpace(p.caption() + "  " + m.player.note)
		}
		if note != "" {
			add(dim.Render(ansi.Truncate(note, limit, "…")))
		}
	}
	switch {
	case x.Revoked:
		add(dim.Render(ansi.Truncate(text, limit, "…")))
	case text != "":
		add(strings.Split(ansi.Wrap(text, limit, ""), "\n")...)
	}

	meta := flags(x) + dim.Render(t.Format("15:04"))
	if s := tick(x); s != "" {
		meta += " " + s
	}
	mw, wide := ansi.StringWidth(meta), 0
	if n := len(body); n == 0 || body[n-1].pic != nil || body[n-1].end+2+mw > limit {
		body = append(body, line{skip: true})
	}
	for i, l := range body {
		if wide = max(wide, l.end); i == len(body)-1 {
			gap := 2
			if l.end == 0 {
				gap = 0
			}
			wide = max(wide, l.end+gap+mw)
		}
	}
	wide = min(wide, max(w-2, 1))

	latar, left := bubbleTheirs, 0
	if x.FromMe {
		latar, left = bubbleMine, max(0, w-2-wide)
	}
	if x.Kind == "sticker" && !x.Revoked { // stiker tidak pakai gelembung
		latar = ""
	}
	for i := range body {
		l := &body[i]
		s := fit(l.text, wide)
		if i == len(body)-1 {
			s = fit(l.text, max(0, wide-mw)) + meta
		}
		l.text = strings.Repeat(" ", left) + onto(latar, " "+s+" ")
		if l.left, l.pad, l.end = left, left+1, left+1+l.end; l.pic != nil {
			l.pad += (wide - min(l.pic.cols, wide)) / 2
		}
	}
	if x.Reactions != "" {
		s := onto(tileBack, " "+ansi.Truncate(tally(x.Reactions), limit, "…")+" ")
		pad := left
		if x.FromMe {
			pad = max(0, w-ansi.StringWidth(s))
		}
		body = append(body, line{text: strings.Repeat(" ", pad) + s, left: pad, pad: pad + 1, end: pad + ansi.StringWidth(s)})
	}
	return body
}

// onto memberi latar ke teks yang sudah berwarna. Tiap warna di dalamnya mengembalikan semuanya, jadi latarnya dipasang lagi.
func onto(latar, s string) string {
	if latar == "" {
		return s
	}
	return latar + strings.ReplaceAll(s, "\x1b[m", "\x1b[m"+latar) + "\x1b[m"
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
func marks(x store.Message) string { return strings.TrimSpace(flags(x) + tick(x)) }

// flags adalah tanda di depan jamnya.
func flags(x store.Message) string {
	var out []string
	if x.Starred {
		out = append(out, yellow.Render("★"))
	}
	if x.PinnedUntil > time.Now().Unix() {
		out = append(out, faint.Render("[disematkan]"))
	}
	if len(out) == 0 {
		return ""
	}
	return strings.Join(out, " ") + " "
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
		return dimMine.Render("…")
	case store.StatusSent:
		return dimMine.Render("✓")
	case store.StatusDelivered:
		return dimMine.Render("✓✓")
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
	v.AltScreen, v.ReportFocus, v.MouseMode, v.WindowTitle = true, true, tea.MouseModeCellMotion, "Tianshi"
	v.BackgroundColor, v.ForegroundColor = cBack, cText
	unread := 0
	for _, c := range m.book.Chats {
		unread += c.Unread
	}
	if unread > 0 { // kelihatan di judul tab walau sedang di jendela lain
		v.WindowTitle = fmt.Sprintf("(%d) Tianshi", unread)
	}
	if m.w <= 0 || m.h <= 0 {
		return v
	}
	var lines []string
	if m.framed() {
		lines = m.viewHead()
	}
	lines = append(append(lines, m.viewBody()...), m.viewFoot()...)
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
			c.Y += m.sy(m.h - 1 - m.input.Height())
		}
	case m.focus == onQuery:
		if c = m.query.Cursor(); c != nil {
			c.X += m.paneX() + ansi.StringWidth(m.queryLabel()) + 1
			c.Y += m.sy(0)
		}
	}
	if c == nil || c.X >= m.w || c.Y < 0 {
		return nil
	}
	return c
}

func (m *model) viewPane() []string {
	out := m.viewContent()
	if m.asking() && len(out) > 0 {
		m.query.SetWidth(max(1, m.paneW()-ansi.StringWidth(m.question)-2))
		out[0] = bold.Render(m.question) + " " + m.query.View()
	}
	return out
}

func (m *model) viewContent() []string {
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
				s = pick.Render(s)
			}
			out[y] = s
		}
		return out
	case m.chat == "":
		m.viewEmpty(out)
		return out
	case m.about != nil && len(out) > 0:
		m.viewAbout(out)
		return out
	}

	put(0, " "+bold.Render(m.book.Name(m.chat)))
	h := m.bodyH()
	for y := range h {
		if at := m.top + y; at < len(m.lines) {
			l := m.lines[at]
			if m.isStory() && y == 0 {
				l.text = m.progress(w - 2)
			}
			if l.pic != nil && l.row < len(l.pic.text) {
				s := fit(l.text, w)
				l.text = ansi.Cut(s, 0, l.pad) + l.pic.text[l.row] + ansi.Cut(s, l.pad+l.pic.cols, w)
			}
			if m.selecting() {
				if from, to := m.cols(at); to > from {
					l.text = ansi.Cut(l.text, 0, from) + pick.Render(ansi.Strip(ansi.Cut(l.text, from, to))) + ansi.Cut(l.text, to, w)
				}
			}
			if l.msg >= 0 && m.msgs[l.msg].ID == m.sel && !m.isStory() { // tepat di kiri gelembungnya
				edge := strings.Repeat(" ", l.left)
				put(y+1, edge+accent2.Render("▐")+strings.TrimPrefix(l.text, edge))
				continue
			}
			put(y+1, " "+l.text)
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
		button = bold.Render(fileButton) + edgeS.Render("─")
	}
	room := w - ansi.StringWidth(button)
	rule = ansi.Truncate(rule, room, "")
	put(h+1, edgeS.Render(rule+strings.Repeat("─", max(0, room-ansi.StringWidth(rule))))+button)
	y := h + 2
	if m.reply.ID != "" {
		put(y, accent2.Render(ansi.Truncate(" Balas "+m.book.Sender(m.reply)+": "+oneLine(book.Body(m.reply)), w, "…")))
		y++
	} else if m.editing.ID != "" {
		put(y, accent2.Render(ansi.Truncate(" Edit: "+oneLine(m.editing.Text), w, "…")))
		y++
	}
	if a := m.attach; a != nil {
		name := book.Clean(filepath.Base(a.path))
		put(y, accent2.Render(ansi.Truncate(" Kirim ke "+m.book.Name(m.chat)+": "+name+" ("+a.size+")", w, "…")))
		y++
	}
	for i, s := range strings.Split(m.input.View(), "\n") {
		mark := "  "
		if i == 0 && m.focus == onInput {
			mark = mine.Render(">") + " "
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
	box := []string{accent.Render("╭" + bar + "╮")}
	for i, it := range p.items {
		s := " " + fit(it.label, inner) + " "
		if p.menu && i == p.at {
			s = pick.Render(s)
		}
		box = append(box, accent.Render("│")+s+accent.Render("│"))
	}
	box = append(box, accent.Render("╰"+bar+"╯"))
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
