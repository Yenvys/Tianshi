package wa

import (
	"context"
	"strings"
	"testing"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"google.golang.org/protobuf/proto"

	"github.com/Yenvys/tianshi/internal/media"
	"github.com/Yenvys/tianshi/internal/store"
)

func TestPesanFile(t *testing.T) {
	c := client(t)
	up := whatsmeow.UploadResponse{URL: "https://x/y", DirectPath: "/y", MediaKey: []byte("kunci"), FileEncSHA256: []byte("enc"), FileSHA256: []byte("asli"), FileLength: 7, StreamingSidecar: []byte("sc")}
	r := media.Ready{W: 30, H: 20, Secs: 5, Thumb: []byte("kecil")}
	info := &waE2E.ContextInfo{StanzaID: proto.String("Q"), Expiration: proto.Uint32(60)}
	for i, tc := range []struct {
		f    File
		want string // kind|text|quoted|ada media|kedaluwarsa
	}{
		{File{Path: `C:\a\foto.jpg`, Kind: "image", Caption: "pantai"}, "image|pantai|Q|1|60"},
		{File{Path: `C:\a\v.mov`, Kind: "video"}, "video||Q|1|60"},
		{File{Path: `C:\a\laporan.pdf`, Kind: "doc"}, "doc|laporan.pdf|Q|1|60"},
		{File{Path: `C:\a\laporan.pdf`, Kind: "doc", Caption: "ini ya"}, "doc|ini ya|Q|1|60"},
		{File{Path: `C:\a\foto.jpg`, Kind: "image", Caption: "rahasia", Once: true}, "viewonce|||0|0"}, // cuma penanda, seperti yang masuk
	} {
		msg := fileMessage(tc.f, up, r, info)
		id := string(rune('A' + i))
		// Tidak ada koneksi, jadi pasti gagal, tapi pesannya tetap tersimpan.
		if _, err := c.post(context.Background(), budi, budi.String(), msg); err == nil {
			t.Fatal("dianggap terkirim")
		}
		eq(t, id, c.rows(t, `SELECT kind||'|'||text||'|'||quoted_id||'|'||(media IS NOT NULL)||'|'||iif(expires_ts > 0, expires_ts - ts, 0) FROM messages ORDER BY rowid DESC LIMIT 1`), tc.want)
	}

	foto := fileMessage(File{Path: "a.jpg", Kind: "image", Caption: "x"}, up, r, info).GetImageMessage()
	if foto.GetMimetype() != "image/jpeg" || foto.GetWidth() != 30 || string(foto.GetJPEGThumbnail()) != "kecil" || string(foto.GetMediaKey()) != "kunci" || foto.GetDirectPath() != "/y" || foto.GetFileLength() != 7 {
		t.Fatalf("%v", foto)
	}
	video := fileMessage(File{Path: "a.mov", Kind: "video", Once: true}, up, r, info).GetViewOnceMessage().GetMessage().GetVideoMessage()
	if video.GetMimetype() != "video/mp4" || video.GetSeconds() != 5 || !video.GetViewOnce() || string(video.GetStreamingSidecar()) != "sc" {
		t.Fatalf("%v", video)
	}
	doc := fileMessage(File{Path: `C:\a\laporan.pdf`, Kind: "doc", Caption: "x"}, up, r, info).GetDocumentWithCaptionMessage().GetMessage().GetDocumentMessage()
	if doc.GetFileName() != "laporan.pdf" || doc.GetMimetype() != "application/pdf" || doc.GetCaption() != "x" {
		t.Fatalf("%v", doc)
	}
	if got := fileMessage(File{Path: "a.zzz", Kind: "doc"}, up, r, info).GetDocumentMessage(); got.GetMimetype() != "application/octet-stream" || got.Caption != nil {
		t.Fatalf("%v", got)
	}
}

func TestKirimFileDitolak(t *testing.T) {
	c := client(t)
	for _, tc := range []struct{ chat, path, want string }{
		{store.Story + budi.String(), "a.jpg", "tujuan tidak valid"},
		{store.Story + me.String(), "a.pdf", "status hanya mendukung foto atau video"},
	} {
		if err := c.SendFile(context.Background(), tc.chat, "", File{Path: tc.path, Kind: media.Kind(tc.path)}); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s %s: %v, mau %q", tc.chat, tc.path, err, tc.want)
		}
	}
}
