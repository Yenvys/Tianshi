// Package tui adalah tampilan layar penuh. Semua yang butuh koneksi datang lewat Backend.
package tui

import (
	"fmt"
	"runtime/debug"
	"slices"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textarea"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"github.com/atotto/clipboard"
	"github.com/charmbracelet/x/ansi"

	"whatsli/internal/book"
	"whatsli/internal/store"
)

const (
	page      = 100 // pesan yang ada di memori
	maxHits   = 200
	maxText   = 65536
	idleAfter = 5 * time.Second
	rowArsip  = "arsip" // baris daftar yang bukan chat
	rowBack   = "kembali"
)

type Backend struct {
	DB       *store.DB
	Names    func() (map[string]string, error)
	Send     func(chat, text, replyTo string) error
	MarkRead func(chat string) error
	Online   func() bool
}

type (
	reloadMsg struct{} // ada data baru atau koneksi berubah
	sentMsg   struct {
		chat, text string
		reply      store.Message
		err        error
	}
	markedMsg struct{ err error }
)

type focus int

const (
	onList focus = iota
	onChat
	onInput
	onQuery
	onHits
)

type row struct {
	id, name, when string
	unread         int
	pinned         bool
}

type popup struct {
	x, y  int
	items []string
	menu  bool // item bisa dipilih
	at    int
	msg   store.Message
}

// block adalah teks yang diblok pakai mouse. Posisinya baris di lines dan kolom di dalam baris itu.
type block struct{ fromLine, fromCol, toLine, toCol int }

type model struct {
	Backend
	copy   func(string) error
	shift  func() bool
	book   book.Book
	online bool
	w, h   int
	focus  focus
	popup  *popup
	notice string

	rows    []row
	cur     string // baris yang ditunjuk
	listTop int
	archive bool // yang tampil isi arsip

	chat   string
	msgs   []store.Message
	skip   int // jumlah pesan yang lebih baru dari msgs
	lines  []line
	top    int
	follow bool   // menempel di pesan terbaru
	sel    string // ID pesan yang dipilih
	block  *block

	input   textarea.Model
	drafts  map[string]string
	reply   store.Message // ID kosong berarti tidak membalas
	outbox  []sentMsg     // dikirim satu per satu supaya urutannya tidak tertukar
	leaving bool

	searching bool
	query     textinput.Model
	hits      []store.Message
	hit       int
	hitTop    int
	noHits    string

	blurred bool
	marking bool
	idle    *time.Timer // mengembalikan sisa memori ke Windows setelah kegiatan berhenti
}

func newModel(b Backend) (*model, error) {
	m := &model{Backend: b, copy: clipboard.WriteAll, shift: shiftHeld, drafts: map[string]string{}, input: newInput(), query: newQuery(), idle: time.AfterFunc(idleAfter, debug.FreeOSMemory)}
	if err := m.refresh(); err != nil {
		return nil, err
	}
	for _, r := range m.rows {
		if m.cur = r.id; r.id != rowArsip {
			break
		}
	}
	return m, nil
}

func newInput() textarea.Model {
	in := textarea.New()
	in.Prompt, in.Placeholder, in.ShowLineNumbers = "", "ketik pesan...", false
	in.MaxHeight = 0 // selain tinggi, ini juga membatasi jumlah baris dan memotong teks yang ditempel
	// VS Code sering diatur mengirim Shift+Enter sebagai ESC Enter, yang terbaca sebagai Alt+Enter.
	in.KeyMap.InsertNewline = key.NewBinding(key.WithKeys("shift+enter", "alt+enter", "ctrl+j"))
	in.SetVirtualCursor(false) // kedipnya diurus terminal, jadi tidak ada timer
	var s textarea.Styles
	s.Focused.Placeholder, s.Blurred.Placeholder = faint, faint
	s.Focused.Selection, s.Blurred.Selection = reverse, reverse
	s.Cursor.Blink = true
	in.SetStyles(s)
	return in
}

func newQuery() textinput.Model {
	q := textinput.New()
	q.Prompt = ""
	q.SetVirtualCursor(false)
	return q
}

func (m *model) Init() tea.Cmd { return nil }

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	m.idle.Reset(idleAfter)
	var cmd tea.Cmd
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.w, m.h = msg.Width, msg.Height
		m.popup = nil
		m.write(nil)
		m.layout(m.anchor(m.top))
		m.reveal()
	case tea.FocusMsg:
		m.blurred = false
	case tea.BlurMsg:
		m.blurred = true
	case reloadMsg:
		m.reload()
	case sentMsg:
		cmd = m.finished(msg)
	case markedMsg:
		m.marking = false
		if msg.err != nil { // dicoba lagi di kejadian berikutnya, bukan sekarang, supaya tidak berputar terus
			m.fail(msg.err)
			return m, nil
		}
		m.reload()
	case tea.MouseClickMsg:
		cmd = m.click(msg)
	case tea.MouseMotionMsg:
		m.drag(msg)
	case tea.MouseWheelMsg:
		m.wheel(msg)
	case tea.KeyPressMsg:
		cmd = m.key(msg)
	default:
		cmd = m.write(msg)
	}
	return m, tea.Batch(cmd, m.mark())
}

func (m *model) fail(err error) {
	if err != nil {
		m.notice = strings.Join(strings.Fields(book.Clean(err.Error())), " ")
	}
}

// --- data

func (m *model) refresh() (err error) {
	m.online = m.Online()
	if m.book, err = book.Open(m.DB, m.Names); err != nil {
		return err
	}
	m.buildRows()
	return nil
}

func (m *model) buildRows() {
	at := m.curIndex()
	m.rows = m.rows[:0]
	unread, any := 0, false
	for _, c := range m.book.Chats {
		if c.Archived {
			unread, any = unread+c.Unread, true
		}
	}
	m.archive = m.archive && any
	if m.archive {
		m.rows = append(m.rows, row{id: rowBack, name: "← Kembali"})
	} else if any {
		m.rows = append(m.rows, row{id: rowArsip, name: "Arsip", unread: unread})
	}
	for _, c := range m.book.Chats {
		if c.Archived == m.archive {
			m.rows = append(m.rows, row{c.JID, m.book.Name(c.JID), short(c.LastTS), c.Unread, c.Pinned})
		}
	}
	if m.curIndex() < 0 && len(m.rows) > 0 { // chat-nya pindah dari atau ke arsip
		m.cur = m.rows[min(max(at, 0), len(m.rows)-1)].id
	}
}

func (m *model) curIndex() int {
	return slices.IndexFunc(m.rows, func(r row) bool { return r.id == m.cur })
}

func (m *model) reload() {
	m.fail(m.refresh())
	if m.chat == "" || m.selecting() { // teks yang sedang diblok jangan bergeser, unblock memuat ulang
		return
	}
	if m.follow {
		m.skip = 0
	} else if n := len(m.msgs); n > 0 {
		skip, err := m.DB.Newer(m.chat, m.msgs[n-1].TS)
		if err != nil {
			m.fail(err)
			return
		}
		m.skip = skip
	}
	m.fetch(m.top)
}

// fetch mengisi msgs mulai dari skip. Baris ke-keep tetap di tempatnya di layar.
func (m *model) fetch(keep int) {
	a := m.anchor(keep)
	msgs, err := m.DB.Page(m.chat, m.skip, page)
	if err != nil {
		m.fail(err)
		return
	}
	m.msgs = msgs
	m.layout(a)
}

// mark menandai chat dibaca hanya kalau pesan terbarunya benar-benar terlihat.
func (m *model) mark() tea.Cmd {
	visible := m.chat != "" && !m.searching && (m.wide() || m.focus != onList) && m.bodyH() > 0
	if m.marking || m.blurred || !m.online || !m.follow || !visible || m.unread() == 0 {
		return nil
	}
	m.marking = true
	chat := m.chat
	return func() tea.Msg { return markedMsg{m.MarkRead(chat)} }
}

// unread adalah jumlah pesan yang belum dibaca di chat yang terbuka.
func (m *model) unread() int {
	for _, c := range m.book.Chats {
		if c.JID == m.chat {
			return c.Unread
		}
	}
	return 0
}

// --- daftar chat

func (m *model) move(n int) {
	if len(m.rows) == 0 {
		return
	}
	m.cur = m.rows[min(max(m.curIndex()+n, 0), len(m.rows)-1)].id
	m.reveal()
}

// reveal menggulir daftar supaya baris yang ditunjuk kelihatan.
func (m *model) reveal() { m.listTop = follow(m.listTop, m.curIndex(), m.h-2, len(m.rows)) }

func follow(top, at, height, n int) int {
	top = min(max(top, at-height+1), at)
	return max(0, min(top, n-height))
}

func (m *model) setArchive(on bool) {
	back := rowArsip
	if on {
		back = rowBack
	}
	m.archive, m.cur, m.listTop = on, back, 0
	m.buildRows()
}

func (m *model) enter() {
	switch m.cur {
	case "":
	case rowArsip:
		m.setArchive(true)
		m.move(1)
	case rowBack:
		m.setArchive(false)
	default:
		m.open(m.cur)
	}
}

func (m *model) open(chat string) {
	m.stopSearch()
	m.focus = onChat
	m.input.Blur()
	if chat == m.chat {
		return
	}
	if m.chat != "" {
		m.drafts[m.chat] = m.input.Value()
	}
	m.chat, m.msgs, m.lines, m.sel, m.reply = chat, nil, nil, "", store.Message{}
	m.setInput(m.drafts[chat])
	m.bottom()
}

// --- isi chat

func (m *model) bottom() {
	m.follow, m.skip, m.sel = true, 0, ""
	m.fetch(m.top)
}

func (m *model) scroll(n int) {
	if m.chat == "" || len(m.lines) == 0 {
		return
	}
	m.follow = false
	m.top += n
	last := max(0, len(m.lines)-m.bodyH())
	if m.top < 0 && len(m.msgs) == page {
		m.skip += page / 2
		m.fetch(0)
	} else if m.top > last && m.skip > 0 {
		m.skip = max(0, m.skip-page/2)
		m.fetch(len(m.lines) - 1)
	}
	m.clamp()
}

func (m *model) clamp() {
	last := max(0, len(m.lines)-m.bodyH())
	if m.top = max(0, m.top); m.top >= last {
		m.top = last
		m.follow = m.skip == 0
	}
}

// pick memindahkan pilihan n pesan. Tanpa pilihan, mulai dari pesan terakhir yang kelihatan.
func (m *model) pick(n int) {
	at := slices.IndexFunc(m.msgs, func(x store.Message) bool { return x.ID == m.sel })
	if at < 0 {
		for i := m.top; i < min(m.top+m.bodyH(), len(m.lines)); i++ {
			at = max(at, m.lines[i].msg)
		}
		n = 0
	}
	if at < 0 {
		return
	}
	if at+n < 0 || at+n >= len(m.msgs) {
		m.scroll(n)
		at = slices.IndexFunc(m.msgs, func(x store.Message) bool { return x.ID == m.sel })
	}
	if at += n; at < 0 || at >= len(m.msgs) {
		return
	}
	m.sel = m.msgs[at].ID
	first, last := m.span(at)
	h := m.bodyH()
	switch {
	case first < m.top || last-first >= h:
		m.scroll(first - m.top)
	case last >= m.top+h:
		m.scroll(last - m.top - h + 1)
	}
}

// span mengembalikan baris pertama dan terakhir dari satu pesan.
func (m *model) span(msg int) (first, last int) {
	first = -1
	for i, l := range m.lines {
		if l.msg == msg {
			if last = i; first < 0 {
				first = i
			}
		}
	}
	return first, last
}

func (m *model) selected() (store.Message, bool) {
	for _, x := range m.msgs {
		if x.ID == m.sel {
			return x, true
		}
	}
	return store.Message{}, false
}

// --- menulis

func (m *model) startWriting() {
	if m.chat == "" {
		return
	}
	m.stopSearch()
	m.focus = onInput
	m.input.Focus()
}

// write meneruskan kejadian ke kotak yang sedang aktif, lalu menyesuaikan tinggi kotak tulis.
func (m *model) write(msg tea.Msg) (cmd tea.Cmd) {
	if m.focus == onQuery {
		m.query, cmd = m.query.Update(msg)
		return cmd
	}
	before := m.input.Height()
	m.input.DynamicHeight = true
	m.input.SetWidth(max(1, m.paneW()-2))
	m.input, cmd = m.input.Update(msg)
	if limit := max(1, min(5, m.h/3)); m.input.Height() > limit {
		m.input.DynamicHeight = false
		m.input.SetHeight(limit)
		m.input, _ = m.input.Update(nil) // gulir ke kursor
	}
	if m.input.Height() != before {
		m.settle()
	}
	return cmd
}

func (m *model) setInput(s string) {
	m.input.SetValue(s)
	m.write(nil)
	m.settle()
}

// settle dipanggil setelah ruang untuk isi chat berubah.
func (m *model) settle() {
	if m.follow {
		m.top = len(m.lines)
	}
	m.clamp()
}

func (m *model) submit() tea.Cmd {
	text := strings.TrimRight(m.input.Value(), " \n")
	if strings.TrimSpace(text) == "" {
		return nil
	}
	if len([]rune(text)) > maxText {
		m.notice = fmt.Sprintf("Pesannya terlalu panjang, maksimal %d karakter", maxText)
		return nil
	}
	m.outbox = append(m.outbox, sentMsg{chat: m.chat, text: text, reply: m.reply})
	m.reply = store.Message{}
	m.setInput("")
	m.bottom()
	if len(m.outbox) > 1 {
		return nil
	}
	return m.sendNext()
}

func (m *model) sendNext() tea.Cmd {
	next := m.outbox[0]
	return func() tea.Msg {
		next.err = m.Send(next.chat, next.text, next.reply.ID)
		return next
	}
}

// finished mengembalikan teks yang gagal terkirim ke kotak tulis chat-nya.
func (m *model) finished(s sentMsg) tea.Cmd {
	m.outbox = m.outbox[1:]
	m.reload()
	if s.err != nil {
		m.fail(s.err)
		back := func(now string) string { return strings.TrimRight(s.text+"\n"+now, "\n") }
		if s.chat == m.chat {
			m.setInput(back(m.input.Value()))
			if m.reply.ID == "" {
				m.reply = s.reply
			}
		} else {
			m.drafts[s.chat] = back(m.drafts[s.chat])
		}
	}
	if len(m.outbox) == 0 {
		return nil
	}
	return m.sendNext()
}

// --- pencarian

func (m *model) startSearch() {
	m.searching, m.hits, m.noHits, m.focus = true, nil, "", onQuery
	m.input.Blur()
	m.query.Reset()
	m.query.Focus()
}

func (m *model) stopSearch() {
	m.searching, m.hits = false, nil
	m.query.Blur()
	if m.focus = onList; m.chat != "" {
		m.focus = onChat
	}
}

func (m *model) search() {
	q := strings.TrimSpace(m.query.Value())
	if q == "" {
		return
	}
	hits, err := m.DB.Search(q, "", maxHits)
	if err != nil {
		m.fail(err)
		return
	}
	slices.Reverse(hits) // terbaru di atas
	m.hits, m.hit, m.hitTop, m.noHits = hits, 0, 0, ""
	if len(hits) == 0 {
		m.noHits = fmt.Sprintf("%q tidak ketemu", q)
		return
	}
	m.query.Blur()
	m.focus = onHits
}

// jump membuka chat tepat di pesan hasil pencarian.
func (m *model) jump(to store.Message) {
	for _, c := range m.book.Chats {
		if c.JID == to.Chat && c.Archived != m.archive {
			m.setArchive(c.Archived)
		}
	}
	m.cur = to.Chat
	m.reveal()
	m.open(to.Chat)
	newer, err := m.DB.Newer(to.Chat, to.TS)
	if err != nil {
		m.fail(err)
		return
	}
	m.follow, m.sel, m.skip = false, to.ID, max(0, newer-page/2)
	m.fetch(m.top)
	if at := slices.IndexFunc(m.msgs, func(x store.Message) bool { return x.ID == to.ID }); at >= 0 {
		first, _ := m.span(at)
		m.top = first - m.bodyH()/2
	}
	m.clamp()
}

// --- keyboard

func (m *model) key(k tea.KeyPressMsg) tea.Cmd {
	s := k.String()
	leaving := m.leaving
	m.notice, m.leaving = "", false
	if s == "ctrl+c" || s == "ctrl+shift+c" {
		switch {
		case m.selecting():
			m.copyText(m.blocked())
			m.unblock()
			return nil
		case m.focus == onInput && m.input.HasSelection():
			return m.input.CopySelection()
		case s == "ctrl+shift+c" || m.shift():
			m.notice = "Blok teksnya dulu pakai mouse, atau klik kanan pesannya lalu Salin"
			return nil
		}
		return m.quit(leaving)
	}
	m.unblock()
	switch {
	case m.popup != nil:
		return m.popupKey(s)
	}
	switch m.focus {
	case onInput:
		switch s {
		case "enter":
			if m.shift() {
				return m.write(tea.KeyPressMsg{Code: tea.KeyEnter, Mod: tea.ModShift})
			}
			return m.submit()
		case "esc":
			m.input.Blur()
			m.reply, m.focus = store.Message{}, onChat
			m.settle()
			return nil
		case "pgup", "pgdown":
			m.pageKey(s)
			return nil
		}
		return m.write(k)
	case onQuery:
		switch s {
		case "enter":
			m.search()
			return nil
		case "esc":
			m.stopSearch()
			return nil
		}
		return m.write(k)
	}

	switch s {
	case "q":
		return m.quit(leaving)
	case "/":
		m.startSearch()
		return nil
	case "i":
		m.startWriting()
		return nil
	}
	step := map[string]int{"j": 1, "down": 1, "k": -1, "up": -1}[s]
	switch m.focus {
	case onList:
		switch s {
		case "enter":
			m.enter()
		case "esc":
			if m.archive {
				m.setArchive(false)
			}
		case "pgup":
			m.move(2 - m.h)
		case "pgdown":
			m.move(m.h - 2)
		default:
			m.move(step)
		}
	case onChat:
		switch s {
		case "esc":
			m.focus = onList
		case "G", "end":
			m.bottom()
		case "m", "enter":
			if _, ok := m.selected(); !ok {
				m.pick(0)
			}
			m.openMenu(-1, -1)
		case "pgup", "pgdown":
			m.pageKey(s)
		default:
			if step != 0 {
				m.pick(step)
			}
		}
	case onHits:
		switch s {
		case "enter":
			m.jump(m.hits[m.hit])
			return nil
		case "esc":
			m.stopSearch()
			return nil
		case "pgup":
			step = 2 - m.h
		case "pgdown":
			step = m.h - 2
		}
		m.hit = min(max(m.hit+step, 0), len(m.hits)-1)
		m.hitTop = follow(m.hitTop, m.hit, m.h-2, len(m.hits))
	}
	return nil
}

func (m *model) pageKey(s string) {
	n := max(1, m.bodyH()-1)
	if s == "pgup" {
		n = -n
	}
	m.scroll(n)
}

func (m *model) quit(sure bool) tea.Cmd {
	if n := len(m.outbox); n > 0 && !sure {
		m.leaving = true
		m.notice = fmt.Sprintf("%d pesan belum terkirim dan akan hilang. Tekan sekali lagi untuk tetap keluar", n)
		return nil
	}
	return tea.Quit
}

// --- menu pesan

// openMenu membuka menu untuk pesan yang dipilih. x, y negatif berarti di dekat pesannya.
func (m *model) openMenu(x, y int) {
	msg, ok := m.selected()
	if !ok {
		return
	}
	if x < 0 {
		first, _ := m.span(slices.IndexFunc(m.msgs, func(x store.Message) bool { return x.ID == m.sel }))
		x, y = m.paneX()+6, max(first-m.top, 0)+2
	}
	items := []string{"Balas", "Salin", "Info pesan"}
	if msg.Revoked {
		items = items[2:]
	}
	m.popup = &popup{x: x, y: y, items: items, menu: true, msg: msg}
	m.place()
}

// place menggeser popup supaya tidak keluar layar.
func (m *model) place() {
	p := m.popup
	p.x = max(0, min(p.x, m.w-p.width()))
	p.y = max(0, min(p.y, m.h-1-len(p.items)-2))
}

func (m *model) popupKey(s string) tea.Cmd {
	p := m.popup
	switch {
	case !p.menu || s == "esc" || s == "q":
		m.popup = nil
	case s == "j" || s == "down":
		p.at = min(p.at+1, len(p.items)-1)
	case s == "k" || s == "up":
		p.at = max(p.at-1, 0)
	case s == "enter":
		m.act(p.items[p.at])
	}
	return nil
}

func (m *model) act(item string) {
	p := m.popup
	m.popup = nil
	switch item {
	case "Balas":
		m.reply = p.msg
		m.startWriting()
		m.settle()
	case "Salin":
		text := book.Clean(p.msg.Text)
		if text == "" {
			text = book.Body(p.msg)
		}
		m.copyText(text)
	case "Info pesan":
		m.popup = &popup{x: p.x, y: p.y, items: m.info(p.msg)}
		m.place()
	}
}

func (m *model) copyText(s string) {
	if err := m.copy(s); err != nil {
		m.fail(fmt.Errorf("gagal menyalin: %w", err))
		return
	}
	m.notice = "Disalin"
}

// --- blok teks

// selecting: titik awal saja belum dihitung memblok, karena setiap klik juga menaruh titik awal.
func (m *model) selecting() bool {
	b := m.block
	return b != nil && (b.fromLine != b.toLine || b.fromCol != b.toCol)
}

func (m *model) unblock() {
	was := m.selecting()
	m.block = nil
	if was {
		m.reload()
	}
}

func (m *model) drag(e tea.MouseMotionMsg) {
	if m.block == nil || e.Button != tea.MouseLeft {
		return
	}
	y := min(max(e.Y-1, 0), m.bodyH()-1)
	m.block.toLine = min(max(m.top+y, 0), len(m.lines)-1)
	m.block.toCol = max(0, e.X-m.paneX()-1)
}

// cols mengembalikan kolom yang diblok di satu baris, to tidak ikut. Indentasi tidak pernah ikut.
func (m *model) cols(at int) (from, to int) {
	b := *m.block
	if b.toLine < b.fromLine || b.toLine == b.fromLine && b.toCol < b.fromCol {
		b = block{b.toLine, b.toCol, b.fromLine, b.fromCol}
	}
	if at < b.fromLine || at > b.toLine {
		return 0, 0
	}
	l := m.lines[at]
	from, to = l.pad, ansi.StringWidth(l.text)
	if at == b.fromLine {
		from = max(from, b.fromCol)
	}
	if at == b.toLine {
		to = min(to, b.toCol+1)
	}
	return from, max(from, to)
}

func (m *model) blocked() string {
	var out []string
	for i, l := range m.lines {
		if i >= min(m.block.fromLine, m.block.toLine) && i <= max(m.block.fromLine, m.block.toLine) {
			from, to := m.cols(i)
			out = append(out, strings.TrimRight(ansi.Strip(ansi.Cut(l.text, from, to)), " "))
		}
	}
	return strings.Join(out, "\n")
}

// --- mouse

func (m *model) click(e tea.MouseClickMsg) tea.Cmd {
	m.notice = ""
	m.unblock()
	if p := m.popup; p != nil {
		at := e.Y - p.y - 1
		if p.menu && e.Button == tea.MouseLeft && e.X >= p.x && e.X < p.x+p.width() && at >= 0 && at < len(p.items) {
			m.act(p.items[at])
			return nil
		}
		m.popup = nil
		if e.Button != tea.MouseRight {
			return nil // klik di luar cuma menutup
		}
	}
	y := e.Y - 1 // baris pertama judul
	if y < 0 || y >= m.h-2 {
		return nil
	}
	if m.overList(e.X) {
		if at := y + m.listTop; e.Button == tea.MouseLeft && at < len(m.rows) {
			m.input.Blur()
			m.cur, m.focus = m.rows[at].id, onList
			m.enter()
		}
		return nil
	}
	if m.searching {
		if at := y + m.hitTop; e.Button == tea.MouseLeft && at < len(m.hits) {
			m.jump(m.hits[at])
		}
		return nil
	}
	if m.chat == "" {
		return nil
	}
	if y >= m.bodyH() {
		if e.Button == tea.MouseLeft {
			m.startWriting()
		}
		return nil
	}
	at := m.top + y
	if at >= len(m.lines) || m.lines[at].msg < 0 {
		return nil
	}
	m.sel = m.msgs[m.lines[at].msg].ID
	switch e.Button {
	case tea.MouseRight:
		m.openMenu(e.X, e.Y)
	case tea.MouseLeft:
		m.input.Blur()
		m.focus = onChat
		col := max(0, e.X-m.paneX()-1)
		m.block = &block{at, col, at, col}
	}
	return nil
}

func (m *model) overList(x int) bool {
	if m.wide() {
		return x < listW
	}
	return m.focus == onList
}

func (m *model) wheel(e tea.MouseWheelMsg) {
	n := map[tea.MouseButton]int{tea.MouseWheelUp: -3, tea.MouseWheelDown: 3}[e.Button]
	m.popup = nil
	switch {
	case m.overList(e.X):
		m.listTop = max(0, min(m.listTop+n, len(m.rows)-(m.h-2)))
	case m.searching:
		m.hitTop = max(0, min(m.hitTop+n, len(m.hits)-(m.h-2)))
	default:
		m.scroll(n)
	}
}
