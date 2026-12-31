package cli

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/mdp/qrterminal/v3"
	"github.com/spf13/cobra"

	"whatsli/internal/app"
	"whatsli/internal/ipc"
	"whatsli/internal/wa"
)

var loginCmd = &cobra.Command{
	Use:   "login",
	Short: "Tautkan ke WhatsApp lewat QR atau kode pairing",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, _ []string) error {
		phone, _ := cmd.Flags().GetString("phone")
		phone, err := digits(phone)
		if err != nil {
			return err
		}
		return connected(cmd, func(_ string, c *wa.Client) error {
			number, err := c.Login(cmd.Context(), phone, func(qr string) {
				fmt.Println("\nHP: Setelan > Perangkat tertaut > Tautkan perangkat, lalu scan:")
				qrterminal.GenerateHalfBlock(qr, qrterminal.L, os.Stdout)
			}, func(code string) {
				fmt.Printf("\nHP: Perangkat tertaut > Tautkan dengan nomor telepon, lalu masukkan: %s\n", code)
			})
			if err != nil {
				return err
			}
			fmt.Printf("Login sebagai %s. Menarik riwayat, bisa beberapa menit. Biarkan HP tetap online...\n", number)
			return syncAndReport(cmd, c, false, 30*time.Second)
		})
	},
}

var syncCmd = &cobra.Command{
	Use:   "sync",
	Short: "Tarik pesan baru",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, _ []string) error {
		follow, _ := cmd.Flags().GetBool("follow")
		return connected(cmd, func(dir string, c *wa.Client) error {
			if follow {
				l, err := ipc.Listen(filepath.Join(dir, socket))
				if err != nil {
					return err
				}
				defer l.Close()
				go ipc.Serve(cmd.Context(), l, func(r ipc.Request) ipc.Response {
					if r.Cmd != "send" {
						return ipc.Response{Error: "perintah tidak dikenal: " + r.Cmd}
					}
					id, err := c.Send(cmd.Context(), r.Chat, r.Text)
					if err != nil {
						return ipc.Response{Error: err.Error()}
					}
					return ipc.Response{ID: id}
				})
			}
			return syncAndReport(cmd, c, follow, 5*time.Second)
		})
	},
}

var logoutCmd = &cobra.Command{
	Use:   "logout",
	Short: "Cabut perangkat ini, lalu hapus sesi dan riwayat di komputer ini",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, _ []string) error {
		fmt.Print("Sesi dan riwayat chat di komputer ini akan dihapus. Chat di HP tidak tersentuh. Lanjut? [y/N] ")
		answer, _ := bufio.NewReader(cmd.InOrStdin()).ReadString('\n')
		if strings.ToLower(strings.TrimSpace(answer)) != "y" {
			return errors.New("dibatalkan")
		}
		return connected(cmd, func(dir string, c *wa.Client) error {
			if err := c.Logout(cmd.Context()); err != nil {
				return fmt.Errorf("perangkat belum dicabut, jadi tidak ada yang dihapus: %w", err)
			}
			c.Close()
			if err := app.Wipe(dir); err != nil {
				return err
			}
			fmt.Println("Sudah logout.")
			return nil
		})
	},
}

func init() {
	loginCmd.Flags().String("phone", "", "pakai kode pairing untuk nomor ini, misalnya 62812xxxx")
	syncCmd.Flags().Bool("follow", false, "tetap tersambung sampai Ctrl+C")
}

func syncAndReport(cmd *cobra.Command, c *wa.Client, follow bool, quiet time.Duration) error {
	if follow && c.LoggedIn() {
		fmt.Println("Tersambung terus. Ctrl+C untuk berhenti.")
	}
	if err := c.Sync(cmd.Context(), follow, quiet); err != nil {
		return err
	}
	messages, err := c.DB.CountMessages()
	if err != nil {
		return err
	}
	fmt.Printf("Tersimpan: %d pesan.\n", messages)
	return nil
}

// digits merapikan nomor seperti "+62 812-3456" jadi "628123456".
func digits(phone string) (string, error) {
	out := strings.NewReplacer("+", "", " ", "", "-", "").Replace(phone)
	if strings.Trim(out, "0123456789") != "" {
		return "", fmt.Errorf("nomor tidak valid: %q", phone)
	}
	if strings.HasPrefix(out, "0") {
		return "", errors.New("pakai kode negara, misalnya 62812xxxx, bukan 0812xxxx")
	}
	return out, nil
}
