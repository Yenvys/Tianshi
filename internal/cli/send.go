package cli

import (
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"whatsli/internal/app"
	"whatsli/internal/ipc"
	"whatsli/internal/wa"
)

const socket = "wa.sock"

var sendCmd = &cobra.Command{
	Use:   "send <tujuan> <teks>",
	Short: "Kirim pesan teks",
	Long:  "Kirim pesan teks. Tujuan berupa nama kontak, nama grup, atau nomor dengan kode negara.\nTeks \"-\" berarti dibaca dari stdin.",
	Args:  cobra.MinimumNArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		text := strings.Join(args[1:], " ")
		if text == "-" {
			raw, err := io.ReadAll(cmd.InOrStdin())
			if err != nil {
				return err
			}
			text = strings.TrimRight(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n")
		}
		if strings.TrimSpace(text) == "" {
			return errors.New("pesannya kosong")
		}
		if len([]rune(text)) > 65536 {
			return errors.New("pesannya terlalu panjang, maksimal 65.536 karakter")
		}
		var chat, name, sock string
		err := offline(cmd, func(dir string, c *wa.Client, b book) (err error) {
			if !c.LoggedIn() {
				return wa.ErrNotLoggedIn
			}
			sock = filepath.Join(dir, socket)
			chat, err = b.resolve(args[0], true)
			name = b.name(chat)
			return err
		})
		if err != nil {
			return err
		}
		if err := deliver(cmd, sock, chat, text); err != nil {
			return err
		}
		fmt.Printf("Terkirim ke %s (%s)\n", name, strings.TrimSuffix(chat, "@s.whatsapp.net"))
		return nil
	},
}

// deliver menyambung sendiri kalau koneksinya bebas, atau menitip ke `wa sync --follow`.
// Pemegang lain, misalnya `wa send` lain, ditunggu sebentar.
func deliver(cmd *cobra.Command, sock, chat, text string) error {
	deadline := time.Now().Add(15 * time.Second)
	for {
		err := connected(cmd, func(_ string, c *wa.Client) error {
			_, err := c.SendAndSync(cmd.Context(), chat, text)
			return err
		})
		if !errors.Is(err, app.ErrLocked) {
			return err
		}
		if _, ierr := ipc.Call(sock, ipc.Request{Cmd: "send", Chat: chat, Text: text}); !ipc.IsDown(ierr) {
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
