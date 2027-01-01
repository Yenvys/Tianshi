package wa

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/proto/waMmsRetry"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"

	"github.com/Yenvys/tianshi/internal/store"
)

// Download mengambil file dari satu pesan ke folder media/. name adalah nama yang cocok untuk menyimpannya,
// tapi ditulis pengirimnya, jadi harus dibersihkan dulu. ask berarti boleh meminta HP mengunggah ulang file yang
// sudah hilang dari server. Itu lama dan membebani HP, jadi cuma untuk file yang diklik sendiri.
func (c *Client) Download(ctx context.Context, chat, id string, ask bool) (path, name string, err error) {
	m, ok, err := c.DB.Get(chat, id)
	if err != nil {
		return "", "", err
	}
	if !ok || m.Revoked {
		return "", "", errGone
	}
	file := attachment(m)
	if file == nil {
		return "", "", errors.New("pesan ini tidak punya file")
	}
	path = filepath.Join(c.dir, "media", fmt.Sprintf("%x", sha256.Sum256([]byte(chat+" "+id))))
	return c.downloadFile(ctx, m, file, path, fileName(m, file), ask)
}

// DownloadAudio mengunduh suara yang menempel pada stiker bersuara.
func (c *Client) DownloadAudio(ctx context.Context, chat, id string, ask bool) (path string, err error) {
	m, ok, err := c.DB.Get(chat, id)
	if err != nil {
		return "", err
	}
	if !ok || m.Revoked {
		return "", errGone
	}
	file := stickerAudio(m)
	if file == nil {
		return "", errors.New("stiker ini tidak punya suara")
	}
	path = filepath.Join(c.dir, "media", fmt.Sprintf("%x", sha256.Sum256([]byte(chat+" "+id+":audio"))))
	path, _, err = c.downloadFile(ctx, m, file, path, "", ask)
	return path, err
}

func (c *Client) downloadFile(ctx context.Context, m store.Message, file whatsmeow.DownloadableMessage, path, name string, ask bool) (string, string, error) {
	chat := m.Chat
	if _, err := os.Stat(path); err == nil {
		return path, name, nil
	}
	if !c.Online() {
		return "", "", errors.New("sedang tidak tersambung ke WhatsApp")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return "", "", err
	}
	f, err := os.CreateTemp(filepath.Dir(path), "*.tmp")
	if err != nil {
		return "", "", err
	}
	defer os.Remove(f.Name()) // tidak berpengaruh kalau sudah diganti namanya
	defer f.Close()
	err = c.wm.DownloadToFile(ctx, file, f)
	if errors.Is(err, whatsmeow.ErrNoURLPresent) || errors.Is(err, whatsmeow.ErrMediaDownloadFailedWith403) || errors.Is(err, whatsmeow.ErrMediaDownloadFailedWith404) || errors.Is(err, whatsmeow.ErrMediaDownloadFailedWith410) {
		if !ask || isChannel(chat) { // file channel tidak ada di HP kita
			return "", "", errors.New("filenya sudah hilang dari server")
		}
		if err := c.reupload(ctx, m, file); err != nil {
			return "", "", fmt.Errorf("filenya sudah hilang dari server: %w", err)
		}
		// HP sering mengenkripsi ulang dengan kunci baru tanpa memberitahukannya (5 dari 6 saat dicoba).
		if err = c.wm.DownloadToFile(ctx, file, f); errors.Is(err, whatsmeow.ErrInvalidMediaEncSHA256) {
			return "", "", errors.New("filenya sudah hilang dari server, dan kiriman ulang dari HP tidak bisa dibuka. Buka di HP saja")
		}
	}
	if err != nil {
		return "", "", fmt.Errorf("gagal mengunduh: %w", err)
	}
	f.Close()
	if err := os.Rename(f.Name(), path); err != nil {
		if _, serr := os.Stat(path); serr != nil { // kalau ada, unduhan lain sudah selesai duluan
			return "", "", err
		}
	}
	return path, name, nil
}

// Media membaca keterangan file di satu pesan. Pesan tanpa file hasilnya kosong.
func (c *Client) Media(chat, id string) (out store.Media, err error) {
	m, ok, err := c.DB.Get(chat, id)
	if err != nil || !ok {
		return out, err
	}
	file := attachment(m)
	if x, ok := file.(interface {
		GetWidth() uint32
		GetHeight() uint32
	}); ok {
		out.W, out.H = int(x.GetWidth()), int(x.GetHeight())
	}
	if x, ok := file.(interface{ GetSeconds() uint32 }); ok {
		out.Secs = int(x.GetSeconds())
	}
	if x, ok := file.(interface{ GetFileLength() uint64 }); ok {
		out.Size = int64(x.GetFileLength())
	}
	if x, ok := file.(interface{ GetJPEGThumbnail() []byte }); ok {
		out.Thumb = x.GetJPEGThumbnail()
	}
	switch x := file.(type) {
	case *waE2E.AudioMessage:
		out.Voice, out.Wave = x.GetPTT(), x.GetWaveform()
	case *waE2E.StickerMessage:
		if a := x.GetAudioMessage(); a != nil {
			out.HasAudio, out.Secs = true, int(a.GetSeconds())
		}
	case *waE2E.DocumentMessage:
		out.Name, out.Pages = x.GetFileName(), int(x.GetPageCount())
	case *waE2E.VideoMessage:
		src := &waE2E.Message{}
		out.Round = proto.Unmarshal(m.Media, src) == nil && src.PtvMessage != nil
	}
	return out, nil
}

// reupload meminta HP mengunggah ulang file lama, lalu memasang alamat barunya ke file.
func (c *Client) reupload(ctx context.Context, m store.Message, file whatsmeow.DownloadableMessage) error {
	answer := make(chan *events.MediaRetry, 1)
	c.retries.Store(m.ID, answer)
	defer c.retries.Delete(m.ID)
	chat, sender := origin(m)
	info := &types.MessageInfo{ID: m.ID, MessageSource: types.MessageSource{Chat: chat, Sender: sender, IsFromMe: m.FromMe, IsGroup: chat.Server == types.GroupServer}}
	if err := c.wm.SendMediaRetryReceipt(ctx, info, file.GetMediaKey()); err != nil {
		return err
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(30 * time.Second):
		return errors.New("HP tidak menjawab, pastikan HP-nya online")
	case e := <-answer:
		got, err := whatsmeow.DecryptMediaRetryNotification(e, file.GetMediaKey())
		if err != nil && !errors.Is(err, whatsmeow.ErrMediaNotAvailableOnPhone) {
			return err
		}
		if err != nil || got.GetResult() != waMmsRetry.MediaRetryNotification_SUCCESS || got.GetDirectPath() == "" {
			return errors.New("di HP juga sudah tidak ada")
		}
		r := file.(proto.Message).ProtoReflect()
		r.Set(r.Descriptor().Fields().ByName("directPath"), protoreflect.ValueOfString(got.GetDirectPath()))
		return nil
	}
}

// attachment mengembalikan bagian pesan yang punya file, atau nil.
func attachment(m store.Message) whatsmeow.DownloadableMessage {
	src := &waE2E.Message{}
	if m.Media == nil || proto.Unmarshal(m.Media, src) != nil {
		return nil
	}
	if child := src.GetAssociatedChildMessage().GetMessage(); child != nil {
		src = child
	}
	switch {
	case src.ImageMessage != nil:
		return src.ImageMessage
	case src.VideoMessage != nil:
		return src.VideoMessage
	case src.PtvMessage != nil:
		return src.PtvMessage
	case src.AudioMessage != nil:
		return src.AudioMessage
	case src.StickerMessage != nil:
		return src.StickerMessage
	case src.DocumentMessage != nil:
		return src.DocumentMessage
	}
	return nil
}

func stickerAudio(m store.Message) whatsmeow.DownloadableMessage {
	src := &waE2E.Message{}
	if m.Media == nil || proto.Unmarshal(m.Media, src) != nil {
		return nil
	}
	if child := src.GetAssociatedChildMessage().GetMessage(); child != nil {
		src = child
	}
	if a := src.GetStickerMessage().GetAudioMessage(); a != nil {
		return a
	}
	return nil
}

func fileName(m store.Message, file whatsmeow.DownloadableMessage) string {
	if doc, ok := file.(*waE2E.DocumentMessage); ok && doc.GetFileName() != "" {
		return doc.GetFileName()
	}
	kind, _, _ := strings.Cut(file.(interface{ GetMimetype() string }).GetMimetype(), ";")
	return "WhatsApp " + time.Unix(m.TS, 0).Format("2006-01-02 15.04.05") + map[string]string{
		"image/jpeg": ".jpg", "image/png": ".png", "image/webp": ".webp", "video/mp4": ".mp4",
		"audio/ogg": ".ogg", "audio/mpeg": ".mp3", "audio/mp4": ".m4a", "application/pdf": ".pdf",
	}[strings.TrimSpace(kind)]
}

// muted memakai catatan whatsmeow, yang mengikuti setelan bisu di HP.
func (c *Client) muted(ctx context.Context, chat types.JID) bool {
	alt, _ := c.wm.Store.GetAltJID(ctx, chat)
	for _, jid := range []types.JID{chat, alt} {
		if s, err := c.wm.Store.ChatSettings.GetChatSettings(ctx, jid.ToNonAD()); err == nil && s.MutedUntil.After(time.Now()) {
			return true
		}
	}
	return false
}
