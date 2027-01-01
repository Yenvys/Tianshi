package tui

import (
	"regexp"
	"slices"
	"strings"
	"unicode"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/Yenvys/Tianshi/internal/store"
)

// look adalah gaya sepotong teks, menurut tanda format WhatsApp di kiri dan kanannya.
type look uint8

const (
	lookBold look = 1 << iota
	lookItalic
	lookStrike
	lookCode
	lookTag // tag nama orang, bukan dari tandanya
)

var signs = map[rune]look{'*': lookBold, '_': lookItalic, '~': lookStrike, '`': lookCode}

func (l look) String() (s string) {
	for i, c := range "bisct" {
		if l>>i&1 > 0 {
			s += string(c)
		}
	}
	return s
}

type run struct {
	text string
	look look
}

// Pembatas tag di dalam teks. book.Clean membuang karakter kontrol, jadi keduanya tidak mungkin dari pengirimnya.
const tagOn, tagOff = '\x0e', '\x0f'

func fenceTag(s string) string { return string(tagOn) + s + string(tagOff) }

// runs memecah teks menurut tanda formatnya. Tanda yang tidak punya pasangan di baris yang sama tetap jadi teks.
func runs(s string, as look) []run { return parse([]rune(s), as) }

func parse(r []rune, as look) (out []run) {
	var text []rune
	flush := func() {
		if len(text) > 0 {
			out, text = append(out, run{string(text), as}), nil
		}
	}
	dead := look(0) // tanda yang sudah pasti tidak punya penutup di sisa baris ini
	for i := 0; i < len(r); i++ {
		c := r[i]
		switch sign := signs[c]; {
		case c == tagOn:
			end := i + slices.Index(r[i:], tagOff)
			flush()
			out = append(out, run{string(r[i+1 : end]), as | lookTag})
			i = end
			continue
		case c == '\n':
			dead = 0
		case sign > 0 && dead&sign == 0 && (i == 0 || !wordy(r[i-1])) && i+1 < len(r) && !unicode.IsSpace(r[i+1]) && r[i+1] != c:
			end := closing(r, i)
			if end < 0 {
				dead |= sign
				break
			}
			flush()
			if inside := r[i+1 : end]; sign == lookCode {
				out = append(out, run{string(inside), as | sign})
			} else {
				out = append(out, parse(inside, as|sign)...)
			}
			i = end
			continue
		}
		text = append(text, c)
	}
	flush()
	return out
}

// closing mencari pasangan tanda di r[at], -1 kalau tidak ada.
func closing(r []rune, at int) int {
	for i := at + 1; i < len(r) && r[i] != '\n'; i++ {
		if r[i] == tagOn {
			i += slices.Index(r[i:], tagOff)
		} else if r[i] == r[at] && i > at+1 && !unicode.IsSpace(r[i-1]) && (i+1 == len(r) || !wordy(r[i+1])) {
			return i
		}
	}
	return -1
}

func wordy(c rune) bool { return unicode.IsLetter(c) || unicode.IsDigit(c) }

// part adalah satu baris teks, atau satu kotak kode yang bisa berisi beberapa baris.
type part struct {
	kind string // kosong, "kutipan", "daftar", atau "kode"
	head string // tanda di depan baris daftar
	text string
}

var (
	quoteRow  = regexp.MustCompile(`^>\s?(.*)$`)
	bulletRow = regexp.MustCompile(`^[-*] (.*\S.*)$`)
	numberRow = regexp.MustCompile(`^(\d{1,3}\. )(.*\S.*)$`)
)

func parts(s string) (out []part) {
	rows := func(s string) {
		for _, row := range strings.Split(s, "\n") {
			if f := quoteRow.FindStringSubmatch(row); f != nil {
				out = append(out, part{"kutipan", "", f[1]})
			} else if f := bulletRow.FindStringSubmatch(row); f != nil {
				out = append(out, part{"daftar", "• ", f[1]})
			} else if f := numberRow.FindStringSubmatch(row); f != nil {
				out = append(out, part{"daftar", f[1], f[2]})
			} else {
				out = append(out, part{text: row})
			}
		}
	}
	const fence = "```"
	pieces := strings.Split(s, fence)
	before := pieces[0]
	for i := 1; i < len(pieces); i++ {
		if code := strings.Trim(pieces[i], "\n"); i+1 < len(pieces) && strings.TrimSpace(code) != "" {
			if before = strings.TrimSuffix(before, "\n"); strings.TrimSpace(before) != "" {
				rows(before)
			}
			out = append(out, part{"kode", "", code})
			i++
			before = strings.TrimPrefix(pieces[i], "\n")
			continue
		}
		before += fence + pieces[i]
	}
	if len(out) == 0 || strings.TrimSpace(before) != "" {
		rows(before)
	}
	return out
}

// unmark membuang semua tanda format, untuk tempat yang cuma muat sebaris.
func unmark(s string) string {
	var out []string
	for _, p := range parts(s) {
		if p.kind != "kode" {
			text := ""
			for _, r := range runs(p.text, 0) {
				text += r.text
			}
			p.text = p.head + text
		}
		out = append(out, p.text)
	}
	return strings.Join(out, "\n")
}

var codeS = lipgloss.NewStyle().Foreground(lipgloss.Color("#e3c9ff")).Background(lipgloss.Color("#151125"))

// dress memasang gaya ke satu baris teks. base adalah gaya teks biasanya.
func dress(s string, base lipgloss.Style) string {
	var out strings.Builder
	for _, r := range runs(s, 0) {
		style := base
		if r.look&lookTag > 0 {
			style = tagS
		} else if r.look&lookCode > 0 {
			style = codeS
		}
		if r.look&lookBold > 0 {
			style = style.Bold(true)
		}
		if r.look&lookItalic > 0 {
			style = style.Italic(true)
		}
		rendered := style.Render(r.text)
		if r.look&lookStrike > 0 {
			// lipgloss v2 membungkus tiap huruf terpisah untuk strikethrough; pasang SGR 9 sekali untuk satu potongan.
			if strings.HasPrefix(rendered, "\x1b[") {
				rendered = "\x1b[9;" + rendered[2:]
			} else {
				rendered = "\x1b[9m" + rendered + "\x1b[m"
			}
		}
		out.WriteString(rendered)
	}
	return out.String()
}

// written menyusun teks pesan selebar w sesuai formatnya. inset adalah latar kotak kodenya.
func written(s string, w int, dim lipgloss.Style, inset string) (out []line) {
	add := func(first, rest, s, back string) {
		for i, row := range strings.Split(s, "\n") {
			if i > 0 {
				first = rest
			}
			out = append(out, line{text: first + row, end: ansi.StringWidth(first + row), back: back})
		}
	}
	for _, p := range parts(s) {
		switch p.kind {
		case "kutipan":
			bar := accent2.Render("▎") + " "
			add(bar, bar, lipgloss.Wrap(dress(p.text, dim), max(1, w-2), ""), "")
		case "daftar":
			head := ansi.StringWidth(p.head)
			add(accent2.Render(p.head), strings.Repeat(" ", head), lipgloss.Wrap(dress(p.text, lipgloss.NewStyle()), max(1, w-head), ""), "")
		case "kode":
			for _, row := range strings.Split(ansi.Hardwrap(p.text, max(1, w-2), true), "\n") {
				add(" ", "", row+" ", inset)
			}
		default:
			add("", "", lipgloss.Wrap(dress(p.text, lipgloss.NewStyle()), w, ""), "")
		}
	}
	return out
}

// brief adalah isi pesan dalam satu baris, tanpa tanda format.
func (m *model) brief(x store.Message) string { return oneLine(unmark(m.book.Body(x))) }
