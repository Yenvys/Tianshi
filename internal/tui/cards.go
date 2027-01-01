package tui

import (
	"fmt"
	"image/color"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/Yenvys/Tianshi/internal/book"
	"github.com/Yenvys/Tianshi/internal/store"
)

func isCard(kind string) bool {
	switch kind {
	case "poll", "contact", "location", "event", "invite", "pack":
		return true
	}
	return false
}

// cardLines menyusun dokumen dan kartu pesan (polling, kontak, lokasi, acara, undangan, paket stiker).
func (m *model) cardLines(x store.Message, limit int, dim lipgloss.Style, inset string) []line {
	var out []line
	add := func(s string) {
		out = append(out, line{text: s, end: ansi.StringWidth(s)})
	}
	addWrapped := func(s string, style lipgloss.Style) {
		for _, row := range strings.Split(ansi.Wrap(s, max(1, limit), ""), "\n") {
			add(style.Render(row))
		}
	}
	rows := strings.Split(book.Clean(x.Text), "\n")
	head := func(icon, label string) {
		add(accent2.Render(icon+" "+label))
	}
	switch x.Kind {
	case "doc":
		info, _ := m.Media(x.Chat, x.ID)
		name := book.Clean(info.Name)
		if name == "" {
			name = oneLine(book.Clean(x.Text))
		}
		if name == "" {
			name = "dokumen"
		}
		ext := strings.ToUpper(strings.TrimPrefix(filepath.Ext(name), "."))
		if ext == "" || len(ext) > 6 {
			ext = "FILE"
		}
		bar := lipgloss.NewStyle().Foreground(docColor(ext)).Render("▌") + " "
		tag := docBadge(ext).Render(" " + ext + " ")
		add(bar + tag + "  " + bold.Render(ansi.Truncate(name, max(1, limit-len(ext)-6), "…")))
		var meta []string
		if info.Size > 0 {
			meta = append(meta, formatSize(info.Size))
		}
		if info.Pages > 0 {
			meta = append(meta, fmt.Sprintf("%d hal.", info.Pages))
		}
		meta = append(meta, "Simpan: m")
		add(bar + dim.Render(strings.Join(meta, "  ·  ")))
		if caption := strings.TrimSpace(book.Clean(x.Text)); caption != "" && caption != name {
			out = append(out, written(m.book.Text(caption, fenceTag), limit, dim, inset)...)
		}
	case "poll":
		head(m.glyph("\uf080", "≡"), "Polling")
		if len(rows) > 0 && rows[0] != "" {
			addWrapped(rows[0], bold)
		}
		counts, minePick, total := m.pollTallies(x)
		barW := min(max(limit-10, 4), 12)
		for i, opt := range rows[1:] {
			mark := faint.Render("○ ")
			if minePick[i] {
				mark = mine.Render("● ")
			}
			n := counts[i]
			suffix := fmt.Sprintf(" %d", n)
			label := ansi.Truncate(opt, max(1, limit-2-len(suffix)), "…")
			add(mark + label + dim.Render(suffix))
			filled := 0
			if total > 0 {
				filled = n * barW / total
			}
			add("  " + mine.Render(strings.Repeat("━", filled)) + edgeS.Render(strings.Repeat("─", barW-filled)))
		}
		if m.Vote != nil && !m.isStory() && !m.isChannel() {
			add(dim.Render("m › Pilih opsi"))
		}
	case "contact":
		head(m.glyph("\uf2bb", "@"), "Kontak")
		for i, r := range rows {
			if r == "" {
				continue
			}
			if i == 0 {
				addWrapped(r, bold)
			} else {
				addWrapped(r, dim)
			}
		}
	case "location":
		head(m.glyph("\uf041", "⌖"), "Lokasi")
		for i, r := range rows {
			if r == "" {
				continue
			}
			if i == 0 {
				addWrapped(r, bold)
			} else {
				addWrapped(r, dim)
			}
		}
	case "event":
		head(m.glyph("\uf073", "◷"), "Acara")
		for i, r := range rows {
			if r == "" {
				continue
			}
			if i == 0 {
				addWrapped(r, bold)
			} else {
				addWrapped(r, dim)
			}
		}
	case "invite":
		head(m.glyph("\uf0c0", "+"), "Undangan grup")
		for i, r := range rows {
			if r == "" {
				continue
			}
			if i == 0 {
				addWrapped(r, bold)
			} else {
				addWrapped(r, dim)
			}
		}
	case "pack":
		head(m.glyph("\uf1b2", "◇"), "Paket stiker")
		for i, r := range rows {
			if r == "" {
				continue
			}
			if i == 0 {
				addWrapped(r, bold)
			} else {
				addWrapped(r, dim)
			}
		}
	}
	return out
}

func (m *model) pollTallies(x store.Message) (counts map[int]int, mine map[int]bool, total int) {
	counts, mine = map[int]int{}, map[int]bool{}
	votes, err := m.DB.Votes(x.Chat, x.ID)
	if err != nil {
		return counts, mine, 0
	}
	for _, v := range votes {
		if v.Emoji == "" {
			continue
		}
		total++
		for _, tok := range strings.Fields(v.Emoji) {
			if idx, err := strconv.Atoi(tok); err == nil {
				counts[idx]++
				if v.Sender == m.Me {
					mine[idx] = true
				}
			}
		}
	}
	return counts, mine, total
}

func (m *model) pollChoices(x store.Message) []item {
	rows := strings.Split(book.Clean(x.Text), "\n")
	if len(rows) < 2 {
		return nil
	}
	_, minePick, _ := m.pollTallies(x)
	var out []item
	for i, opt := range rows[1:] {
		label := opt
		if minePick[i] {
			label = "✓ " + opt
		}
		chat, id, optIdx := x.Chat, x.ID, i
		out = append(out, item{label: ansi.Truncate(label, 40, "…"), run: func() tea.Cmd {
			return m.perform("", func() error { return m.Vote(chat, id, optIdx) })
		}})
	}
	return append(out, item{label: "Batal"})
}

func docColor(ext string) color.Color {
	switch ext {
	case "PDF":
		return lipgloss.Color("#b84360")
	case "DOC", "DOCX", "ODT":
		return lipgloss.Color("#3b6fb6")
	case "XLS", "XLSX", "CSV", "ODS":
		return lipgloss.Color("#2b8a67")
	case "PPT", "PPTX", "ODP":
		return lipgloss.Color("#b67532")
	case "ZIP", "RAR", "7Z", "TAR", "GZ":
		return lipgloss.Color("#6f52a8")
	case "MP4", "MOV", "MKV", "WEBM", "AVI":
		return lipgloss.Color("#524ca8")
	}
	return cBadge
}

func docBadge(ext string) lipgloss.Style {
	return lipgloss.NewStyle().Foreground(cBright).Background(docColor(ext)).Bold(true)
}

// audioLine merender pesan suara (voice note) atau file audio dengan tombol putar/henti, gelombang, dan durasi.
func (m *model) audioLine(p *pic, state string, dim lipgloss.Style, limit int) string {
	playing := state != ""
	btn := mine.Render("▶")
	iconColor := accent2
	if playing {
		btn = green.Render("■")
		iconColor = green
	}
	dur := ""
	if p.Secs > 0 {
		dur = fmt.Sprintf("%d:%02d", p.Secs/60, p.Secs%60)
	}
	if p.Voice {
		wave := waveBars(p.Wave, min(max(limit-26, 8), 22))
		if wave == "" {
			wave = strings.Repeat("─", 10)
		}
		parts := []string{btn, bold.Render("Pesan suara"), iconColor.Render(wave)}
		if dur != "" {
			parts = append(parts, dim.Render(dur))
		}
		if playing {
			parts = append(parts, green.Render(state))
		}
		return strings.Join(parts, "  ")
	}
	var meta []string
	if dur != "" {
		meta = append(meta, dur)
	}
	if p.Size > 0 {
		meta = append(meta, formatSize(p.Size))
	}
	if playing {
		meta = append(meta, state)
	}
	line := btn + "  " + iconColor.Render(m.glyph("\uf001", "♪")) + " " + bold.Render("Audio")
	if len(meta) > 0 {
		line += "  " + dim.Render(strings.Join(meta, " · "))
	}
	return line
}

func formatSize(n int64) string {
	if n >= 1e6 {
		return strings.Replace(fmt.Sprintf("%.1f MB", float64(n)/1e6), ".", ",", 1)
	}
	return fmt.Sprintf("%d KB", max(n/1000, 1))
}

var bars = []rune("▁▂▃▄▅▆▇█")

// waveBars menggambar gelombang pesan suara ke lebar paling banyak width huruf dengan normalisasi puncak agar tidak rata.
func waveBars(wave []byte, width int) string {
	if len(wave) == 0 || width < 1 {
		return ""
	}
	n := min(len(wave), width)
	peaks := make([]uint8, n)
	lo, hi := uint8(255), uint8(0)
	for i := range n {
		start, end := i*len(wave)/n, max(i*len(wave)/n+1, (i+1)*len(wave)/n)
		var peak uint8
		for _, v := range wave[start:end] {
			peak = max(peak, v)
		}
		peaks[i] = peak
		lo, hi = min(lo, peak), max(hi, peak)
	}
	var b strings.Builder
	for _, peak := range peaks {
		idx := 1
		if hi > lo {
			idx = int(peak-lo) * (len(bars) - 1) / int(hi-lo)
		} else if hi > 0 {
			idx = min(int(hi)*len(bars)/101, len(bars)-1)
		}
		b.WriteRune(bars[idx])
	}
	return b.String()
}

// --- kirim pesan khusus (polling, kontak, lokasi, tempel gambar)

func (m *model) askExtra() tea.Cmd {
	if !m.canWrite() {
		m.notice = m.readOnlyMsg()
		return nil
	}
	items := []item{{label: "File (foto/video/audio/dokumen)", run: m.pickFile}}
	if m.HasImage != nil && m.HasImage() {
		items = append(items, item{label: "Tempel gambar dari clipboard", run: m.pasteImage})
	}
	if !m.isStory() {
		if m.SendPoll != nil {
			items = append(items, item{label: "Polling", run: m.askPoll})
		}
		if m.SendContact != nil {
			items = append(items, item{label: "Kontak", run: m.askContact})
		}
		if m.SendPlace != nil {
			items = append(items, item{label: "Lokasi", run: m.askLocation})
		}
	}
	m.ask(append(items, item{label: "Batal"})...)
	return nil
}

func (m *model) pasteImage() tea.Cmd {
	if !m.canWrite() || m.picking || m.PasteImage == nil {
		return nil
	}
	m.picking = true
	chat := m.chat
	return func() tea.Msg {
		path, err := m.PasteImage()
		return pickedMsg{chat, path, err}
	}
}

func (m *model) askPoll() tea.Cmd {
	chat, reply := m.chat, m.reply.ID
	return m.prompt("Pertanyaan polling:", "", func(question string) tea.Cmd {
		if question == "" {
			m.closePrompt()
			return nil
		}
		return m.prompt("Pilihan (pisah koma):", "", func(raw string) tea.Cmd {
			var opts []string
			for _, s := range strings.Split(raw, ",") {
				if s = strings.TrimSpace(s); s != "" && !slices.Contains(opts, s) {
					opts = append(opts, s)
				}
			}
			m.closePrompt()
			if len(opts) < 2 || len(opts) > 12 {
				m.notice = "Polling butuh 2 sampai 12 pilihan berbeda"
				return nil
			}
			send := func(many bool) func() tea.Cmd {
				return func() tea.Cmd {
					m.reply = store.Message{}
					return m.perform("", func() error { return m.SendPoll(chat, reply, question, opts, many) })
				}
			}
			m.ask(item{"Satu pilihan", send(false)}, item{"Boleh lebih dari satu", send(true)}, item{label: "Batal"})
			return nil
		})
	})
}

func (m *model) askContact() tea.Cmd {
	chat, reply := m.chat, m.reply.ID
	return m.prompt("Nama kontak:", "", func(name string) tea.Cmd {
		if name == "" {
			m.closePrompt()
			return nil
		}
		return m.prompt("Nomor (62...):", "", func(raw string) tea.Cmd {
			m.closePrompt()
			num, err := book.Digits(raw)
			if err != nil {
				m.fail(err)
				return nil
			}
			m.reply = store.Message{}
			return m.perform("", func() error { return m.SendContact(chat, reply, name, num) })
		})
	})
}

func (m *model) askLocation() tea.Cmd {
	chat, reply := m.chat, m.reply.ID
	return m.prompt("Koordinat (lat, lng):", "", func(raw string) tea.Cmd {
		m.closePrompt()
		latS, lngS, ok := strings.Cut(raw, ",")
		lat, e1 := strconv.ParseFloat(strings.TrimSpace(latS), 64)
		lng, e2 := strconv.ParseFloat(strings.TrimSpace(lngS), 64)
		if !ok || e1 != nil || e2 != nil {
			m.notice = "Format: -6.175392, 106.827153"
			return nil
		}
		m.reply = store.Message{}
		return m.perform("", func() error { return m.SendPlace(chat, reply, lat, lng) })
	})
}
