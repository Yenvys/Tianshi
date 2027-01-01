package tui

import (
	"errors"
	"fmt"
	"os"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/Yenvys/Tianshi/internal/media"
	"github.com/Yenvys/Tianshi/internal/store"
)

// Outgoing adalah satu file yang mau dikirim, beserta cara mengirimnya.
type Outgoing struct {
	Path, Kind, Caption string // Kind: image, video, audio, atau doc
	Full, Once, Voice   bool   // kualitas asli, sekali lihat, pesan suara (PTT)
}

// attachment adalah file yang sudah dipilih tapi belum dikirim. Teks di kotak tulis jadi caption-nya.
type attachment struct {
	path, kind, size string
	raw              string // teks yang ditempel, kalau ternyata alamatnya yang mau dikirim
}

type pickedMsg struct {
	chat, path string // path kosong berarti batal memilih
	err        error
}

const fileButton = "[+ File]"

// dropped mengenali file yang diseret ke terminal, yang sampai di sini sebagai teks berisi alamatnya.
// Alamat jaringan seperti \\komputer\folder tidak dibuka, karena Windows akan mengirim data login ke sana.
func dropped(s string) (path string, ok bool) {
	s = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(s), "& ")) // VS Code menulisnya sebagai perintah PowerShell
	if n := len(s); n > 1 && s[0] == '"' && s[n-1] == '"' {
		s = s[1 : n-1]
	} else if n > 1 && s[0] == '\'' && s[n-1] == '\'' {
		s = strings.ReplaceAll(s[1:n-1], "''", "'")
	}
	if len(s) < 4 || s[1:3] != `:\` || strings.ContainsAny(s, "\r\n") {
		return "", false
	}
	info, err := os.Stat(s)
	return s, err == nil && info.Mode().IsRegular()
}

func newAttachment(path, raw string) (*attachment, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if info.Size() == 0 {
		return nil, errors.New("File kosong")
	}
	size := fmt.Sprintf("%d KB", max(info.Size()/1000, 1))
	if info.Size() >= 1e6 {
		size = strings.Replace(fmt.Sprintf("%.1f MB", float64(info.Size())/1e6), ".", ",", 1)
	}
	return &attachment{path, media.Kind(path), size, raw}, nil
}

func (m *model) canWrite() bool {
	return m.chat != "" && !m.isChannel() && (!m.isStory() || m.chat == store.Story+m.Me)
}

func (m *model) readOnlyMsg() string {
	if m.isChannel() {
		return "Channel hanya dapat dibaca"
	}
	return readOnly
}

func (m *model) attachFile(path, raw string) {
	if !m.canWrite() {
		m.notice = m.readOnlyMsg()
		return
	}
	a, err := newAttachment(path, raw)
	if err != nil {
		m.fail(err)
		return
	}
	if (a.kind == "doc" || a.kind == "audio") && m.isStory() {
		m.notice = "Status hanya mendukung foto atau video"
		return
	}
	m.stopEdit()
	m.attach = a
	m.hint()
	m.startWriting()
	m.settle()
}

// pickFile membuka jendela pilih file Windows.
func (m *model) pickFile() tea.Cmd {
	if !m.canWrite() || m.picking {
		return nil
	}
	m.picking = true
	chat := m.chat
	return func() tea.Msg {
		path, err := m.PickFile()
		return pickedMsg{chat, path, err}
	}
}

// askFile menanyakan cara mengirimnya. Belum ada yang terkirim sampai salah satunya dipilih.
func (m *model) askFile(caption string) {
	a := *m.attach
	as := func(label, kind string, full, once, voice bool) item {
		return item{label, func() tea.Cmd { return m.post(caption, &Outgoing{a.path, kind, caption, full, once, voice}) }}
	}
	full := as("Kualitas asli", a.kind, true, false, false)
	var items []item
	switch {
	case m.isStory():
		items = []item{as("Publikasikan ke kontak", a.kind, false, false, false), full}
	case a.kind == "doc":
		items = []item{as("Kirim dokumen", "doc", false, false, false)}
	case a.kind == "audio":
		items = []item{as("Kirim pesan suara", "audio", false, false, true), as("Kirim audio", "audio", false, false, false), as("Sebagai dokumen", "doc", false, false, false)}
	default:
		label := map[string]string{"image": "Kirim foto", "video": "Kirim video"}[a.kind]
		items = []item{as(label, a.kind, false, false, false), full, as("Sekali lihat", a.kind, false, true, false), as("Sebagai dokumen", "doc", false, false, false)}
	}
	if a.raw != "" && caption == "" && !m.isStory() {
		items = append(items, item{"Kirim jalur file sebagai teks", func() tea.Cmd { return m.post(a.raw, nil) }})
	}
	m.ask(append(items, item{label: "Batal"})...)
}

// ask membuka pilihan tepat di atas kotak tulis, supaya yang mau dikirim tetap kelihatan.
func (m *model) ask(items ...item) {
	m.show(m.paneX()+2, m.sy(m.pinH()+m.bodyH())-len(items)-1, 0, items...)
}

// hint menyesuaikan petunjuk di kotak tulis yang kosong.
func (m *model) hint() {
	switch {
	case m.attach != nil:
		m.input.Placeholder = "Tambahkan keterangan (opsional)..."
	case m.isChannel():
		m.input.Placeholder = "Channel hanya dapat dibaca"
	case !m.isStory():
		m.input.Placeholder = "Ketik pesan..."
	case m.canWrite():
		m.input.Placeholder = "Tulis status..."
	default:
		m.input.Placeholder = readOnly
	}
}

// overButton: kolom x di garis atas kotak tulis adalah tombol file.
func (m *model) overButton(x int) bool {
	at := m.paneX() + m.paneW() - 2 - len(fileButton)
	return m.hasButton() && x >= at && x < at+len(fileButton)
}

func (m *model) hasButton() bool { return m.canWrite() && m.paneW() >= 40 }
