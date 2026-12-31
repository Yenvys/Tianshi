// Package cli berisi perintah Cobra.
package cli

import (
	"context"

	"github.com/spf13/cobra"

	"whatsli/internal/app"
	"whatsli/internal/wa"
)

var debug bool

var root = &cobra.Command{
	Use:          "wa",
	Short:        "Client WhatsApp untuk terminal",
	Version:      "0.0.0-dev",
	SilenceUsage: true,
}

func init() {
	root.PersistentFlags().BoolVar(&debug, "debug", false, "tampilkan log koneksi")
	root.AddCommand(loginCmd, logoutCmd, syncCmd, chatsCmd, readCmd, searchCmd, statusCmd, sendCmd)
}

func Execute(ctx context.Context) error { return root.ExecuteContext(ctx) }

// connected menjalankan fn sebagai satu-satunya proses yang boleh terhubung.
func connected(cmd *cobra.Command, fn func(dir string, c *wa.Client) error) error {
	dir, err := app.Dir()
	if err != nil {
		return err
	}
	release, err := app.Lock(dir, cmd.CommandPath())
	if err != nil {
		return err
	}
	defer release()
	c, err := wa.Open(cmd.Context(), dir, debug)
	if err != nil {
		return err
	}
	defer c.Close()
	return fn(dir, c)
}
