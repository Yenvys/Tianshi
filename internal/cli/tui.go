package cli

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/spf13/cobra"

	"whatsli/internal/app"
	"whatsli/internal/ipc"
	"whatsli/internal/store"
	"whatsli/internal/tui"
	"whatsli/internal/wa"
)

// pickCmd dijalankan TUI sebagai proses terpisah, lihat app.PickFile.
var pickCmd = &cobra.Command{Use: "pilih-file", Hidden: true, RunE: func(*cobra.Command, []string) error {
	path, err := app.PickFile()
	fmt.Print(path)
	return err
}}

// openTUI mengambil alih koneksi dari `wa sync --follow`, tapi tidak dari TUI lain.
func openTUI(cmd *cobra.Command, _ []string) error {
	return contend(cmd, ipc.Request{Cmd: "stop"}, func(dir string, c *wa.Client) error {
		if !c.LoggedIn() {
			return wa.ErrNotLoggedIn
		}
		cfg, err := app.LoadConfig(dir)
		if err != nil {
			return err
		}
		ctx := cmd.Context()
		// Isinya cuma untuk selama TUI terbuka, jadi file dari pesan yang ditarik atau kedaluwarsa tidak tertinggal.
		files := filepath.Join(dir, "media")
		os.RemoveAll(files)
		defer os.RemoveAll(files)
		notifier := app.NewNotifier()
		defer notifier.Close()
		return tui.Run(ctx, tui.Backend{
			DB:    c.DB,
			Names: func() (map[string]string, error) { return c.Names(ctx) },
			Send: func(chat, text, replyTo string) error {
				_, err := c.Send(ctx, chat, text, replyTo)
				return err
			},
			MarkRead: func(chat string, notify bool) error { return c.MarkRead(ctx, chat, notify) },
			Receipts: cfg.ReadReceipts,
			Seen:     *cfg.StatusSeen,
			SetSeen:  func(on bool) error { return app.SaveStatusSeen(dir, on) },
			Online:   c.Online,
			Me:       c.Number() + "@s.whatsapp.net",
			React:    func(chat, id, emoji string) error { return c.React(ctx, chat, id, emoji) },
			Pin:      func(chat, id string, d time.Duration) error { return c.Pin(ctx, chat, id, d) },
			Star:     func(chat, id string, on bool) error { return c.Star(ctx, chat, id, on) },
			Edit:     func(chat, id, text string) error { return c.Edit(ctx, chat, id, text) },
			Delete:   func(chat, id string, everyone bool) error { return c.Delete(ctx, chat, id, everyone) },
			Forward:  func(chat, id, to string) error { return c.Forward(ctx, chat, id, to) },
			SendFile: func(chat, replyTo string, o tui.Outgoing) error {
				return c.SendFile(ctx, chat, replyTo, wa.File{Path: o.Path, Caption: o.Caption, Kind: o.Kind, Full: o.Full, Once: o.Once})
			},
			PickFile: func() (string, error) {
				exe, err := os.Executable()
				if err != nil {
					return "", err
				}
				out, err := exec.CommandContext(ctx, exe, pickCmd.Name()).Output()
				return string(out), err
			},
			About:     func(chat string) (store.About, error) { return c.About(ctx, chat) },
			Rename:    func(chat, name string) error { return c.RenameGroup(ctx, chat, name) },
			SetMember: func(chat, who string, in bool) error { return c.SetMember(ctx, chat, who, in) },
			Leave:     func(chat string) error { return c.LeaveGroup(ctx, chat) },
			Fetch: func(ctx context.Context, chat, id string) (string, error) {
				path, _, err := c.Download(ctx, chat, id)
				return path, err
			},
			SaveFile: func(chat, id string) (string, error) {
				path, name, err := c.Download(ctx, chat, id)
				if err != nil {
					return "", err
				}
				return app.SaveToDownloads(path, name)
			},
			Notify: notifier.Show,
		}, func(ctx context.Context, changed func(), incoming func(store.Message)) error {
			c.Changed, c.Incoming = changed, incoming
			l, err := serve(ctx, dir, c, nil)
			if err != nil {
				return err
			}
			defer l.Close()
			return c.Sync(ctx, true, 0)
		})
	})
}
