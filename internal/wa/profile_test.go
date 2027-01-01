package wa

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"

	"github.com/Yenvys/Tianshi/internal/store"
)

func TestKeteranganMedia(t *testing.T) {
	c := client(t)
	c.handle(live(budi, budi, "A", &waE2E.Message{ImageMessage: &waE2E.ImageMessage{Width: proto.Uint32(400), Height: proto.Uint32(300), FileLength: proto.Uint64(5000), JPEGThumbnail: []byte("jpg")}}))
	c.handle(live(budi, budi, "B", &waE2E.Message{VideoMessage: &waE2E.VideoMessage{Width: proto.Uint32(90), Height: proto.Uint32(160), Seconds: proto.Uint32(12)}}))
	c.handle(live(budi, budi, "C", &waE2E.Message{AudioMessage: &waE2E.AudioMessage{Seconds: proto.Uint32(7)}}))
	c.handle(live(budi, budi, "D", &waE2E.Message{Conversation: s("teks")}))
	for id, want := range map[string]store.Media{"A": {W: 400, H: 300, Size: 5000, Thumb: []byte("jpg")}, "B": {W: 90, H: 160, Secs: 12}, "C": {Secs: 7}, "D": {}} {
		got, err := c.Media(budi.String(), id)
		if err != nil || got.W != want.W || got.H != want.H || got.Secs != want.Secs || got.Size != want.Size || string(got.Thumb) != string(want.Thumb) {
			t.Errorf("%s = %+v, %v", id, got, err)
		}
	}
}

func TestStatusDilihatSampai(t *testing.T) {
	list := []store.Message{{ID: "1"}, {ID: "2"}, {ID: "3"}}
	for id, want := range map[string]int{"1": 1, "3": 3, "": 3, "sudah dilihat": 0} {
		if got := upTo(list, id); len(got) != want {
			t.Errorf("upTo(%q) = %d, mau %d", id, len(got), want)
		}
	}
}

func TestFotoProfilDisimpan(t *testing.T) {
	c, ctx := client(t), context.Background()
	if _, err := c.Avatar(ctx, budi.String(), false); err == nil {
		t.Fatal("tanpa koneksi dan tanpa simpanan seharusnya gagal")
	}
	path := c.avatarPath(budi.String(), false)
	os.MkdirAll(filepath.Dir(path), 0o700)
	os.WriteFile(path, []byte("jpg"), 0o600)
	if got, err := c.Avatar(ctx, budi.String(), false); err != nil || got != path {
		t.Fatalf("simpanan = %q, %v", got, err)
	}
	old := time.Now().Add(-30 * 24 * time.Hour) // sudah lama, tapi tanpa koneksi masih lebih baik daripada kosong
	os.Chtimes(path, old, old)
	if got, err := c.Avatar(ctx, budi.String(), false); err != nil || got != path {
		t.Fatalf("simpanan lama = %q, %v", got, err)
	}
	os.WriteFile(path, nil, 0o600)
	if got, err := c.Avatar(ctx, budi.String(), false); err != nil || got != "" {
		t.Fatalf("yang tidak punya foto = %q, %v", got, err)
	}
	c.handle(&events.Picture{JID: budi, PictureID: "baru"})
	if _, err := os.Stat(path); err == nil {
		t.Fatal("foto lama masih dipakai setelah orangnya menggantinya")
	}
}

func TestNamaProfilKosong(t *testing.T) {
	if err := client(t).SetProfileName(context.Background(), "  "); err == nil {
		t.Fatal("nama kosong diterima")
	}
}
