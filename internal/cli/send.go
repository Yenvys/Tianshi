package cli

import (
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"

	"github.com/Yenvys/Tianshi/internal/book"
	"github.com/Yenvys/Tianshi/internal/ipc"
	"github.com/Yenvys/Tianshi/internal/wa"
)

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
		var chat, name string
		err := offline(cmd, func(_ string, c *wa.Client, b book.Book) (err error) {
			if !c.LoggedIn() {
				return wa.ErrNotLoggedIn
			}
			chat, err = b.Resolve(args[0], true)
			name = b.Name(chat)
			return err
		})
		if err != nil {
			return err
		}
		if err := deliver(cmd, chat, text); err != nil {
			return err
		}
		fmt.Printf("Terkirim ke %s (%s)\n", name, strings.TrimSuffix(chat, "@s.whatsapp.net"))
		return nil
	},
}

// deliver menyambung sendiri kalau koneksinya bebas, atau menitip ke proses yang sedang tersambung.
func deliver(cmd *cobra.Command, chat, text string) error {
	return contend(cmd, ipc.Request{Cmd: "send", Chat: chat, Text: text}, func(_ string, c *wa.Client) error {
		_, err := c.SendAndSync(cmd.Context(), chat, text)
		return err
	})
}
