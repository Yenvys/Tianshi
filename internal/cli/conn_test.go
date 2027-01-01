package cli

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"

	"github.com/Yenvys/Tianshi/internal/app"
	"github.com/Yenvys/Tianshi/internal/ipc"
	"github.com/Yenvys/Tianshi/internal/wa"
)

func TestContendDelegasiSaatTerkunci(t *testing.T) {
	// Path unix socket dibatasi ~108 byte; pakai direktori pendek.
	dir, err := os.MkdirTemp("", "ts-ipc")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)

	release, err := app.Lock(dir, "tianshi")
	if err != nil {
		t.Fatal(err)
	}
	defer release()

	ctx, stop := context.WithCancel(context.Background())
	l, err := ipc.Listen(filepath.Join(dir, socket))
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		ipc.Serve(ctx, l, func(r ipc.Request) ipc.Response {
			switch r.Cmd {
			case "send":
				if r.Text == "gagal" {
					return ipc.Response{Error: "offline"}
				}
				return ipc.Response{ID: "OK1"}
			case "stop":
				return ipc.Response{Error: "Tianshi sudah terbuka di terminal lain"}
			}
			return ipc.Response{Error: "tidak dikenal"}
		})
	}()
	defer func() { stop(); <-done }()

	cmd := &cobra.Command{Use: "tianshi send"}
	cmd.SetContext(context.Background())

	called := false
	err = contendIn(cmd, dir, ipc.Request{Cmd: "send", Chat: "budi", Text: "halo"}, time.Second, func(string, *wa.Client) error {
		called = true
		return nil
	})
	if err != nil || called {
		t.Fatalf("delegasi send: err=%v called=%v", err, called)
	}

	err = contendIn(cmd, dir, ipc.Request{Cmd: "send", Chat: "budi", Text: "gagal"}, time.Second, func(string, *wa.Client) error { return nil })
	if err == nil || err.Error() != "offline" {
		t.Fatalf("delegasi gagal: %v", err)
	}

	err = contendIn(cmd, dir, ipc.Request{Cmd: "stop"}, time.Second, func(string, *wa.Client) error { return nil })
	if err == nil || !strings.Contains(err.Error(), "terminal lain") {
		t.Fatalf("delegasi stop: %v", err)
	}

	stop()
	<-done
	err = contendIn(cmd, dir, ipc.Request{Cmd: "send", Chat: "budi", Text: "halo"}, 300*time.Millisecond, func(string, *wa.Client) error { return nil })
	if !errors.Is(err, app.ErrLocked) {
		t.Fatalf("saat socket mati harus ErrLocked, dapat %v", err)
	}
}
