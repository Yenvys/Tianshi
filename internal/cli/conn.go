package cli

import (
	"context"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"time"

	"github.com/spf13/cobra"

	"github.com/Yenvys/Tianshi/internal/app"
	"github.com/Yenvys/Tianshi/internal/ipc"
	"github.com/Yenvys/Tianshi/internal/wa"
)

const socket = "tianshi.sock"

// connected menjalankan fn sebagai satu-satunya proses yang boleh terhubung.
func connected(cmd *cobra.Command, fn func(dir string, c *wa.Client) error) error {
	dir, err := app.Dir()
	if err != nil {
		return err
	}
	return connectedIn(cmd, dir, fn)
}

func connectedIn(cmd *cobra.Command, dir string, fn func(dir string, c *wa.Client) error) error {
	release, err := app.Lock(dir, cmd.CommandPath())
	if err != nil {
		return err
	}
	defer release()
	var log io.Writer = os.Stderr
	if !cmd.HasParent() { // TUI memakai seluruh layar, jadi lognya ke file
		f, err := os.Create(filepath.Join(dir, "tianshi.log"))
		if err != nil {
			return err
		}
		defer f.Close()
		log = f
	}
	c, err := wa.Open(cmd.Context(), dir, log, debug)
	if err != nil {
		return err
	}
	defer c.Close()
	return fn(dir, c)
}

// contend seperti connected, tapi selama koneksinya dipegang proses lain, req dikirim ke pemegangnya.
// "send" selesai kalau pemegangnya mau mengirimkan. "stop" menunggu sampai pemegangnya selesai.
func contend(cmd *cobra.Command, req ipc.Request, fn func(dir string, c *wa.Client) error) error {
	dir, err := app.Dir()
	if err != nil {
		return err
	}
	return contendIn(cmd, dir, req, 15*time.Second, fn)
}

func contendIn(cmd *cobra.Command, dir string, req ipc.Request, wait time.Duration, fn func(dir string, c *wa.Client) error) error {
	deadline := time.Now().Add(wait)
	for {
		err := connectedIn(cmd, dir, fn)
		if !errors.Is(err, app.ErrLocked) {
			return err
		}
		if _, ierr := ipc.Call(filepath.Join(dir, socket), req); !ipc.IsDown(ierr) && (ierr != nil || req.Cmd == "send") {
			return ierr
		}
		if time.Now().After(deadline) {
			return err
		}
		select {
		case <-cmd.Context().Done():
			return cmd.Context().Err()
		case <-time.After(250 * time.Millisecond):
		}
	}
}

// serve menerima titipan dari proses lain. stop nil berarti koneksinya tidak boleh diambil alih.
func serve(ctx context.Context, dir string, c *wa.Client, stop func()) (net.Listener, error) {
	l, err := ipc.Listen(filepath.Join(dir, socket))
	if err != nil {
		return nil, err
	}
	go ipc.Serve(ctx, l, func(r ipc.Request) ipc.Response {
		switch {
		case r.Cmd == "send":
			id, err := c.Send(ctx, r.Chat, r.Text, "")
			if err != nil {
				return ipc.Response{Error: err.Error()}
			}
			return ipc.Response{ID: id}
		case r.Cmd == "stop" && stop != nil:
			time.AfterFunc(100*time.Millisecond, stop) // jawabannya terkirim dulu
			return ipc.Response{}
		case r.Cmd == "stop":
			return ipc.Response{Error: "Tianshi sudah terbuka di terminal lain"}
		}
		return ipc.Response{Error: "perintah tidak dikenal: " + r.Cmd}
	})
	return l, nil
}
