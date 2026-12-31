// Package tui adalah tampilan layar penuh. Semua yang butuh koneksi datang lewat Backend.
package tui

import (
	"context"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strings"
	"sync"
	"time"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textarea"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"github.com/atotto/clipboard"
	"github.com/charmbracelet/x/ansi"

	"whatsli/internal/book"
	"whatsli/internal/media"
	"whatsli/internal/store"
)

const (
	page      = 100 // pesan yang ada di memori
	maxHits   = 200
	maxText   = 65536
	maxStory  = 700
	idleAfter = 5 * time.Second

	// Batas dari WhatsApp. Lewat dari ini perubahannya diabaikan oleh penerima.
	editWindow   = 15 * time.Minute
	revokeWindow = 60 * time.Hour

	// Halaman di menu kiri. Daftar chat adalah yang kosong.
	rowStatus  = "status"
	rowArsip   = "arsip" // dibuka dari baris di daftar chat, bukan dari menunya
	rowGrup    = "grup"
	rowKontak  = "kontak"
	rowSetelan = "setelan"
	rowTentang = "tentang"
	rowKeluar  = "keluar"

	rowSeen     = "lihat" // baris daftar yang bukan chat
	rowReceipts = "centang"
	rowPhoto    = "foto"
	rowName     = "nama"
	rowInfo     = "info"
)

type Backend struct {
	DB       *store.DB
	Names    func() (map[string]string, error)
	Send     func(chat, text, replyTo string) error
	MarkRead func(chat, upto string, notify bool) error // upto: pesan terakhir yang dilihat, kosong berarti semua. notify: orangnya diberi tahu
	Online   func() bool

	Receipts bool                // orang tahu kalau pesannya kita baca
	Seen     bool                // orang tahu kalau statusnya kita lihat
	SetSeen  func(on bool) error // menyimpan pilihan Seen

	SetReceipts func(on bool) error
	Version     string

	Me      string // JID kita sendiri
	React   func(chat, id, emoji string) error
	Pin     func(chat, id string, d time.Duration) error
	Star    func(chat, id string, on bool) error
	Edit    func(chat, id, text string) error
	Delete  func(chat, id string, everyone bool) error
	Forward func(chat, id, to string) error

	SendFile func(chat, replyTo string, o Outgoing) error
	PickFile func() (path string, err error) // kosong kalau batal

	About     func(chat string) (store.About, error)
	Rename    func(chat, name string) error
	SetMember func(chat, who string, in bool) error // who: Addr dari anggota, atau JID orang yang mau ditambahkan
	Leave     func(chat string) error

	Media    func(chat, id string) (store.Media, error)                                    // keterangan filenya, tanpa mengunduh
	Fetch    func(ctx context.Context, chat, id string, ask bool) (path string, err error) // mengunduh file di satu pesan. ask: boleh minta ke HP kalau sudah hilang dari server
	SaveFile func(chat, id string) (path string, err error)                                // menyimpannya ke folder Downloads
	Notify   func(title, body string)

	Avatar   func(ctx context.Context, jid string, full bool) (path string, err error) // foto profil, kosong kalau tidak ada
	SetName  func(name string) error
	SetInfo  func(text string) error
	SetPhoto func(path string) error // kosong berarti dihapus
}

type (
	reloadMsg struct{} // ada data baru atau koneksi berubah
	sentMsg   struct {
		chat, text string
		reply      store.Message
		file       *Outgoing // nil untuk pesan teks. Kalau ada, text adalah caption-nya
		err        error
	}
	markedMsg   struct{ err error }
	incomingMsg store.Message
	doneMsg     struct { // satu aksi dari menu pesan sudah selesai
		err        error
		chat, text string // teks yang dikembalikan ke kotak tulis kalau gagal
		note       string // yang ditampilkan kalau berhasil
	}
)

type focus int

const (
	onList focus = iota
	onChat
	onInput
	onQuery
	onHits
	onAbout
)

type row struct {
	id, name, when string
	text           string // baris kedua
	unread         int
	pinned         bool
	face           string // JID yang foto profilnya dipasang, kosong kalau barisnya bukan orang atau grup
	ring           int    // jumlah status, digambar sebagai cincin di sekeliling fotonya
}

type item struct {
	label string
	run   func() tea.Cmd // nil berarti cuma menutup popup
}

type popup struct {
	x, y  int
	items []item
	menu  bool // item bisa dipilih
	at    int
}

// block adalah teks yang diblok pakai mouse. Posisinya baris di lines dan kolom di dalam baris itu.
type block struct{ fromLine, fromCol, toLine, toCol int }

type model struct {
	Backend
	copy   func(string) error
	shift  func() bool
	vscode bool // jalan di terminal VS Code
	book   book.Book
	online bool
	w, h   int
	full   int // tinggi layar, m.h dikurangi bingkai
	focus  focus
	popup  *popup
	notice string

	rows    []row
	cur     string // baris yang ditunjuk
	listTop int
	folder  string         // halaman menu kiri yang tampil di daftar
	counts  map[string]int // yang belum dibaca per halaman
	stories []store.Chat   // orang yang punya status

	chat    string
	msgs    []store.Message
	skip    int // jumlah pesan yang lebih baru dari msgs
	lines   []line
	top     int
	follow  bool   // menempel di pesan terbaru
	sel     string // ID pesan yang dipilih
	block   *block
	player  *player
	painted image.Rectangle // video yang sedang tergambar langsung di layar

	pics     map[string]*pic // gambar di chat yang terbuka, menurut ID pesannya
	picCtx   context.Context // selesai waktu pindah chat
	stopPics context.CancelFunc
	loading  int // unduhan yang sedang jalan
	loaders  sync.WaitGroup

	faces  map[string]*face       // foto profil, menurut JID
	tiles  map[string]image.Image // yang sudah dibulatkan, lihat tile
	facing bool                   // satu foto profil sedang diambil
	self   *store.About           // profil kita sendiri, nil kalau belum dimuat

	shown  time.Duration // status yang terbuka sudah tampil selama ini
	paused bool

	frames       func(ctx context.Context, path string, fps, w, h int, show func(*image.NRGBA)) error
	sound        func(ctx context.Context, path string) error
	cellW, cellH int               // ukuran satu huruf dalam piksel
	protocol     tea.ImageProtocol // cara terminalnya menggambar

	input  textarea.Model
	drafts map[string]string
	reply  store.Message // ID kosong berarti tidak membalas
	attach *attachment   // file yang mau dikirim
	about  *about        // halaman detail yang menutupi isi chat

	question string // isian satu baris yang sedang terbuka di tempat judul, kosong kalau tidak ada
	answer   func(string) tea.Cmd
	before   focus // yang aktif sebelum isiannya dibuka

	picking bool          // jendela pilih file sedang terbuka
	editing store.Message // ID kosong berarti tidak mengedit. Selama mengedit, drafnya disimpan di drafts
	forward store.Message // pesan yang sedang dipilihkan tujuannya
	outbox  []sentMsg     // dikirim satu per satu supaya urutannya tidak tertukar
	leaving bool

	searching bool
	query     textinput.Model
	hits      []store.Message
	hit       int
	hitTop    int
	noHits    string

	blurred bool
	frame   int // nomor gambar ornamen yang bergerak
	ticking bool
	after   func(time.Duration, func(time.Time) tea.Msg) tea.Cmd
	marking bool
	idle    *time.Timer // mengembalikan sisa memori ke Windows setelah kegiatan berhenti
}

func newModel(b Backend) (*model, error) {
	m := &model{Backend: b, copy: clipboard.WriteAll, shift: shiftHeld, vscode: os.Getenv("TERM_PROGRAM") == "vscode", drafts: map[string]string{}, input: newInput(), query: newQuery(),
		frames: media.Frames, sound: media.Sound, cellW: 10, cellH: 20, protocol: tea.ImageProtocolHalfBlocks, idle: time.AfterFunc(idleAfter, debug.FreeOSMemory),
		faces: map[string]*face{}, tiles: map[string]image.Image{}, after: tea.Tick}
	m.forgetPics()
	return m, m.refresh()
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
	s.Focused.Selection, s.Blurred.Selection = pick, pick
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

func (m *model) Init() tea.Cmd { return tea.Batch(tea.RequestImageSupport, clock()) }

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg.(type) { // yang rutin tidak dihitung sebagai kegiatan
	case clockMsg:
		m.retryFaces()
		return m, tea.Batch(clock(), m.loadFace())
	case tickMsg:
		m.ticking = false
		m.frame++
		return m, tea.Batch(m.step(), m.mark(), m.wipe(), m.load(), m.tick())
	}
	m.idle.Reset(idleAfter)
	var cmd tea.Cmd
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.resize(msg.Width, msg.Height)
		m.popup = nil
		m.write(nil)
		m.layout(m.anchor(m.top))
		m.layoutAbout()
		m.reveal()
		if m.about != nil {
			cmd = m.loadPhoto()
		}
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
	case doneMsg:
		m.reload()
		if msg.err != nil {
			m.fail(msg.err)
			m.giveBack(msg.chat, msg.text)
			break
		}
		if msg.note != "" {
			m.notice = oneLine(book.Clean(msg.note))
		}
		if m.about != nil { // yang barusan diubah mungkin grupnya
			cmd = m.loadAbout()
		}
		if m.folder == rowSetelan { // atau profil sendiri
			m.setFace(m.Me, nil)
			cmd = tea.Batch(cmd, m.loadSelf())
		}
	case aboutMsg:
		m.showAbout(msg)
	case tea.ImageSupportMsg:
		m.cellW, m.cellH, m.protocol = msg.CellWidth, msg.CellHeight, msg.Protocol
		if m.vscode { // di sini foto pernah kosong padahal blok warna muncul, dan fitur gambarnya memang mati secara bawaan
			m.protocol = tea.ImageProtocolHalfBlocks
		}
		m.forgetPics() // ukuran gambarnya ikut berubah
		m.layout(m.anchor(m.top))
	case picMsg:
		m.loaded(msg)
	case faceMsg:
		m.gotFace(msg)
	case photoMsg:
		m.gotPhoto(msg)
	case selfMsg:
		m.gotSelf(msg)
	case photoPickedMsg:
		m.photoPicked(msg)
	case playMsg:
		cmd = m.played(msg)
	case pickedMsg:
		m.picking = false
		if m.fail(msg.err); msg.path != "" && msg.chat == m.chat {
			m.attachFile(msg.path, "")
		}
	case tea.PasteMsg:
		msg.Content = strings.ReplaceAll(msg.Content, "\x00", "") // konsol bawaan Windows menyelipkannya sebelum huruf besar
		if path, ok := dropped(msg.Content); ok && m.paneShown() && m.popup == nil && m.editing.ID == "" {
			m.attachFile(path, msg.Content)
		} else {
			cmd = m.write(msg)
		}
	case incomingMsg:
		m.notify(store.Message(msg))
	case tea.MouseClickMsg:
		cmd = m.click(msg)
	case tea.MouseReleaseMsg:
		cmd = m.release(msg)
	case tea.MouseMotionMsg:
		m.drag(msg)
	case tea.MouseWheelMsg:
		m.wheel(msg)
	case tea.KeyPressMsg:
		cmd = m.key(msg)
	default:
		cmd = m.write(msg)
	}
	return m, tea.Batch(cmd, m.mark(), m.wipe(), m.load(), m.loadFace(), m.tick())
}

func (m *model) fail(err error) {
	if err != nil {
		m.notice = strings.Join(strings.Fields(book.Clean(err.Error())), " ")
	}
}

// --- data

func (m *model) refresh() (err error) {
	was := m.online
	if m.online = m.Online(); m.online && !was {
		m.retryFaces()
	}
	if m.book, err = book.Open(m.DB, m.Names); err != nil {
		return err
	}
	if m.stories, err = m.DB.Stories(); err != nil {
		return err
	}
	m.buildRows()
	return nil
}

func (m *model) buildRows() {
	at := m.curIndex()
	m.rows, m.counts = nil, map[string]int{}
	archived := 0
	for _, c := range m.stories {
		m.counts[rowStatus] += c.Unread
	}
	for _, c := range m.book.Chats {
		group := strings.HasSuffix(c.JID, "@g.us")
		if c.Archived {
			m.counts[rowArsip] += c.Unread
			archived++
		} else {
			m.counts[""] += c.Unread
		}
		if m.folder == "" && !c.Archived || m.folder == rowArsip && c.Archived || m.folder == rowGrup && group {
			m.rows = append(m.rows, row{id: c.JID, face: c.JID, name: m.book.Name(c.JID), when: short(c.LastTS), text: m.preview(c), unread: c.Unread, pinned: c.Pinned})
		}
	}
	switch m.folder {
	case "":
		if archived > 0 {
			m.rows = slices.Insert(m.rows, 0, row{id: rowArsip, name: "Arsip", text: fmt.Sprintf("%d chat", archived), unread: m.counts[rowArsip]})
		}
	case rowKontak:
		m.rows = m.contacts()
	case rowSetelan:
		m.rows = append(m.profileRows(), m.receiptsRow(), m.seenRow())
	case rowStatus:
		own := row{id: store.Story + m.Me, face: m.Me, name: "Status gw", text: "tulis atau lihat status sendiri"}
		var fresh, seen []row
		for _, c := range m.stories {
			if c.JID == own.id {
				own.when, own.ring = short(c.LastTS), c.Count
				continue
			}
			jid := strings.TrimPrefix(c.JID, store.Story)
			r := row{id: c.JID, face: jid, ring: c.Count, name: m.book.Name(jid), when: short(c.LastTS), unread: c.Unread}
			if r.text = fmt.Sprintf("%d status, sudah dilihat", c.Count); c.Unread == 0 {
				seen = append(seen, r)
				continue
			}
			r.text = fmt.Sprintf("%d status, %d baru", c.Count, c.Unread)
			fresh = append(fresh, r)
		}
		m.rows = append(slices.Concat([]row{own}, fresh, seen), m.seenRow())
	}
	if m.curIndex() >= 0 {
		return
	}
	m.cur = ""
	if len(m.rows) > 0 { // chat-nya pindah dari atau ke arsip
		if at = max(at, 0); m.rows[0].id == rowArsip {
			at = max(at, 1)
		}
		m.cur = m.rows[min(at, len(m.rows)-1)].id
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
	if m.marking || m.blurred || !m.online || !m.follow || !m.paneShown() || m.unread() == 0 || m.isStory() && !m.unseen() {
		return nil
	}
	m.marking = true
	chat, upto, notify := m.chat, "", m.Receipts
	if m.isStory() { // cuma yang sudah tampil
		upto, notify = m.sel, m.Seen
	}
	return func() tea.Msg { return markedMsg{m.MarkRead(chat, upto, notify)} }
}

// unread adalah jumlah pesan yang belum dibaca di chat yang terbuka.
func (m *model) unread() int {
	for _, list := range [][]store.Chat{m.book.Chats, m.stories} {
		for _, c := range list {
			if c.JID == m.chat {
				return c.Unread
			}
		}
	}
	return 0
}

// isStory: yang terbuka adalah status seseorang, bukan chat.
func (m *model) isStory() bool { return strings.HasPrefix(m.chat, store.Story) }

// --- daftar chat

func (m *model) move(n int) {
	if len(m.rows) == 0 {
		return
	}
	m.cur = m.rows[min(max(m.curIndex()+n, 0), len(m.rows)-1)].id
	m.reveal()
}

// reveal menggulir daftar supaya baris yang ditunjuk kelihatan.
func (m *model) reveal() { m.listTop = follow(m.listTop, m.curIndex(), m.listN(), len(m.rows)) }

func follow(top, at, height, n int) int {
	top = min(max(top, at-height+1), at)
	return max(0, min(top, n-height))
}

// setFolder membuka satu halaman daftar. Yang ditunjuk chat yang sedang terbuka, atau baris pertama.
func (m *model) setFolder(name string) {
	m.folder, m.rows, m.cur, m.listTop = name, nil, m.chat, 0
	m.buildRows()
	m.reveal()
}

func (m *model) toggleSeen() {
	if err := m.SetSeen(!m.Seen); err != nil {
		m.fail(err)
		return
	}
	m.Seen = !m.Seen
	m.notice = "Orang tidak tahu kalau statusnya dilihat"
	if m.Seen {
		m.notice = "Orang tahu kalau statusnya dilihat"
	}
	m.buildRows()
}

func (m *model) enter() tea.Cmd {
	switch m.cur {
	case "":
	case rowArsip:
		return m.goTo(rowArsip, false)
	case rowPhoto:
		return m.photoMenu()
	case rowName, rowInfo:
		switch {
		case m.self == nil: // belum termuat, jadi isi lamanya belum diketahui
			return m.loadSelf()
		case m.cur == rowName:
			return m.askProfile("Nama", m.self.Name, maxName, m.SetName)
		}
		return m.askProfile("Info", m.self.Text, maxInfo, m.SetInfo)
	case rowSeen:
		m.toggleSeen()
	case rowReceipts:
		if err := m.SetReceipts(!m.Receipts); err != nil {
			m.fail(err)
			return nil
		}
		m.Receipts = !m.Receipts
		m.buildRows()
	default:
		if m.forward.ID != "" {
			m.confirmForward(m.cur)
			return nil
		}
		m.open(m.cur)
	}
	return nil
}

func (m *model) open(chat string) {
	m.about, m.question = nil, ""
	m.stopSearch()
	m.focus = onChat
	m.input.Blur()
	m.forward = store.Message{}
	if chat == m.chat {
		return
	}
	m.stopEdit()
	if m.chat != "" {
		m.drafts[m.chat] = m.input.Value()
	}
	m.chat, m.msgs, m.lines, m.sel, m.reply = chat, nil, nil, "", store.Message{}
	m.attach = nil // jangan sampai terkirim ke chat yang salah
	m.forgetPics()
	m.hint()
	m.setInput(m.drafts[chat])
	m.bottom()
	if m.isStory() {
		m.startStory()
	}
}

// closeChat kembali ke layar yang kosong.
func (m *model) closeChat() {
	m.stopPlayer()
	m.open("")
	m.focus = onList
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
	m.see(at)
}

// see menggulir secukupnya supaya pesan ke-at kelihatan.
func (m *model) see(at int) {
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

const readOnly = "status orang cuma bisa dilihat"

func (m *model) startWriting() {
	if m.chat == "" {
		return
	}
	if !m.canWrite() {
		m.notice = readOnly
		return
	}
	m.about, m.question = nil, ""
	m.stopSearch()
	m.forward = store.Message{}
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
	if m.isStory() { // disusun setinggi ruangnya
		m.layoutStory()
		return
	}
	if m.follow {
		m.top = len(m.lines)
	}
	m.clamp()
}

func (m *model) submit() tea.Cmd {
	text := strings.TrimRight(m.input.Value(), " \n")
	if m.attach == nil && m.editing.ID == "" {
		if path, ok := dropped(text); ok {
			m.setInput("")
			m.attachFile(path, text)
			return nil
		}
	}
	if m.attach == nil && strings.TrimSpace(text) == "" {
		return nil
	}
	limit := maxText
	if m.isStory() {
		limit = maxStory
	}
	if len([]rune(text)) > limit {
		m.notice = fmt.Sprintf("Terlalu panjang, maksimal %d karakter", limit)
		return nil
	}
	if old := m.editing; old.ID != "" {
		m.stopEdit()
		if text == old.Text {
			return nil
		}
		return m.perform(text, func() error { return m.Edit(old.Chat, old.ID, text) })
	}
	if m.attach != nil {
		m.askFile(text)
		return nil
	}
	if m.isStory() { // yang melihat jauh lebih banyak daripada satu chat, jadi tanya dulu
		m.ask(item{"Pasang, kelihatan ke kontak", func() tea.Cmd { return m.post(text, nil) }}, item{label: "Batal"})
		return nil
	}
	return m.post(text, nil)
}

func (m *model) post(text string, file *Outgoing) tea.Cmd {
	m.outbox = append(m.outbox, sentMsg{chat: m.chat, text: text, reply: m.reply, file: file})
	m.reply, m.attach = store.Message{}, nil
	m.hint()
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
		if next.file == nil {
			next.err = m.Send(next.chat, next.text, next.reply.ID)
		} else if err := m.SendFile(next.chat, next.reply.ID, *next.file); err != nil {
			next.err = fmt.Errorf("%s: %w", filepath.Base(next.file.Path), err)
		}
		return next
	}
}

// finished mengembalikan teks yang gagal terkirim ke kotak tulis chat-nya.
func (m *model) finished(s sentMsg) tea.Cmd {
	m.outbox = m.outbox[1:]
	m.reload()
	if s.err != nil {
		m.fail(s.err)
		m.giveBack(s.chat, s.text)
		if s.chat == m.chat && m.reply.ID == "" && m.editing.ID == "" {
			m.reply = s.reply
			if s.file != nil && m.attach == nil { // caption-nya jangan sampai terkirim sendirian
				m.attach, _ = newAttachment(s.file.Path, "")
				m.hint()
			}
			m.settle()
		}
	}
	if len(m.outbox) == 0 {
		return nil
	}
	return m.sendNext()
}

// giveBack menaruh teks di depan draf, supaya tidak ada tulisan yang hilang.
func (m *model) giveBack(chat, text string) {
	if text == "" {
		return
	}
	if chat == m.chat && m.editing.ID == "" {
		m.setInput(strings.TrimRight(text+"\n"+m.input.Value(), "\n"))
		return
	}
	m.drafts[chat] = strings.TrimRight(text+"\n"+m.drafts[chat], "\n")
}

func (m *model) startEdit(x store.Message) {
	m.stopEdit()
	m.drafts[m.chat] = m.input.Value()
	m.editing, m.reply = x, store.Message{}
	m.startWriting()
	m.setInput(x.Text)
}

func (m *model) stopEdit() {
	if m.editing.ID != "" {
		m.editing = store.Message{}
		m.setInput(m.drafts[m.chat])
	}
}

// --- pencarian

func (m *model) startSearch() {
	m.about, m.question = nil, ""
	m.searching, m.hits, m.noHits, m.focus = true, nil, "", onQuery
	m.forward = store.Message{}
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

// visit membuka chat dan menyorotnya di daftar, walau tempatnya di arsip. Chat baru belum ada di daftar.
func (m *model) visit(chat string) {
	listed := func() bool { return slices.ContainsFunc(m.rows, func(r row) bool { return r.id == chat }) }
	for _, folder := range []string{"", rowArsip} {
		if !listed() && slices.ContainsFunc(m.book.Chats, func(c store.Chat) bool { return c.JID == chat && c.Archived == (folder == rowArsip) }) {
			m.setFolder(folder)
		}
	}
	if listed() {
		m.cur = chat
		m.reveal()
	}
	m.open(chat)
}

// jump membuka chat tepat di pesan hasil pencarian.
func (m *model) jump(to store.Message) {
	m.visit(to.Chat)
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
			m.stopEdit()
			m.input.Blur()
			m.reply, m.attach, m.focus = store.Message{}, nil, onChat
			m.hint()
			m.settle()
			return nil
		case "pgup", "pgdown":
			m.pageKey(s)
			return nil
		case "ctrl+o":
			return m.pickFile()
		}
		return m.write(k)
	case onQuery:
		switch s {
		case "enter":
			if m.question != "" {
				return m.answer(strings.TrimSpace(m.query.Value()))
			}
			m.search()
			return nil
		case "esc":
			if m.question != "" {
				m.closePrompt()
			} else {
				m.stopSearch()
			}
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
			return m.enter()
		case "esc":
			if m.forward.ID != "" {
				m.forward, m.focus = store.Message{}, onChat
			} else if m.folder != "" {
				m.setFolder("")
			}
		case "pgup":
			m.move(-m.listN())
		case "pgdown":
			m.move(m.listN())
		case "tab":
			return m.turn(1)
		case "shift+tab":
			return m.turn(-1)
		case "c":
			return m.goTo(rowKontak, false)
		case "s":
			return m.goTo(rowSetelan, false)
		default:
			m.move(step)
		}
	case onChat:
		if m.isStory() {
			switch s {
			case "left", "up", "k":
				return m.turnStory(-1)
			case "right", "down", "j":
				return m.turnStory(1)
			case "space":
				m.pauseStory()
				return nil
			case "esc":
				m.closeChat()
				return nil
			}
		}
		switch s {
		case "esc":
			m.focus = onList
		case "G", "end":
			m.bottom()
		case "f":
			return m.pickFile()
		case "d":
			return m.openAbout()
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
	case onAbout:
		return m.aboutKey(s)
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
		x, y = m.paneX()+6, m.sy(max(first-m.top, 0)+2)
	}
	m.show(x, y, 0, m.actions(x, y, msg)...)
}

// show membuka menu di layar, di x, y dengan baris ke-at tersorot, digeser supaya tidak keluar layar.
func (m *model) show(x, y, at int, items ...item) {
	p := &popup{items: items, menu: true, at: at}
	p.x = max(0, min(x, m.w-p.width()))
	p.y = max(0, min(y, m.full-1-len(p.items)-2))
	m.popup = p
}

// actions menyusun menu satu pesan. x, y dipakai lagi untuk menu lanjutannya.
func (m *model) actions(x, y int, msg store.Message) []item {
	act := func(fn func() error) func() tea.Cmd {
		return func() tea.Cmd { return m.perform("", fn) }
	}
	sub := func(at int, items ...item) func() tea.Cmd {
		return func() tea.Cmd { m.show(x, y, at, items...); return nil }
	}
	chat, id, age := msg.Chat, msg.ID, time.Since(time.Unix(msg.TS, 0))
	info := item{"Info pesan", func() tea.Cmd {
		var lines []item
		for _, s := range m.info(msg) {
			lines = append(lines, item{label: s})
		}
		m.show(x, y, 0, lines...)
		m.popup.menu = false
		return nil
	}}
	copyIt := item{"Salin", func() tea.Cmd {
		text := book.Clean(msg.Text)
		if text == "" {
			text = book.Body(msg)
		}
		m.copyText(text)
		return nil
	}}
	forMe := item{"Hapus untuk gw saja", act(func() error { return m.Delete(chat, id, false) })}
	cancel := item{label: "Batal"}
	switch {
	case msg.Revoked:
		return []item{info, {"Hapus", sub(1, forMe, cancel)}}
	case msg.FromMe && msg.Status == store.StatusPending:
		return []item{info, copyIt}
	case msg.FromMe && msg.Status == store.StatusFailed: // cuma ada di sini
		return []item{info, copyIt, {"Hapus", forMe.run}}
	}

	var out []item
	if opens(msg.Kind) && !m.isStory() { // status sudah tampil besar dan jalan sendiri
		label := "Buka"
		if m.player != nil && m.player.id == id {
			label = "Tutup"
		}
		out = append(out, item{label, func() tea.Cmd { return m.toggle(msg) }})
	}
	save := item{"Simpan ke Downloads", func() tea.Cmd { return m.save(msg) }}
	forAll := item{"Hapus untuk semua orang", act(func() error { return m.Delete(chat, id, true) })}
	if m.isStory() {
		if out = append(out, info, copyIt); opens(msg.Kind) {
			out = append(out, save)
		}
		if msg.FromMe {
			out = append(out, item{"Hapus", sub(1, forAll, cancel)})
		}
		return out
	}
	out = append(out, info, item{"Balas", func() tea.Cmd {
		m.stopEdit()
		m.reply = msg
		m.startWriting()
		m.settle()
		return nil
	}}, copyIt)
	if opens(msg.Kind) || msg.Kind == "doc" {
		out = append(out, save)
	}
	if msg.FromMe && msg.Kind == "text" && age < editWindow {
		out = append(out, item{"Edit", func() tea.Cmd { m.startEdit(msg); return nil }})
	}

	var emojis []item
	for _, e := range []string{"👍", "❤️", "😂", "😮", "😢", "🙏"} {
		emojis = append(emojis, item{e, act(func() error { return m.React(chat, id, e) })})
	}
	if rs, err := m.DB.Reactions(chat, id); err == nil && slices.ContainsFunc(rs, func(r store.Reaction) bool { return r.Sender == m.Me }) {
		emojis = append(emojis, item{"Cabut reaksi", act(func() error { return m.React(chat, id, "") })})
	}
	out = append(out, item{"React", sub(0, emojis...)}, item{"Teruskan", func() tea.Cmd {
		m.stopEdit()
		m.input.Blur()
		if m.folder == rowStatus || m.folder == rowSetelan {
			m.setFolder("")
		}
		m.forward, m.focus = msg, onList
		return nil
	}})

	if msg.PinnedUntil > time.Now().Unix() {
		out = append(out, item{"Lepas sematan", act(func() error { return m.Pin(chat, id, 0) })})
	} else {
		var spans []item
		for _, d := range []int{1, 7, 30} {
			label := fmt.Sprintf("%d hari", d)
			if d == 1 {
				label = "24 jam"
			}
			spans = append(spans, item{label, act(func() error { return m.Pin(chat, id, time.Duration(d)*24*time.Hour) })})
		}
		out = append(out, item{"Sematkan", sub(0, spans...)})
	}
	star := "Bintang"
	if msg.Starred {
		star = "Hapus bintang"
	}
	out = append(out, item{star, act(func() error { return m.Star(chat, id, !msg.Starred) })})

	remove := []item{forMe, cancel}
	if msg.FromMe && age < revokeWindow {
		remove = slices.Insert(remove, 0, forAll)
	}
	return append(out, item{"Hapus", sub(len(remove)-1, remove...)}) // yang tersorot Batal
}

// perform menjalankan satu aksi di belakang layar. text dikembalikan ke kotak tulis kalau gagal.
func (m *model) perform(text string, fn func() error) tea.Cmd {
	chat := m.chat
	return func() tea.Msg { return doneMsg{err: fn(), chat: chat, text: text} }
}

func (m *model) confirmForward(to string) {
	msg := m.forward
	m.show(m.listX()+2, m.sy((m.curIndex()-m.listTop+1)*m.pitch()+1), 0, item{"Teruskan ke " + ansi.Truncate(m.book.Name(to), 40, "…"), func() tea.Cmd {
		m.forward, m.focus = store.Message{}, onChat
		return m.perform("", func() error { return m.Forward(msg.Chat, msg.ID, to) })
	}}, item{label: "Batal"})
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
		return m.choose(p.at)
	}
	return nil
}

func (m *model) choose(at int) tea.Cmd {
	run := m.popup.items[at].run
	m.popup = nil
	if run == nil {
		return nil
	}
	return run()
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
	y := min(max(e.Y-m.sy(1), 0), m.bodyH()-1)
	m.block.toLine = min(max(m.top+y, 0), len(m.lines)-1)
	m.block.toCol = max(0, e.X-m.paneX()-1)
}

// cols mengembalikan kolom yang diblok di satu baris, to tidak ikut. Indentasi tidak pernah ikut.
func (m *model) cols(at int) (from, to int) {
	b := *m.block
	if b.toLine < b.fromLine || b.toLine == b.fromLine && b.toCol < b.fromCol {
		b = block{b.toLine, b.toCol, b.fromLine, b.fromCol}
	}
	l := m.lines[at]
	if at < b.fromLine || at > b.toLine || l.pic != nil || l.skip {
		return 0, 0
	}
	from, to = l.pad, l.end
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
		if i >= min(m.block.fromLine, m.block.toLine) && i <= max(m.block.fromLine, m.block.toLine) && l.pic == nil && !l.skip {
			from, to := m.cols(i)
			out = append(out, strings.TrimRight(ansi.Strip(ansi.Cut(l.text, from, to)), " "))
		}
	}
	return strings.Join(out, "\n")
}

// --- mouse

func (m *model) click(e tea.MouseClickMsg) tea.Cmd {
	leaving := m.leaving
	m.notice, m.leaving = "", false
	m.unblock()
	if p := m.popup; p != nil {
		at := e.Y - p.y - 1
		if p.menu && e.Button == tea.MouseLeft && e.X >= p.x && e.X < p.x+p.width() && at >= 0 && at < len(p.items) {
			return m.choose(at)
		}
		m.popup = nil
		if e.Button != tea.MouseRight {
			return nil // klik di luar cuma menutup
		}
	}
	if e.X < m.railW() {
		if e.Button == tea.MouseLeft {
			return m.clickRail(e.Y, leaving)
		}
		return nil
	}
	y := m.cy(e.Y)
	if y < 0 {
		return nil
	}
	y-- // baris pertama judul
	if y == -1 && e.Button == tea.MouseLeft && !m.overList(e.X) && !m.searching && m.focus != onQuery {
		return m.openAbout()
	}
	if y < 0 {
		if m.folder == rowArsip && e.Button == tea.MouseLeft && m.overList(e.X) {
			m.setFolder("")
		}
		return nil
	}
	if m.overList(e.X) {
		if at := y/m.pitch() + m.listTop; y/m.pitch() < m.listN() && e.Button == tea.MouseLeft && at < len(m.rows) {
			m.input.Blur()
			m.closePrompt()
			m.cur, m.focus = m.rows[at].id, onList
			return m.enter()
		}
		return nil
	}
	m.forward = store.Message{}
	if m.searching {
		if at := y + m.hitTop; e.Button == tea.MouseLeft && at < len(m.hits) {
			m.jump(m.hits[at])
		}
		return nil
	}
	if m.chat == "" {
		return nil
	}
	if m.about != nil {
		return m.clickAbout(y, e.Button)
	}
	if y >= m.bodyH() {
		if y == m.bodyH() && e.Button == tea.MouseLeft && m.overButton(e.X) {
			return m.pickFile()
		}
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

// release membuka file di pesan yang diklik, kecuali kliknya dipakai untuk memblok teks.
func (m *model) release(e tea.MouseReleaseMsg) tea.Cmd {
	if e.Button != tea.MouseLeft || m.block == nil || m.selecting() {
		return nil
	}
	m.block = nil
	if m.isStory() { // seperti di HP: sepertiga kiri mundur, sisanya maju
		if e.X < m.paneX()+m.paneW()/3 {
			return m.turnStory(-1)
		}
		return m.turnStory(1)
	}
	x, ok := m.selected()
	switch {
	case ok && opens(x.Kind) && !x.Revoked:
		return m.toggle(x)
	case ok && x.Kind == "doc" && !x.Revoked:
		m.notice = "Klik kanan lalu Simpan ke Downloads untuk mengambil file ini"
	}
	return nil
}

func (m *model) overList(x int) bool {
	if m.wide() {
		return x >= m.railW() && x < m.paneX()
	}
	return m.focus == onList
}

func (m *model) wheel(e tea.MouseWheelMsg) {
	n := map[tea.MouseButton]int{tea.MouseWheelUp: -3, tea.MouseWheelDown: 3}[e.Button]
	m.popup = nil
	switch {
	case m.overList(e.X):
		m.listTop = max(0, min(m.listTop+n/m.pitch(), len(m.rows)-m.listN()))
	case m.searching:
		m.hitTop = max(0, min(m.hitTop+n, len(m.hits)-(m.h-2)))
	case m.about != nil:
		m.scrollAbout(n)
	default:
		m.scroll(n)
	}
}
