package wa

import (
	"context"
	"errors"
	"fmt"
	"mime"
	"os"
	"path/filepath"
	"time"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"google.golang.org/protobuf/proto"

	"whatsli/internal/media"
)

// File adalah satu file di komputer ini yang mau dikirim.
type File struct {
	Path, Caption string
	Kind          string // image, video, atau doc
	Full          bool   // foto dan video tidak dikecilkan
	Once          bool   // foto dan video sekali lihat
}

// SendFile mengolah, mengunggah, lalu mengirim satu file.
func (c *Client) SendFile(ctx context.Context, chat, replyTo string, f File) error {
	if to, err := address(chat); err == nil && to == types.StatusBroadcastJID && f.Kind == "doc" {
		return errors.New("status cuma bisa foto atau video")
	}
	to, info, err := c.outgoing(ctx, chat, replyTo)
	if err != nil {
		return err
	}
	path, kind, r := f.Path, whatsmeow.MediaDocument, media.Ready{}
	if f.Kind != "doc" {
		dir := filepath.Join(c.dir, "media")
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return err
		}
		tmp, err := os.CreateTemp(dir, "kirim-*.tmp")
		if err != nil {
			return err
		}
		tmp.Close()
		path = tmp.Name()
		defer os.Remove(path)
		if f.Kind == "image" {
			kind = whatsmeow.MediaImage
			r, err = media.Photo(ctx, f.Path, path, f.Full)
		} else {
			kind = whatsmeow.MediaVideo
			r, err = media.Video(ctx, f.Path, path, f.Full)
		}
		if err != nil {
			return err
		}
	}
	src, err := os.Open(path)
	if err != nil {
		return err
	}
	defer src.Close()
	up, err := c.wm.UploadReader(ctx, src, nil, kind) // nil: hasil enkripsinya ditulis ke file sementara, bukan menimpa src
	if err != nil {
		return fmt.Errorf("gagal mengunggah: %w", err)
	}
	_, err = c.post(ctx, to, chat, fileMessage(f, up, r, info))
	return err
}

func fileMessage(f File, up whatsmeow.UploadResponse, r media.Ready, info *waE2E.ContextInfo) *waE2E.Message {
	now, w, h := proto.Int64(time.Now().Unix()), proto.Uint32(uint32(r.W)), proto.Uint32(uint32(r.H))
	var caption *string
	if f.Caption != "" {
		caption = &f.Caption
	}
	msg := &waE2E.Message{}
	switch f.Kind {
	case "image":
		msg.ImageMessage = &waE2E.ImageMessage{
			URL: &up.URL, DirectPath: &up.DirectPath, MediaKey: up.MediaKey, FileEncSHA256: up.FileEncSHA256, FileSHA256: up.FileSHA256, FileLength: &up.FileLength,
			MediaKeyTimestamp: now, Mimetype: proto.String("image/jpeg"), Width: w, Height: h, JPEGThumbnail: r.Thumb, Caption: caption, ContextInfo: info, ViewOnce: &f.Once}
	case "video":
		msg.VideoMessage = &waE2E.VideoMessage{
			URL: &up.URL, DirectPath: &up.DirectPath, MediaKey: up.MediaKey, FileEncSHA256: up.FileEncSHA256, FileSHA256: up.FileSHA256, FileLength: &up.FileLength,
			MediaKeyTimestamp: now, Mimetype: proto.String("video/mp4"), Width: w, Height: h, JPEGThumbnail: r.Thumb, Caption: caption, ContextInfo: info, ViewOnce: &f.Once,
			Seconds: proto.Uint32(uint32(r.Secs)), StreamingSidecar: up.StreamingSidecar}
	default:
		name, typ := filepath.Base(f.Path), mime.TypeByExtension(filepath.Ext(f.Path))
		if typ == "" {
			typ = "application/octet-stream"
		}
		msg.DocumentMessage = &waE2E.DocumentMessage{
			URL: &up.URL, DirectPath: &up.DirectPath, MediaKey: up.MediaKey, FileEncSHA256: up.FileEncSHA256, FileSHA256: up.FileSHA256, FileLength: &up.FileLength,
			MediaKeyTimestamp: now, Mimetype: &typ, FileName: &name, Title: &name, Caption: caption, ContextInfo: info}
		if caption != nil {
			return &waE2E.Message{DocumentWithCaptionMessage: &waE2E.FutureProofMessage{Message: msg}}
		}
		return msg
	}
	if f.Once {
		return &waE2E.Message{ViewOnceMessage: &waE2E.FutureProofMessage{Message: msg}}
	}
	return msg
}
