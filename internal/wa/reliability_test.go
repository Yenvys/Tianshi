package wa

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"go.mau.fi/whatsmeow/proto/waAdv"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
)

func openFakeSession(t *testing.T, dir string) *Client {
	t.Helper()
	c, err := Open(context.Background(), dir, t.Output(), false)
	if err != nil {
		t.Fatal(err)
	}
	if c.wm.Store.ID == nil {
		id := me
		id.Device = 5
		c.wm.Store.ID = &id
		c.wm.Store.LID = types.NewJID("111", types.HiddenUserServer)
		c.wm.Store.Account = &waAdv.ADVSignedDeviceIdentity{
			Details: []byte{}, AccountSignature: make([]byte, 64), AccountSignatureKey: make([]byte, 32), DeviceSignature: make([]byte, 64),
		}
		if err := c.wm.Store.Save(context.Background()); err != nil {
			c.Close()
			t.Fatal(err)
		}
	}
	return c
}

func TestCrashRecoveryAntreanDanTmp(t *testing.T) {
	dir := t.TempDir()
	c := openFakeSession(t, dir)
	// Simulasikan proses mati mendadak saat ada antrean history sync & file sementara.
	blob := pack(t, history(5, 10))
	if err := c.queueHistory("H-CRASH", &waE2E.HistorySyncNotification{InitialHistBootstrapInlinePayload: blob}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "history-sisa.tmp"), []byte("potongan"), 0o600); err != nil {
		t.Fatal(err)
	}
	c.Close()

	c2 := openFakeSession(t, dir)
	defer c2.Close()
	eq(t, "antrean bertahan", c2.rows(t, `SELECT id FROM pending_history`), "H-CRASH")
	if err := c2.drainHistory(context.Background()); err != nil {
		t.Fatal(err)
	}
	eq(t, "antrean kosong", c2.rows(t, `SELECT id FROM pending_history`))
	eq(t, "pesan pulih", c2.rows(t, `SELECT count(*) FROM messages`), "40") // 4 chat non-status × 10 pesan
}

func TestHistoryBesarStreaming(t *testing.T) {
	const chats, perChat = 100, 200
	hs := history(chats, perChat)
	blob := pack(t, hs)
	c := client(t)
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	start := time.Now()
	if err := c.queueHistory("H-BIG", &waE2E.HistorySyncNotification{InitialHistBootstrapInlinePayload: blob}); err != nil {
		t.Fatal(err)
	}
	if err := c.drainHistory(context.Background()); err != nil {
		t.Fatal(err)
	}
	dur := time.Since(start)
	runtime.GC()
	runtime.ReadMemStats(&after)
	want := (chats - 1) * perChat // 1 chat adalah status@broadcast
	if got := c.rows(t, `SELECT count(*) FROM messages`); len(got) != 1 || got[0] != "19800" {
		t.Fatalf("pesan = %v, mau %d", got, want)
	}
	eq(t, "antrean habis", c.rows(t, `SELECT id FROM pending_history`))
	hits, err := c.DB.Search("nomor", "", 5)
	if err != nil || len(hits) != 5 {
		t.Fatalf("hasil cari = %d, err = %v", len(hits), err)
	}
	t.Logf("streaming %d pesan: %v, heap=%0.2f MB -> %0.2f MB", want, dur, float64(before.HeapAlloc)/(1<<20), float64(after.HeapAlloc)/(1<<20))
}

func TestEventKoneksiTerputusDanDiganti(t *testing.T) {
	c := client(t)
	changed := 0
	c.Changed = func() { changed++ }

	if !c.handle(&events.Disconnected{}) {
		t.Fatal("Disconnected seharusnya tidak dianggap gagal simpan")
	}
	select {
	case err := <-c.fatal:
		t.Fatalf("Disconnected tidak boleh memicu stop fatal: %v", err)
	default:
	}
	if changed == 0 {
		t.Fatal("Changed tidak dipanggil saat Disconnected")
	}

	c.handle(&events.StreamReplaced{})
	select {
	case err := <-c.fatal:
		if err == nil || !strings.Contains(err.Error(), "proses lain") {
			t.Fatalf("StreamReplaced error = %v", err)
		}
	default:
		t.Fatal("StreamReplaced harus memicu stop fatal")
	}

	c.loggingOut.Store(true)
	c.handle(&events.LoggedOut{})
	select {
	case err := <-c.fatal:
		t.Fatalf("LoggedOut saat proses logout sendiri tidak boleh fatal: %v", err)
	default:
	}
	c.loggingOut.Store(false)
	c.handle(&events.LoggedOut{})
	select {
	case err := <-c.fatal:
		if !errors.Is(err, ErrLoggedOut) {
			t.Fatalf("LoggedOut error = %v, mau ErrLoggedOut", err)
		}
	default:
		t.Fatal("LoggedOut harus memicu stop fatal")
	}
}
