package cli

import (
	"context"

	"github.com/spf13/cobra"

	"whatsli/internal/app"
	"whatsli/internal/ipc"
	"whatsli/internal/tui"
	"whatsli/internal/wa"
)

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
		return tui.Run(ctx, tui.Backend{
			DB:    c.DB,
			Names: func() (map[string]string, error) { return c.Names(ctx) },
			Send: func(chat, text, replyTo string) error {
				_, err := c.Send(ctx, chat, text, replyTo)
				return err
			},
			MarkRead: func(chat string) error { return c.MarkRead(ctx, chat, cfg.ReadReceipts) },
			Online:   c.Online,
		}, func(ctx context.Context, changed func()) error {
			c.Changed = changed
			l, err := serve(ctx, dir, c, nil)
			if err != nil {
				return err
			}
			defer l.Close()
			return c.Sync(ctx, true, 0)
		})
	})
}
