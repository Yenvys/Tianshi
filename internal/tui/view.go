package tui

import (
	"cmp"
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/Yenvys/tianshi/internal/book"
	"github.com/Yenvys/tianshi/internal/store"
)

// Warna palet navy-purple sesuai rancangan Tianshi. Latar dan warna teks biasa dipasang ke terminalnya sendiri, lihat View.
var (
	cBack    = lipgloss.Color("#070814")
	cText    = lipgloss.Color("#c6c0eb")
	cBright  = lipgloss.Color("#e8e2ff")
	cDim     = lipgloss.Color("#7672a0")
	cEdge    = lipgloss.Color("#3d3a68")
	cAccent  = lipgloss.Color("#6c60ad")
	cShade   = lipgloss.Color("#1e1c38")
	cTile    = lipgloss.Color("#2f2b56")
	cBadge   = lipgloss.Color("#784de0")
	cRing    = lipgloss.Color("#a583f0") // status yang belum dilihat
	cFace    = lipgloss.Color("#9d92d6")
	cOnline  = lipgloss.Color("#2ec98e") // status online & badge aktif/belum dibaca
	cOnGreen = lipgloss.Color("#071a13")

	faint   = lipgloss.NewStyle().Foreground(cDim)
	bold    = lipgloss.NewStyle().Foreground(cBright).Bold(true)
	edgeS   = lipgloss.NewStyle().Foreground(cEdge)
	accent  = lipgloss.NewStyle().Foreground(cAccent)
	shade   = lipgloss.NewStyle().Foreground(cShade)
	pick    = lipgloss.NewStyle().Foreground(cBack).Background(cAccent)
	badge   = lipgloss.NewStyle().Foreground(cBright).Background(cBadge).Bold(true)
	unreadB = lipgloss.NewStyle().Foreground(cOnGreen).Background(cOnline).Bold(true)
	red     = lipgloss.NewStyle().Foreground(lipgloss.Color("#e0637f"))
	green   = lipgloss.NewStyle().Foreground(cOnline)
	blue    = lipgloss.NewStyle().Foreground(lipgloss.Color("#7aa2f7"))
	yellow  = lipgloss.NewStyle().Foreground(lipgloss.Color("#d9b56b"))
	accent2 = lipgloss.NewStyle().Foreground(lipgloss.Color("#9d92d6"))
	mine    = lipgloss.NewStyle().Foreground(lipgloss.Color("#a583f0"))
	dimMine = lipgloss.NewStyle().Foreground(lipgloss.Color("#b3a6e0")) // yang redup di gelembung sendiri
)

// Latar gelembung: pesan orang lain (navy-violet), dan pesan sendiri (ungu). Kutipan di dalamnya lebih gelap.
const (
	bubbleTheirs, bubbleMine = "\x1b[48;2;29;27;54m", "\x1b[48;2;70;52;134m"
	quoteTheirs, quoteMine   = "\x1b[48;2;19;18;38m", "\x1b[48;2;50;37;98m"
	tileBack, shadeBack      = "\x1b[48;2;47;43;86m", "\x1b[48;2;30;28;56m"
)

var tagS = lipgloss.NewStyle().Foreground(lipgloss.Color("#c9b3ff")).Bold(true) // tag nama di isi pesan

// Tiap orang di grup dapat warna nama yang tetap.
var nameColors = []string{"#a49cf0", "#7fb8e8", "#e79ac0", "#8fd0b0", "#e0b780", "#c79bee"}

type line struct {
	msg  int // indeks di msgs, -1 untuk garis tanggal dan jarak
	left  int // kolom pertama gelembungnya
	right int // kolom tepat sesudah tepi kanan gelembungnya (0 kalau bukan gelembung)
	pad   int // kolom pertama tulisannya, setelah tepi gelembung
	end  int // kolom terakhir tulisannya, jam dan centang tidak ikut
	text string
	pic  *pic // baris ke-row dari gambar ini ditaruh di kolom pad
	row  int
	skip bool   // jarak, tepi, atau jam saja, tidak ikut waktu teksnya disalin
	back string // latar sendiri di dalam gelembung, untuk kutipan
	mark string // tanda di kiri gelembung yang dipilih, kosong berarti setinggi barisnya
	face string // foto profil pengirimnya dipasang di baris ini dan di bawahnya
}

// paneShown: isi chat sedang kelihatan di layar.
func (m *model) paneShown() bool {
	return m.chat != "" && !m.searching && m.about == nil && (m.wide() || m.focus != onList) && m.bodyH() > 0
}

// pinH adalah tinggi daftar pesan yang disematkan di atas isi chat (0 kalau tidak ada atau sedang melihat status).
func (m *model) pinH() int {
	if len(m.pins) == 0 || m.isStory() || m.chat == "" || m.h < 10 {
		return 0
	}
	if m.h < 22 && len(m.pins) > 1 {
		return 1 // layar pendek: ringkas satu baris, klik untuk melihat daftarnya
	}
	return len(m.pins)
}

// bodyH adalah tinggi isi chat: layar dikurangi judul, sematan, garis, kotak tulis, dan baris status.
func (m *model) bodyH() int {
	h := m.h - 3 - m.input.Height() - m.pinH()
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
		last = x.Sender
		// Tepi gelembung sudah memberi jarak. Di layar pendek tidak ada tepinya, dan pesan beruntun dirapatkan.
		if i > 0 && (m.round() && x.Kind == "sticker" || !m.round() && changed) {
			m.lines = append(m.lines, line{msg: -1, skip: true})
		}
		if d := date(t); d != day {
			day, changed = d, true
			s := m.pill(d, cShade, cDim)
			m.lines = append(m.lines, line{msg: -1, text: strings.Repeat(" ", max(0, (w-ansi.StringWidth(s))/2)) + s, skip: true})
			if !m.round() {
				m.lines = append(m.lines, line{msg: -1, skip: true})
			}
		}
		if x.ID == a.id {
			m.top = len(m.lines) + a.off - a.row
		}
		for _, l := range m.render(x, t, w, changed) {
			l.msg = i
			m.lines = append(m.lines, l)
		}
	}
	m.settle()
}

// round: layarnya cukup tinggi untuk tepi gelembung, setengah baris di atas dan di bawahnya.
func (m *model) round() bool { return m.h >= 24 }

func nameStyle(jid string) lipgloss.Style {
	sum := 0
	for _, c := range []byte(jid) {
		sum += int(c)
	}
	return lipgloss.NewStyle().Foreground(lipgloss.Color(nameColors[sum%len(nameColors)])).Bold(true)
}

// render menyusun satu gelembung: pesan sendiri di kanan, orang lain di kiri. first: pesan pertama dari orang ini,
// jadi gelembungnya berekor, dan di grup didahului foto dan namanya.
func (m *model) render(x store.Message, t time.Time, w int, first bool) []line {
	bubble := x.Kind != "sticker" || x.Revoked // stiker tidak pakai gelembung
	side, tail := 0, 0                         // kolom untuk foto pengirimnya dan untuk ekor
	named := first && !x.FromMe && strings.HasSuffix(m.chat, "@g.us")
	if !x.FromMe && strings.HasSuffix(m.chat, "@g.us") && w >= 40 {
		side = faceCols + 1
	}
	if m.round() {
		tail = 1
	}
	room := max(1, w-2-side-tail)
	limit := room
	if w >= 40 {
		limit = min(room, w*3/4-2, 88)
	}
	var body []line // text belum diberi latar, dan end masih lebar tulisannya
	add := func(texts ...string) {
		for _, s := range texts {
			body = append(body, line{text: s, end: ansi.StringWidth(s)})
		}
	}
	dim, back, inset := faint, bubbleTheirs, quoteTheirs
	if x.FromMe {
		dim, back, inset = dimMine, bubbleMine, quoteMine
	}
	if named {
		add(nameStyle(x.Sender).Render(ansi.Truncate(m.book.Sender(x), limit, "…")))
	}
	if x.QuotedID != "" {
		who, text := m.quoted(x)
		style := nameStyle(who)
		for i, s := range []string{m.book.Sender(store.Message{Sender: who}), text} {
			if s = ansi.Truncate(s, max(0, limit-3), "…"); i == 0 {
				s = style.Render(s)
			} else {
				s = dim.Render(s)
			}
			add(style.Render("▎") + s + " ")
			body[len(body)-1].back = inset
		}
	}
	text := strings.ReplaceAll(m.book.Paint(x, fenceTag), "\t", "    ")
	p := m.picFor(x, min(limit, 44), min(max(m.bodyH()*3/5, 3), 14))
	if p != nil {
		show := p
		if m.player != nil && m.player.id == x.ID {
			show = m.player.pic
		}
		for y := range show.rows {
			body = append(body, line{pic: show, row: y, end: min(show.cols, room)})
		}
		_, text, _ = strings.Cut(text, "]") // labelnya digantikan gambarnya
		text = strings.TrimSpace(text)
		playingNote := ""
		if m.player != nil && m.player.id == x.ID {
			playingNote = m.player.note
		}
		if x.Kind == "audio" {
			add(m.audioLine(p, playingNote, dim, limit))
		} else {
			note := p.caption()
			if playingNote != "" {
				note = strings.TrimSpace(p.caption() + "  " + playingNote)
			}
			if note != "" {
				add(dim.Render(ansi.Truncate(note, limit, "…")))
			}
		}
	}
	switch {
	case x.Revoked:
		add(dim.Render(ansi.Truncate(text, limit, "…")))
	case x.Kind == "doc" || isCard(x.Kind):
		body = append(body, m.cardLines(x, limit, dim, inset)...)
	case text != "":
		body = append(body, written(text, limit, dim, inset)...)
	}

	meta := flags(x) + dim.Render(t.Format("15:04"))
	if s := tick(x); s != "" {
		meta += " " + s
	}
	mw, wide := ansi.StringWidth(meta), 0
	if n := len(body); n == 0 || body[n-1].pic != nil || body[n-1].back != "" || body[n-1].end+2+mw > limit {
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
	wide = min(wide, room)

	left := side + tail
	if x.FromMe {
		left = max(0, w-tail-2-wide)
	}
	if !bubble {
		back = ""
	}
	indent := strings.Repeat(" ", left)
	for i := range body {
		l := &body[i]
		s := onto(l.back, fit(l.text, wide))
		if i == len(body)-1 {
			s = fit(l.text, max(0, wide-mw)) + meta
		}
		l.text = indent + onto(back, " "+s+" ")
		if l.left, l.pad, l.end = left, left+1, left+1+l.end; l.pic != nil {
			l.pad += (wide - min(l.pic.cols, wide)) / 2
		}
		if bubble {
			l.right = left + wide + 2
		}
	}
	if bubble && m.round() {
		body = m.bend(body, left, wide+2, strings.Replace(back, "[48;", "[38;", 1), first, x.FromMe)
	}
	if x.Reactions != "" {
		s := onto(tileBack, " "+ansi.Truncate(tally(x.Reactions), limit, "…")+" ")
		n, pad := ansi.StringWidth(s), left+1
		if x.FromMe {
			pad = max(0, left+wide+1-n)
		}
		pad = max(0, min(pad, w-n))
		if last := &body[len(body)-1]; last.mark != "" { // menumpang di tepi bawahnya
			edge := fit(last.text, w)
			last.text = ansi.Cut(edge, 0, pad) + s + ansi.Cut(edge, pad+n, w)
		} else {
			body = append(body, line{text: strings.Repeat(" ", pad) + s, left: left, pad: pad + 1, end: pad + n, skip: true})
		}
	}
	if named && side > 0 {
		body[0].face = x.Sender
		top, bottom := m.badge(row{face: x.Sender, name: m.book.Sender(x)}, lipgloss.NewStyle())
		for i, s := range []string{top, bottom} {
			body[i].text = s + ansi.Cut(body[i].text, faceCols, w)
		}
	}
	return body
}

// bend membulatkan sudut gelembung dengan setengah baris di atas dan bawahnya, dan memberi ekor ke arah pengirimnya.
func (m *model) bend(body []line, left, wide int, ink string, tail, mine bool) []line {
	paint := func(s string) string { return ink + s + "\x1b[m" }
	from, to, start := "▗", "▖", left
	if tail && mine {
		to = "▄▄"
		body[0].text += paint("▘")
	} else if tail {
		from, start = "▄▄", left-1
		body[0].text = strings.Repeat(" ", left-1) + paint("▝") + strings.TrimPrefix(body[0].text, strings.Repeat(" ", left))
	}
	edge := func(start int, s, mark string) line {
		return line{text: strings.Repeat(" ", start) + paint(s), left: left, right: left + wide, pad: left + 1, end: left + 1, skip: true, mark: mark}
	}
	mid := max(0, wide-2)
	top := edge(start, from+strings.Repeat("▄", mid)+to, "▗")
	if tail && mine {
		top.right++
		body[0].right++
	} else if tail {
		top.left--
		body[0].left--
	}
	return slices.Concat([]line{top}, body,
		[]line{edge(left, "▝"+strings.Repeat("▀", mid)+"▘", "▝")})
}

// onto memberi latar ke teks yang sudah berwarna. Tiap warna di dalamnya mengembalikan semuanya, jadi latarnya dipasang lagi.
func onto(latar, s string) string {
	if latar == "" {
		return s
	}
	return latar + strings.ReplaceAll(s, "\x1b[m", "\x1b[m"+latar) + "\x1b[m"
}

// quoted mengembalikan pengirim dan isi pesan yang dibalas x.
func (m *model) quoted(x store.Message) (who, text string) {
	at := slices.IndexFunc(m.msgs, func(q store.Message) bool { return q.ID == x.QuotedID })
	if at >= 0 {
		return m.msgs[at].Sender, m.brief(m.msgs[at])
	}
	if q, ok, err := m.DB.Get(x.Chat, x.QuotedID); ok && err == nil {
		return q.Sender, m.brief(q)
	}
	return "", "pesan yang tidak tersimpan"
}

// title adalah judul isi chat, dengan tempat untuk foto kecil di depannya dan keterangan singkat di sampingnya.
func (m *model) title() string {
	name := m.book.Name(m.chat)
	if m.about != nil && m.about.page != "" {
		name = map[string]string{rowProfil: "Profil", rowPrivasi: "Privasi", rowPilih: "Pilih kontak"}[m.about.page]
	}
	sub := ""
	if m.about == nil && !m.isStory() && m.paneW() >= 44 {
		switch {
		case m.isChannel():
			sub = "Channel"
		case strings.HasSuffix(m.chat, "@g.us"):
			if n := m.memberCount[m.chat]; n > 0 {
				sub = fmt.Sprintf("%d anggota", n)
			} else {
				sub = "Grup"
			}
		}
	}
	out := " " + bold.Render(name)
	if m.who() != "" && m.showFaces() {
		out = "    " + bold.Render(name)
	}
	if sub != "" {
		out += faint.Render("  •  " + sub)
	}
	return out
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
	title := "Tianshi"
	if m.Lite {
		title = "Tianshi Lite"
	}
	v := tea.NewView("")
	v.AltScreen, v.ReportFocus, v.MouseMode, v.WindowTitle = true, true, tea.MouseModeCellMotion, title
	v.BackgroundColor, v.ForegroundColor = cBack, cText
	unread := 0
	for _, c := range m.book.Chats {
		unread += c.Unread
	}
	if unread > 0 { // kelihatan di judul tab walau sedang di jendela lain
		v.WindowTitle = fmt.Sprintf("(%d) %s", unread, title)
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
		if lines[i] = ansi.Truncate(lines[i], m.w, ""); !m.clusters {
			lines[i] = split(lines[i])
		}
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
	case m.about != nil && len(out) > 0:
		m.viewAbout(out)
		return out
	case m.chat == "":
		m.viewEmpty(out)
		return out
	}

	put(0, m.title())
	off := m.pinH()
	for i := range off {
		p := m.pins[i]
		suffix := ""
		if off == 1 && len(m.pins) > 1 {
			suffix = fmt.Sprintf("  (+%d)", len(m.pins)-1)
		}
		label := " " + m.glyph("\uf08d", "»") + " " + m.book.Sender(p) + ": " + m.brief(p)
		s := accent2.Render("▌") + fit(ansi.Truncate(label, max(1, w-1-ansi.StringWidth(suffix)), "…")+faint.Render(suffix), max(0, w-1))
		put(i+1, onto(shadeBack, s))
	}
	h := m.bodyH()
	var wall []string
	if !m.Lite && !m.isStory() && w >= 24 && h >= 6 {
		wall = wallpaper(w, h)
	}
	for y := range h {
		bg := ""
		if y < len(wall) {
			bg = wall[y]
		}
		at := m.top + y
		if at >= len(m.lines) {
			if bg != "" {
				put(y+1+off, bg)
			}
			continue
		}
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
		rendered := " " + l.text
		if bg != "" && !m.selecting() {
			prevFace := at > 0 && m.lines[at-1].face != "" && m.lines[at-1].msg == l.msg
			rendered = m.cachedWall(y, rendered, bg, w, l, prevFace)
		}
		if l.msg >= 0 && m.msgs[l.msg].ID == m.sel && !m.isStory() { // tepat di kiri gelembungnya
			s := fit(rendered, w)
			put(y+1+off, ansi.Cut(s, 0, l.left)+accent2.Render(cmp.Or(l.mark, "▐"))+ansi.Cut(s, l.left+1, w))
			continue
		}
		put(y+1+off, rendered)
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
		button = accent.Render("╴") + bold.Render(fileButton) + accent.Render("╶") + edgeS.Render("─")
	}
	room := w - ansi.StringWidth(button)
	rule = ansi.Truncate(rule, room, "")
	put(off+h+1, edgeS.Render(rule+strings.Repeat("─", max(0, room-ansi.StringWidth(rule))))+button)
	y := off + h + 2
	if m.reply.ID != "" {
		put(y, accent2.Render(ansi.Truncate(" Balas "+m.book.Sender(m.reply)+": "+m.brief(m.reply), w, "…")))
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

// rowMemo menyimpan hasil tempel wallpaper untuk satu baris agar tidak dihitung ulang tiap tick ornamen.
type rowMemo struct {
	src, bg string
	l, r    int
	out     string
}

// wallClear menghitung rentang [clearL, clearR) yang harus bebas dari wallpaper (dalam koordinat rendered, +1 spasi kiri).
func wallClear(rendered string, w int, l line, prevFace bool) (clearL, clearR int, ok bool) {
	if l.right > l.left {
		clearL, clearR = max(0, l.left-1), min(w, l.right+3)
		if l.face != "" || prevFace {
			clearL = 0
		}
		return clearL, clearR, true
	}
	if l.msg < 0 {
		if strings.TrimSpace(ansi.Strip(rendered)) == "" {
			return 0, 0, true
		}
		return 0, 0, false // pil tanggal atau hiasan di luar pesan
	}
	clearL, clearR = w, 0
	if l.pic != nil {
		clearL = min(clearL, max(0, l.pad-1))
		clearR = max(clearR, min(w, l.pad+l.pic.cols+3))
	}
	if l.face != "" || prevFace {
		clearL = 0
		clearR = max(clearR, min(w, faceCols+3))
	}
	plain := ansi.Strip(rendered)
	if strings.TrimSpace(plain) != "" {
		if start := len(plain) - len(strings.TrimLeft(plain, " ")); start-2 < clearL {
			clearL = max(0, start-2)
		}
		if end := ansi.StringWidth(strings.TrimRight(plain, " ")); end+2 > clearR {
			clearR = min(w, end+2)
		}
	}
	if clearR <= clearL {
		return 0, 0, true
	}
	return clearL, clearR, true
}

// overWallpaper menaruh wallpaper redup hanya di ruang kosong luar gelembung/media/avatar (dengan jarak 2 kolom),
// supaya teks, baris kosong di dalam gelembung, batas gelembung, emoji, dan foto tidak pernah tersentuh.
func overWallpaper(rendered, bg string, w int, l line, prevFace bool) string {
	clearL, clearR, ok := wallClear(rendered, w, l, prevFace)
	if !ok {
		return rendered
	}
	if clearR <= clearL {
		return bg
	}
	rowFit := fit(rendered, w)
	return ansi.Cut(bg, 0, clearL) + ansi.Cut(rowFit, clearL, clearR) + ansi.Cut(bg, clearR, w)
}

func (m *model) cachedWall(y int, rendered, bg string, w int, l line, prevFace bool) string {
	clearL, clearR, ok := wallClear(rendered, w, l, prevFace)
	if !ok {
		return rendered
	}
	if len(m.bodyMemo) <= y {
		grown := make([]rowMemo, y+1)
		copy(grown, m.bodyMemo)
		m.bodyMemo = grown
	}
	memo := &m.bodyMemo[y]
	if memo.src == rendered && memo.bg == bg && memo.l == clearL && memo.r == clearR {
		return memo.out
	}
	out := bg
	if clearR > clearL {
		rowFit := fit(rendered, w)
		out = ansi.Cut(bg, 0, clearL) + ansi.Cut(rowFit, clearL, clearR) + ansi.Cut(bg, clearR, w)
	}
	*memo = rowMemo{src: rendered, bg: bg, l: clearL, r: clearR, out: out}
	return out
}

func (m *model) hitLine(x store.Message) string {
	name := m.book.Name(x.Chat)
	if who := m.book.Sender(x); who != name {
		name += " · " + who
	}
	return fmt.Sprintf("%-6s  %s: %s", short(x.TS), name, m.brief(x))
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
	box := []string{accent.Render("╭") + edgeS.Render(bar) + accent.Render("╮")}
	for i, it := range p.items {
		s := " " + fit(it.label, inner) + " "
		if p.menu && i == p.at {
			s = pick.Render(s)
		}
		box = append(box, edgeS.Render("│")+s+edgeS.Render("│"))
	}
	box = append(box, accent.Render("╰")+edgeS.Render(bar)+accent.Render("╯"))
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

var joined, toned, styled = regexp.MustCompile(`\x{200D}.\x{FE0F}?`), regexp.MustCompile(`[\x{1F3FB}-\x{1F3FF}]`), regexp.MustCompile(`.\x{FE0F}`)

// split menyederhanakan emoji gabungan jadi emoji dasarnya, dengan lebar yang sama. Terminal yang belum mengenalnya
// menghitung tiap bagiannya sendiri, jadi sisa barisnya bergeser.
func split(s string) string {
	if !strings.Contains(s, "\u200d") && !strings.Contains(s, "\ufe0f") && !strings.Contains(s, "\xf0\x9f\x8f") /* awal semua warna kulit */ {
		return s
	}
	s = toned.ReplaceAllString(joined.ReplaceAllString(s, ""), "")
	return styled.ReplaceAllStringFunc(s, func(e string) string {
		base := strings.TrimSuffix(e, "\ufe0f")
		return base + strings.Repeat(" ", max(0, ansi.StringWidth(e)-ansi.StringWidthWc(base)))
	})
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
