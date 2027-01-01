package tui

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/Yenvys/tianshi/internal/store"
)

// section adalah satu pilihan di menu kiri.
type section struct{ id, icon, plain, label string }

// Kolom kedua butuh Nerd Font. Terminal VS Code memakai font sendiri, jadi di sana dipakai kolom ketiga.
var pages = []section{
	{"", "\uf086", "♦", "Chat"},
	{rowStatus, "\uf192", "○", "Status"},
	{rowGrup, "\uf0c0", "♣", "Grup"},
	{rowKontak, "\uf2bb", "♥", "Kontak"},
	{rowChannel, "\uf09e", "»", "Channel"},
	{rowSetelan, "\uf013", "☼", "Setelan"},
	{rowKeluar, "\uf08b", "×", "Keluar"},
}

const folders = 6 // pages yang punya daftar sendiri

var (
	archive = section{rowArsip, "\uf187", "■", "Arsip"}
	lock    = section{rowPrivasi, "\uf023", "■", "Privasi"}
)

// page adalah halaman yang tersorot di menu. Arsip bagian dari daftar chat.
func (m *model) page() string {
	if m.folder == rowArsip {
		return ""
	}
	return m.folder
}

type clockMsg struct{}

// clock membangunkan layar tiap pergantian menit. Tiap detik akan membuat CPU tidak pernah benar-benar diam.
func clock() tea.Cmd { return tea.Every(time.Minute, func(time.Time) tea.Msg { return clockMsg{} }) }

// --- ukuran. m.h adalah tinggi isi di dalam bingkai ditambah satu, dan semua posisi y di luar file ini dihitung dari sana.

// framed: layarnya cukup besar untuk kepala, bingkai, dan menu.
func (m *model) framed() bool { return m.w >= 50 && m.full >= 16 }

func (m *model) wide() bool { return m.w >= 80 }

func (m *model) headH() int {
	switch {
	case !m.framed():
		return 0
	case m.Lite:
		return 1
	case m.w >= 100 && m.full >= 34:
		return 6
	}
	return 1
}

func (m *model) footH() int {
	if m.framed() && m.full >= 28 {
		return 3
	}
	return 1
}

func (m *model) resize(w, h int) {
	m.w, m.full, m.h = w, h, h
	if m.framed() {
		m.h = h - m.headH() - m.footH() - 2 // garis atas, bawah, dan di bawah judul
	}
}

func (m *model) edge() int {
	if m.framed() {
		return 1
	}
	return 0
}

// railW adalah lebar menu kiri beserta bingkainya.
func (m *model) railW() int {
	switch {
	case !m.framed() || !m.wide() && m.focus != onList:
		return 0
	case m.w >= 110:
		return 22
	}
	return 6
}

func (m *model) listX() int { return m.railW() + m.edge() }

func (m *model) listW() int {
	switch {
	case !m.wide():
		return m.w - m.listX() - m.edge()
	case m.w >= 140:
		return 40
	case m.w >= 110:
		return 34
	}
	return 28
}

func (m *model) paneX() int {
	if m.wide() {
		return m.listX() + m.listW() + 1
	}
	return m.edge()
}

func (m *model) paneW() int { return m.w - m.paneX() - m.edge() }

// sy menerjemahkan baris isi ke baris layar. Baris 0 adalah judul, dan di bawahnya ada garis.
func (m *model) sy(y int) int {
	if m.framed() {
		if y += m.headH() + 1; y > m.headH()+1 {
			y++
		}
	}
	return y
}

// cy kebalikannya, -1 kalau yang diklik bukan isi.
func (m *model) cy(y int) int {
	for i := range m.h - 1 {
		if m.sy(i) == y {
			return i
		}
	}
	return -1
}

// pitch adalah tinggi satu chat di daftar: nama, isi pesan terakhir, dan jarak kalau muat.
func (m *model) pitch() int {
	switch {
	case !m.framed():
		return 1
	case m.h >= 24:
		return 3
	}
	return 2
}

// listHeadH adalah tinggi bar pencarian di atas daftar chat (0 kalau layar terlalu sempit/pendek).
func (m *model) listHeadH() int {
	if m.framed() && m.h >= 16 && m.folder != rowSetelan {
		return 1
	}
	return 0
}

func (m *model) listN() int { return max(1, (m.h-2-m.listHeadH())/m.pitch()) }

// railStep adalah baris pertama menu dan jarak antarpilihannya.
func (m *model) railStep() (first, step int) {
	if m.h > 2*len(pages) {
		return 1, 2
	}
	return 0, 1
}

// rowAt adalah baris isi tempat nama di baris daftar ke-i.
func (m *model) rowAt(i int) int { return m.listHeadH() + i*m.pitch() + m.pitch() - 1 }

// artH adalah tinggi awan di bawah menu kiri, 0 kalau tidak muat atau mode lite.
func (m *model) artH() int {
	first, step := m.railStep()
	if free := m.h - first - step*len(pages); !m.Lite && m.railW() >= 22 && free >= 5 {
		return min(free, 14)
	}
	return 0
}

// compassW adalah lebar kompas di layar kosong, 0 kalau tidak muat atau mode lite.
func (m *model) compassW() int {
	if m.Lite {
		return 0
	}
	if w := min(m.paneW()-2, (m.h-5)*65/18, 110); w >= 42 {
		return w
	}
	return 0
}

// --- gambar

func (m *model) icon(p section) string { return m.glyph(p.icon, p.plain) }

func (m *model) glyph(nerd, plain string) string {
	if m.vscode {
		return plain
	}
	return nerd
}

func (m *model) state() string {
	s := red.Render("●") + " Menyambung"
	if m.online {
		s = green.Render("●") + " Tersambung"
	}
	if n := len(m.outbox); n > 0 {
		s = fmt.Sprintf("mengirim %d pesan  ", n) + s
	}
	return s
}

func (m *model) stats() (chats, contacts, groups int) {
	for _, c := range m.book.Chats {
		chats++
		if strings.HasSuffix(c.JID, "@g.us") {
			groups++
		}
	}
	for jid, name := range m.book.Names {
		if strings.HasSuffix(jid, "@s.whatsapp.net") && !strings.HasPrefix(name, "~") {
			contacts++
		}
	}
	return chats, contacts, groups
}

// pillar memberi kesan tiang berlekuk (kapital terang di atas, cincin batu berkala, dan alas di bawah).
func pillar(y, total int, ch string) string {
	switch {
	case y == 0 || y == total-1 || (total >= 12 && y%6 == 0):
		return accent2.Render(ch)
	case y == 1 || y == total-2:
		return accent.Render(ch)
	}
	return edgeS.Render(ch)
}

// beam merender balok penopang dengan tumpuan (╤/╧), ornamen ✦, dan sambungan di tiap ujungnya.
func beam(w int, cap string) string {
	if w >= 14 {
		return accent.Render(cap) + edgeS.Render("═") + accent2.Render("✦") + edgeS.Render(strings.Repeat("═", w-6)) + accent2.Render("✦") + edgeS.Render("═") + accent.Render(cap)
	}
	if w >= 6 {
		return accent.Render(cap) + edgeS.Render(strings.Repeat("═", w-2)) + accent.Render(cap)
	}
	return edgeS.Render(strings.Repeat("═", max(0, w)))
}

func (m *model) viewHead() []string {
	left := " > Tianshi v" + m.Version
	if m.Lite {
		left += " [lite]"
	}
	right := m.state() + faint.Render(" • ") + time.Now().Format("15:04") + " "
	across := func(left string) string {
		return left + strings.Repeat(" ", max(1, m.w-ansi.StringWidth(left+right))) + right
	}
	if m.headH() == 1 {
		return []string{across(left)}
	}
	number, _, _ := strings.Cut(m.Me, "@")
	about := []string{bold.Render("WhatsApp Terminal Client"), faint.Render("Versi " + m.Version), faint.Render("+" + number), faint.Render(thousands(m.total) + " pesan tersimpan")}
	logo := make([]string, 5)
	if m.w >= 116 {
		for i, s := range art("logo", 30, 5, m.frame) {
			logo[i] = fit(s, 32)
		}
	}
	out := []string{across(" " + logo[0])}
	for i, s := range art("judul", titleW, 4, m.frame) {
		out = append(out, " "+logo[i+1]+fit(s, titleW+2)+edgeS.Render("│  ")+about[i])
	}
	half := (m.w - 7) / 2
	leftBar, rightBar := half, m.w-half-5
	if half >= 12 {
		// Tandai posisi tiang utama di bawahnya agar balok judul tampak benar-benar disangga.
		leftRule := accent.Render("╤") + accent2.Render("✦") + edgeS.Render(strings.Repeat("═", half-3)) + accent.Render("╤")
		rightRule := accent.Render("╤") + edgeS.Render(strings.Repeat("═", rightBar-3)) + accent2.Render("✦") + accent.Render("╤")
		return append(out, " "+leftRule+accent.Render("╡")+bold.Render("✦")+accent.Render("╞")+rightRule)
	}
	return append(out, " "+edgeS.Render(strings.Repeat("═", leftBar))+accent.Render("╡")+bold.Render("✦")+accent.Render("╞")+edgeS.Render(strings.Repeat("═", rightBar)))
}

// thousands menulis 20346 sebagai 20.346.
func thousands(n int) string {
	s := fmt.Sprint(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "." + s[i:]
	}
	return s
}

func (m *model) viewFoot() []string {
	help := map[focus]string{
		onList:  "↑↓ pilih  Enter buka  Tab halaman  c kontak  / cari  s setelan  q keluar",
		onChat:  "i tulis  f file  a lampirkan  ↑↓ pilih  m menu  d detail  / cari  Esc daftar  q keluar",
		onInput: "Enter kirim  Shift+Enter baris baru  Ctrl+O file  Ctrl+V gambar  Esc selesai",
		onQuery: "Enter cari  Esc batal",
		onHits:  "↑↓ pilih  Enter buka  / cari lagi  Esc tutup",
		onAbout: "↑↓ pilih  Enter buka  m menu  Esc tutup",
	}[m.focus]
	if m.focus == onChat && (m.isStory() || m.isChannel()) {
		if m.isChannel() {
			help = "↑↓ pilih  m menu  d detail  / cari  Esc daftar  q keluar"
		} else if help = "←→ pindah  Spasi jeda  m menu  Esc tutup"; m.canWrite() {
			help = "i tulis  f file  " + help
		}
	}
	if a := m.about; m.focus == onAbout && a.page != "" {
		if help = "↑↓ pilih  Enter ubah  Esc kembali"; a.page == rowPilih {
			help = "↑↓ pilih  Spasi centang  / cari  Esc batal"
		}
	}
	if m.asking() {
		help = "Enter lanjut  Esc batal"
	}
	if m.forward.ID != "" {
		help = "↑↓ pilih tujuan  Enter teruskan  Esc batal"
	}
	left, inner := "", m.w-4
	for _, s := range strings.Split(help, "  ") {
		if ansi.StringWidth(left+s)+4 > inner { // lebih baik tidak ada daripada terpotong
			break
		}
		key, what, _ := strings.Cut(s, " ")
		left += faint.Render("[ ") + key + faint.Render(" ] "+what) + "   "
	}
	if m.notice != "" {
		left = bold.Render("✦ " + m.notice)
	}
	if !m.framed() {
		return []string{" " + m.state() + "  " + left}
	} else if m.footH() == 1 {
		return []string{"  " + left}
	}
	right := faint.Render("Tianshi • WhatsApp CLI")
	if ansi.StringWidth(left)+ansi.StringWidth(right)+2 <= inner {
		left = fit(left, inner-ansi.StringWidth(right)) + right
	}
	edgeLine := func(l, cap, r string) string {
		return accent.Render(l) + beam(m.w-2, cap) + accent.Render(r)
	}
	return []string{edgeLine("╔", "╤", "╗"), accent2.Render("║") + " " + fit(left, inner) + " " + accent2.Render("║"), edgeLine("╚", "╧", "╝")}
}

// viewBody menyusun menu, daftar, dan isi chat berdampingan di dalam bingkai.
func (m *model) viewBody() []string {
	var cols [][]string
	var widths []int
	if m.wide() || m.focus == onList {
		cols, widths = append(cols, m.viewList(m.listW())), append(widths, m.listW())
	}
	if m.wide() || m.focus != onList {
		cols, widths = append(cols, m.viewPane()), append(widths, m.paneW())
	}
	rule := func(left, mid, cap, right string) string {
		var parts []string
		for _, w := range widths {
			parts = append(parts, beam(w, cap))
		}
		return accent2.Render(left) + strings.Join(parts, accent2.Render(mid)) + accent2.Render(right)
	}
	totalH := m.h - 1
	var out []string
	for y := range totalH {
		innerBar := pillar(y, totalH, "║")
		edgeBar := pillar(y, totalH, "║")
		s := ""
		for i, c := range cols {
			if i > 0 {
				s += innerBar
			}
			s += fit(c[y], widths[i])
		}
		if !m.framed() {
			out = append(out, s)
			continue
		}
		if out = append(out, edgeBar+s+edgeBar); y == 0 {
			out = append(out, rule("╠", "╬", "╪", "╣"))
		}
	}
	if !m.framed() {
		return out
	}
	out = append([]string{rule("╔", "╦", "╤", "╗")}, append(out, rule("╚", "╩", "╧", "╝"))...)
	if m.railW() > 0 {
		moving, still := m.viewRail(len(out), m.frame), m.viewRail(len(out), 0)
		for i, s := range out {
			// Baris yang ada emojinya selalu ditulis ulang utuh beserta gambar di sebelahnya, jadi di sana awannya diam.
			if s = ansi.Strip(s); ansi.StringWidth(s) != utf8.RuneCountInString(s) {
				moving[i] = still[i]
			}
			out[i] = moving[i] + out[i]
		}
	}
	return out
}

func (m *model) viewRail(h, frame int) []string {
	w := m.railW() - 2
	in := make([]string, h-2)
	first, step := m.railStep()
	for i, p := range pages {
		y := first + i*step
		if y >= len(in) {
			break
		}
		n, s, dot := m.counts[p.id], m.icon(p)+" ", ""
		if w > 4 {
			count := ""
			if n > 0 {
				count = fmt.Sprintf("(%d) ", n)
			}
			s = fit(" "+s+" "+p.label, w-2-len(count)) + count
		} else if n > 0 {
			dot = mine.Render("•")
		}
		if p.id != m.page() {
			in[y] = " " + s + dot
			continue
		}
		in[y] = " " + pick.Render(s) + dot
		if step == 2 {
			in[y-1], in[y+1] = " "+accent.Render(strings.Repeat("▄", w-2)), " "+accent.Render(strings.Repeat("▀", w-2))
		}
	}
	if free := m.artH(); free > 0 {
		copy(in[len(in)-free:], art("awan", w, free, frame))
	}
	railRule := func(l, cap, r string) string {
		return accent2.Render(l) + beam(w, cap) + accent2.Render(r)
	}
	out := []string{railRule("╔", "╤", "╗")}
	for y, s := range in {
		bar := pillar(y, len(in), "║")
		out = append(out, bar+fit(s, w)+bar)
	}
	return append(out, railRule("╚", "╧", "╝"))
}

func (m *model) viewList(w int) []string {
	out := make([]string, m.h-1)
	if len(out) == 0 {
		return out
	}
	title := pages[slices.IndexFunc(pages, func(p section) bool { return p.id == m.page() })].label
	switch m.folder {
	case "":
		title = "Chat Terbaru"
	case rowArsip:
		title = "← Arsip"
	}
	n := fmt.Sprintf("✦ %d ", len(m.rows))
	out[0] = fit(" "+bold.Render(title), max(0, w-ansi.StringWidth(n))) + faint.Render(n)
	if m.listHeadH() > 0 && len(out) > 1 {
		icon := m.glyph("\uf002", "/")
		inner := max(1, w-2)
		if m.listFilter != "" {
			bar := fit(" "+accent2.Render(icon)+" "+bold.Render(m.listFilter), max(0, inner-2)) + faint.Render("× ")
			out[1] = " " + onto(shadeBack, bar)
		} else {
			out[1] = " " + onto(shadeBack, fit(" "+faint.Render(icon+" Cari chat atau pesan..."), inner))
		}
	}
	if len(m.rows) == 0 && len(out) > 2+m.listHeadH() {
		out[2+m.listHeadH()] = faint.Render("  Belum ada isinya")
	}
	per := m.pitch()
	for i := 0; i < m.listN() && m.listTop+i < len(m.rows); i++ {
		r, y := m.rows[m.listTop+i], m.rowAt(i)
		if per == 1 {
			y++
		}
		if y >= len(out) {
			break
		}
		if per == 1 {
			out[y] = m.shortRow(r, w)
			continue
		}
		on := r.id == m.cur && m.focus == onList || r.id == m.chat
		if out[y], out[y+1] = m.tallRow(r, w, on); on && per == 3 {
			out[y-1] = shade.Render(strings.Repeat("▄", w))
			if y+2 < len(out) {
				out[y+2] = shade.Render(strings.Repeat("▀", w))
			}
		}
	}
	return out
}

func (r row) right() string {
	if r.pinned {
		return "^ " + r.when
	}
	return r.when
}

// shortRow dipakai di layar yang terlalu kecil untuk bingkai.
func (m *model) shortRow(r row, w int) string {
	count := ""
	if r.unread > 0 {
		count = fmt.Sprintf(" (%d)", r.unread)
	}
	room := max(0, w-3-ansi.StringWidth(r.right()))
	s := " " + fit(ansi.Truncate(r.name, max(0, room-len(count)), "…")+count, room) + " " + r.right() + " "
	switch {
	case r.id == m.cur && m.focus == onList:
		return pick.Render(s)
	case r.unread > 0 || r.id == m.chat:
		return bold.Render(s)
	}
	return s
}

// tallRow menggambar satu chat dalam dua baris: nama dan jam, lalu pesan terakhir dan jumlah yang belum dibaca.
func (m *model) tallRow(r row, w int, on bool) (top, bottom string) {
	base := lipgloss.NewStyle()
	if on {
		base = base.Background(cShade)
	}
	mark := " "
	if r.id == m.cur && m.focus == onList {
		mark = "▌"
	}
	name, text := base.Foreground(cText), base.Foreground(cDim)
	if on || r.unread > 0 {
		name = base.Foreground(cBright).Bold(true)
	}
	count, cw := "", 0
	if r.unread > 0 {
		s := fmt.Sprintf(" %d ", r.unread)
		if m.vscode {
			count = unreadB.Render(s)
		} else { // ujung bulatnya dari Nerd Font
			s = strings.TrimSpace(s)
			count = base.Foreground(cOnline).Render("\ue0b6") + unreadB.Render(s) + base.Foreground(cOnline).Render("\ue0b4")
			s = " " + s + " "
		}
		cw = len(s)
	}
	room := max(0, w-8)
	rw := ansi.StringWidth(r.right())
	mk := base.Foreground(cAccent).Render(mark)
	left, under := m.badge(r, base)
	top = mk + left + name.Render("  "+fit(r.name, max(0, room-rw-1))) + text.Render(" "+r.right()+" ")
	bottom = mk + under + text.Render("  "+fit(r.text, max(0, room-cw-1))+" ") + count + base.Render(" ")
	return top, bottom
}

// initials adalah pengganti foto profil, selalu empat kolom.
func (m *model) initials(r row) string {
	switch {
	case r.id == rowArsip:
		return "  " + m.icon(archive) + " "
	case r.id == rowPrivasi:
		return "  " + m.icon(lock) + " "
	case strings.HasPrefix(r.name, "+"):
		return " #  "
	}
	s := ""
	for _, word := range strings.FieldsFunc(r.name, func(c rune) bool { return !unicode.IsLetter(c) && !unicode.IsDigit(c) }) {
		c := string(unicode.ToUpper([]rune(word)[0]))
		if ansi.StringWidth(s+c) > 2 {
			break
		}
		s += c
	}
	return fit(" "+cmp.Or(s, "#"), 4)
}

// viewEmpty menampilkan welcome dashboard dengan wallpaper kompas lembut selama belum ada chat yang dibuka.
func (m *model) viewEmpty(out []string) {
	w := m.paneW()
	var pic []string
	size := m.compassW()
	if size > 0 {
		pic = art("kompas", size, size*18/65, m.frame)
	}
	extra := 4
	if len(out) < len(pic)+7 {
		extra = 2
	}
	y := max(0, (len(out)-len(pic)-extra)/2)
	put := func(s string, sw int) {
		if y < len(out) {
			out[y] = strings.Repeat(" ", max(0, (w-sw)/2)) + s
		}
		y++
	}
	for _, s := range pic {
		put(s, size)
	}
	y++
	if extra >= 4 {
		welcome := "Selamat datang di Tianshi"
		put(bold.Render(welcome), len(welcome))
	}
	text := "Pilih chat untuk mulai ngobrol..."
	put(faint.Render(text), len(text))
	put(edgeS.Render("═════════")+accent.Render("╡")+bold.Render("✦")+accent.Render("╞")+edgeS.Render("═════════"), 21)
	if extra >= 4 && y+1 < len(out) {
		chats, contacts, groups := m.stats()
		summary := fmt.Sprintf("%d chat  •  %d kontak  •  %d grup", chats, contacts, groups)
		put(faint.Render(summary), ansi.StringWidth(summary))
		hints := "[ / ] cari   [ c ] kontak   [ s ] setelan"
		if ansi.StringWidth(hints) <= w-2 {
			put(faint.Render(hints), ansi.StringWidth(hints))
		}
	}
}

// --- isi daftar

// preview adalah pesan terakhir di satu chat, sebaris.
func (m *model) preview(c store.Chat) string {
	x := c.Last
	if x.ID == "" {
		return ""
	}
	s := m.brief(x)
	if x.FromMe {
		return "Anda: " + s
	}
	if strings.HasSuffix(c.JID, "@g.us") {
		who, _, _ := strings.Cut(m.book.Sender(x), " ")
		return who + ": " + s
	}
	return s
}

// contacts mengembalikan kontak tersimpan, urut nama. "~" berarti namanya buatan orangnya sendiri, bukan kontak.
func (m *model) contacts() (out []row) {
	for jid, name := range m.book.Names {
		if number, ok := strings.CutSuffix(jid, "@s.whatsapp.net"); ok && !strings.HasPrefix(name, "~") {
			out = append(out, row{id: jid, face: jid, name: m.book.Name(jid), text: "+" + number})
		}
	}
	slices.SortFunc(out, func(a, b row) int {
		return cmp.Or(strings.Compare(strings.ToLower(a.name), strings.ToLower(b.name)), strings.Compare(a.id, b.id))
	})
	return out
}

// --- menu kiri

func (m *model) clickRail(y int, leaving bool) tea.Cmd {
	first, step := m.railStep()
	if y -= m.headH() + 1 + first; y < 0 || y/step >= len(pages) {
		return nil
	}
	return m.goTo(pages[y/step].id, leaving)
}

func (m *model) goTo(id string, leaving bool) tea.Cmd {
	switch {
	case id == rowKeluar:
		if m.Logout == nil {
			return m.quit(leaving)
		}
		x, y := m.railW()+1, m.full-6
		m.show(x, y, 0,
			item{"Tutup aplikasi", func() tea.Cmd { return m.quit(leaving) }},
			item{"Logout (ganti sesi)", func() tea.Cmd {
				m.show(x, y, 1,
					item{"Ya, keluar & hapus sesi", m.doLogout},
					item{label: "Batal"},
				)
				return nil
			}},
			item{label: "Batal"},
		)
	case id == rowStatus && m.forward.ID != "":
		m.notice = "Pesan tidak bisa diteruskan ke status"
	case id == rowChannel && m.forward.ID != "":
		m.notice = "Pesan tidak bisa diteruskan ke channel"
	default:
		m.input.Blur()
		m.closePrompt()
		m.focus = onList
		m.setFolder(id)
		if id == rowChannel && m.SyncChannels != nil && m.online {
			return func() tea.Msg { return doneMsg{err: m.SyncChannels()} }
		}
		if id == rowSetelan {
			cmd := m.peek()
			if m.about != nil && m.about.page == rowProfil { // halamannya sudah memuat profilnya
				return cmd
			}
			return tea.Batch(cmd, m.loadSelf())
		}
	}
	return nil
}

func (m *model) doLogout() tea.Cmd {
	if m.Logout == nil || m.loggingOut {
		return nil
	}
	m.loggingOut = true
	m.notice = "Memutus sesi..."
	return func() tea.Msg { return logoutDoneMsg{err: m.Logout()} }
}

// turn pindah n halaman, berputar di ujungnya.
func (m *model) turn(n int) tea.Cmd {
	at := slices.IndexFunc(pages, func(p section) bool { return p.id == m.page() })
	at = (at + n + folders) % folders
	if (pages[at].id == rowStatus || pages[at].id == rowChannel) && m.forward.ID != "" {
		at = (at + n + folders) % folders
	}
	return m.goTo(pages[at].id, false)
}
