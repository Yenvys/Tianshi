package cli

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/mdp/qrterminal/v3"
	"github.com/spf13/cobra"

	"github.com/Yenvys/tianshi/internal/app"
	"github.com/Yenvys/tianshi/internal/book"
	"github.com/Yenvys/tianshi/internal/wa"
)

var loginCmd = &cobra.Command{
	Use:   "login",
	Short: "Tautkan ke WhatsApp lewat QR atau kode pairing",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, _ []string) error {
		phone, _ := cmd.Flags().GetString("phone")
		phone, err := book.Digits(phone)
		if err != nil {
			return err
		}
		return connected(cmd, func(_ string, c *wa.Client) error {
			if err := loginWith(cmd.Context(), c, phone); err != nil {
				return err
			}
			return syncAndReport(cmd.Context(), c, false, 30*time.Second)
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
			ctx, cancel := context.WithCancel(cmd.Context())
			defer cancel()
			if follow {
				l, err := serve(ctx, dir, c, func() {
					fmt.Println("Koneksi diambil alih tampilan layar penuh.")
					cancel()
				})
				if err != nil {
					return err
				}
				defer l.Close()
			}
			return syncAndReport(ctx, c, follow, 5*time.Second)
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

func promptLogin(ctx context.Context, r io.Reader, c *wa.Client) error {
	fmt.Print("Belum login. Masukkan nomor untuk kode pairing (mis. 62812xxxx), atau tekan Enter untuk QR: ")
	line, err := bufio.NewReader(r).ReadString('\n')
	if err != nil && (!errors.Is(err, io.EOF) || strings.TrimSpace(line) == "") {
		if errors.Is(err, io.EOF) {
			return wa.ErrNotLoggedIn
		}
		return err
	}
	phone, err := book.Digits(strings.TrimSpace(line))
	if err != nil {
		return err
	}
	return loginWith(ctx, c, phone)
}

func loginWith(ctx context.Context, c *wa.Client, phone string) error {
	number, err := c.Login(ctx, phone, func(qr string) {
		fmt.Println("\nHP: Setelan > Perangkat tertaut > Tautkan perangkat, lalu scan:")
		qrterminal.GenerateHalfBlock(qr, qrterminal.L, os.Stdout)
	}, func(code string) {
		fmt.Printf("\nHP: Perangkat tertaut > Tautkan dengan nomor telepon, lalu masukkan: %s\n", code)
	})
	if err != nil {
		return err
	}
	fmt.Printf("Login sebagai %s. Menarik riwayat, bisa beberapa menit. Biarkan HP tetap online...\n", number)
	return nil
}

func syncAndReport(ctx context.Context, c *wa.Client, follow bool, quiet time.Duration) error {
	if follow && c.LoggedIn() {
		fmt.Println("Tersambung terus. Ctrl+C untuk berhenti.")
	}
	if err := c.Sync(ctx, follow, quiet); err != nil {
		return err
	}
	messages, err := c.DB.CountMessages()
	if err != nil {
		return err
	}
	fmt.Printf("Tersimpan: %d pesan.\n", messages)
	return nil
}
