// Package cli berisi perintah Cobra.
package cli

import (
	"context"

	"github.com/spf13/cobra"
)

var (
	debug bool
	lite  bool
)

var root = &cobra.Command{
	Use:          "tianshi",
	Short:        "Client WhatsApp untuk terminal",
	Version:      "0.1.0",
	Long:         "Client WhatsApp untuk terminal. Tanpa perintah, `tianshi` membuka tampilan layar penuh.",
	SilenceUsage: true,
	RunE:         openTUI,
}

func init() {
	root.PersistentFlags().BoolVar(&debug, "debug", false, "tampilkan log koneksi")
	root.Flags().BoolVar(&lite, "lite", false, "mode hemat RAM: tanpa foto profil, Sixel, wallpaper, dan animasi")
	root.AddCommand(loginCmd, logoutCmd, syncCmd, chatsCmd, readCmd, searchCmd, statusCmd, sendCmd, pickCmd, pasteCmd)
}

func Execute(ctx context.Context) error { return root.ExecuteContext(ctx) }
