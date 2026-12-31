// Package cli berisi perintah Cobra.
package cli

import (
	"context"

	"github.com/spf13/cobra"
)

var debug bool

var root = &cobra.Command{
	Use:          "wa",
	Short:        "Client WhatsApp untuk terminal",
	Version:      "0.0.0-dev",
	Long:         "Client WhatsApp untuk terminal. Tanpa perintah, `wa` membuka tampilan layar penuh.",
	SilenceUsage: true,
	RunE:         openTUI,
}

func init() {
	root.PersistentFlags().BoolVar(&debug, "debug", false, "tampilkan log koneksi")
	root.AddCommand(loginCmd, logoutCmd, syncCmd, chatsCmd, readCmd, searchCmd, statusCmd, sendCmd, pickCmd)
}

func Execute(ctx context.Context) error { return root.ExecuteContext(ctx) }
