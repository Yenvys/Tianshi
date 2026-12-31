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

	"whatsli/internal/store"
)

// Download mengambil file dari satu pesan ke folder media/. name adalah nama yang cocok untuk menyimpannya,
// tapi ditulis pengirimnya, jadi harus dibersihkan dulu.
func (c *Client) Download(ctx context.Context, chat, id string) (path, name string, err error) {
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
	name = fileName(m, file)
	path = filepath.Join(c.dir, "media", fmt.Sprintf("%x", sha256.Sum256([]byte(chat+" "+id))))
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
	return path, name, os.Rename(f.Name(), path)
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
