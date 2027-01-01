package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/Yenvys/tianshi/internal/app"
	"github.com/Yenvys/tianshi/internal/book"
	"github.com/Yenvys/tianshi/internal/store"
	"github.com/Yenvys/tianshi/internal/wa"
)

// offline membuka database tanpa menyambung, jadi aman dijalankan bareng `wa sync --follow`.
func offline(cmd *cobra.Command, fn func(dir string, c *wa.Client, b book.Book) error) error {
	dir, err := app.Dir()
	if err != nil {
		return err
	}
	c, err := wa.Open(cmd.Context(), dir, os.Stderr, debug)
	if err != nil {
		return err
	}
	defer c.Close()
	b, err := book.Open(c.DB, func() (map[string]string, error) { return c.Names(cmd.Context()) }, c.Alias)
	if err != nil {
		return err
	}
	return fn(dir, c, b)
}

var chatsCmd = &cobra.Command{
	Use:   "chats",
	Short: "Daftar chat",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, _ []string) error {
		return offline(cmd, func(_ string, _ *wa.Client, b book.Book) error {
			for _, c := range b.Chats {
				if asJSON(cmd) {
					printJSON(map[string]any{"jid": c.JID, "name": b.Name(c.JID), "time": rfc(c.LastTS), "unread": c.Unread, "pinned": c.Pinned, "archived": c.Archived})
					continue
				}
				unread, note := "", ""
				if c.Unread > 0 {
					unread = fmt.Sprintf("(%d)", c.Unread)
				}
				if c.Pinned {
					note = "  [disematkan]"
				}
				if c.Archived {
					note = "  [arsip]"
				}
				fmt.Printf("%-10s %6s  %s%s\n", short(c.LastTS), unread, b.Name(c.JID), note)
			}
			return nil
		})
	},
}

var readCmd = &cobra.Command{
	Use:   "read <chat>",
	Short: "Tampilkan pesan terakhir di satu chat",
	Args:  cobra.MinimumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		return offline(cmd, func(_ string, c *wa.Client, b book.Book) error {
			jid, err := b.Resolve(strings.Join(args, " "), false)
			if err != nil {
				return err
			}
			n, _ := cmd.Flags().GetInt("number")
			msgs, err := c.DB.Messages(jid, n)
			if err != nil {
				return err
			}
			if len(msgs) == 0 {
				return fmt.Errorf("belum ada pesan dengan %s", b.Name(jid))
			}
			day := ""
			for _, m := range msgs {
				if asJSON(cmd) {
					printMessage(b, m)
					continue
				}
				t := time.Unix(m.TS, 0)
				if d := t.Format("2006-01-02"); d != day {
					day = d
					fmt.Printf("--- %s ---\n", day)
				}
				fmt.Printf("%s %s\n", t.Format("15:04"), b.Line(m))
			}
			return nil
		})
	},
}

var searchCmd = &cobra.Command{
	Use:   "search <kata>",
	Short: "Cari pesan di riwayat lokal",
	Args:  cobra.MinimumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		return offline(cmd, func(_ string, c *wa.Client, b book.Book) error {
			jid, _ := cmd.Flags().GetString("chat")
			if jid != "" {
				var err error
				if jid, err = b.Resolve(jid, false); err != nil {
					return err
				}
			}
			n, _ := cmd.Flags().GetInt("number")
			msgs, err := c.DB.Search(strings.Join(args, " "), jid, n)
			if err != nil {
				return err
			}
			for _, m := range msgs {
				if asJSON(cmd) {
					printMessage(b, m)
					continue
				}
				fmt.Printf("%s | %s | %s\n", time.Unix(m.TS, 0).Format("2006-01-02 15:04"), b.Name(m.Chat), strings.Join(strings.Fields(b.Line(m)), " "))
			}
			if len(msgs) == 0 {
				return errors.New("tidak ketemu")
			}
			return nil
		})
	},
}

var statusCmd = &cobra.Command{
	Use:   "status",
	Short: "Login, pemegang koneksi, ukuran database, dan RAM",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, _ []string) error {
		return offline(cmd, func(dir string, c *wa.Client, b book.Book) error {
			messages, err := c.DB.CountMessages()
			if err != nil {
				return err
			}
			who, pid := app.Holder(dir)
			var ram, size uint64
			if pid > 0 {
				ram = app.RAM(pid)
			}
			files, _ := filepath.Glob(filepath.Join(dir, "*.db*"))
			for _, f := range files {
				if st, err := os.Stat(f); err == nil {
					size += uint64(st.Size())
				}
			}
			if asJSON(cmd) {
				printJSON(map[string]any{"number": c.Number(), "holder": who, "ram_bytes": ram, "db_bytes": size, "chats": len(b.Chats), "messages": messages})
				return nil
			}
			login, conn := "+"+c.Number(), "tidak ada"
			if c.Number() == "" {
				login = "belum login"
			}
			if who != "" {
				conn = fmt.Sprintf("%s, RAM %.1f MB", who, float64(ram)/(1<<20))
			}
			fmt.Printf("Login     %s\nKoneksi   %s\nRiwayat   %d chat, %d pesan\nDatabase  %.1f MB di %s\n",
				login, conn, len(b.Chats), messages, float64(size)/(1<<20), dir)
			return nil
		})
	},
}

func init() {
	for _, c := range []*cobra.Command{chatsCmd, readCmd, searchCmd, statusCmd} {
		c.Flags().Bool("json", false, "satu objek JSON per baris")
	}
	readCmd.Flags().IntP("number", "n", 50, "jumlah pesan")
	searchCmd.Flags().IntP("number", "n", 50, "jumlah hasil, yang terbaru didahulukan")
	searchCmd.Flags().String("chat", "", "cari di satu chat saja")
}

func asJSON(cmd *cobra.Command) bool { on, _ := cmd.Flags().GetBool("json"); return on }

func printJSON(v any) {
	e := json.NewEncoder(os.Stdout)
	e.SetEscapeHTML(false)
	e.Encode(v)
}

func printMessage(b book.Book, m store.Message) {
	printJSON(map[string]any{
		"chat": m.Chat, "chat_name": b.Name(m.Chat), "id": m.ID, "sender": m.Sender, "sender_name": b.Name(m.Sender), "from_me": m.FromMe,
		"time": rfc(m.TS), "kind": m.Kind, "text": m.Text, "quoted_id": m.QuotedID, "edited": m.EditedTS > 0, "revoked": m.Revoked, "status": m.Status,
	})
}

func rfc(ts int64) string { return time.Unix(ts, 0).Format(time.RFC3339) }

// short: jam untuk hari ini, tanggal untuk yang lebih lama.
func short(ts int64) string {
	t := time.Unix(ts, 0)
	if t.Format("2006-01-02") == time.Now().Format("2006-01-02") {
		return t.Format("15:04")
	}
	return t.Format("2006-01-02")
}
