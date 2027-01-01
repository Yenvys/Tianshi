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

// pasteCmd dijalankan TUI sebagai proses terpisah, lihat app.ClipboardImage.
var pasteCmd = &cobra.Command{Use: "tempel-gambar", Hidden: true, RunE: func(*cobra.Command, []string) error {
	dir, err := app.Dir()
	if err != nil {
		return err
	}
	path, err := app.ClipboardImage(filepath.Join(dir, "media"))
	if err != nil {
		return err
	}
	fmt.Print(path)
	return nil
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
			Alias: c.Alias,
			Send: func(chat, text, replyTo string) error {
				_, err := c.Send(ctx, chat, text, replyTo)
				return err
			},
			MarkRead:    func(chat, upto string, notify bool) error { return c.MarkRead(ctx, chat, upto, notify) },
			Receipts:    cfg.ReadReceipts,
			Seen:        *cfg.StatusSeen,
			SetSeen:     func(on bool) error { return app.SaveStatusSeen(dir, on) },
			SetReceipts: func(on bool) error { return app.SaveReceipts(dir, on) },
			Audience:    func() (store.Audience, error) { return c.Audience(ctx) },
			SetAudience: func(a store.Audience) error { return c.SetAudience(ctx, a) },
			Version:     cmd.Root().Version,
			Online:      c.Online,
			Me:          c.Number() + "@s.whatsapp.net",
			React:       func(chat, id, emoji string) error { return c.React(ctx, chat, id, emoji) },
			Pin:         func(chat, id string, d time.Duration) error { return c.Pin(ctx, chat, id, d) },
			Star:        func(chat, id string, on bool) error { return c.Star(ctx, chat, id, on) },
			Edit:        func(chat, id, text string) error { return c.Edit(ctx, chat, id, text) },
			Delete:      func(chat, id string, everyone bool) error { return c.Delete(ctx, chat, id, everyone) },
			Forward:     func(chat, id, to string) error { return c.Forward(ctx, chat, id, to) },
			SendFile: func(chat, replyTo string, o tui.Outgoing) error {
				return c.SendFile(ctx, chat, replyTo, wa.File{Path: o.Path, Caption: o.Caption, Kind: o.Kind, Full: o.Full, Once: o.Once, Voice: o.Voice})
			},
			PickFile: func() (string, error) {
				exe, err := os.Executable()
				if err != nil {
					return "", err
				}
				out, err := exec.CommandContext(ctx, exe, pickCmd.Name()).Output()
				return string(out), err
			},
			HasImage: app.ClipboardHasImage,
			PasteImage: func() (string, error) {
				exe, err := os.Executable()
				if err != nil {
					return "", err
				}
				out, err := exec.CommandContext(ctx, exe, pasteCmd.Name()).Output()
				return string(out), err
			},
			Vote:         func(chat, id string, option int) error { return c.Vote(ctx, chat, id, option) },
			SendPoll:     func(chat, replyTo, question string, options []string, many bool) error { return c.SendPoll(ctx, chat, replyTo, question, options, many) },
			SendContact:  func(chat, replyTo, name, number string) error { return c.SendContact(ctx, chat, replyTo, name, number) },
			SendPlace:    func(chat, replyTo string, lat, lng float64) error { return c.SendPlace(ctx, chat, replyTo, lat, lng) },
			SyncChannels: func() error { return c.Channels(ctx) },
			SyncPosts:    func(chat string) error { return c.Posts(ctx, chat) },
			About:     func(chat string) (store.About, error) { return c.About(ctx, chat) },
			Rename:    func(chat, name string) error { return c.RenameGroup(ctx, chat, name) },
			SetMember: func(chat, who string, in bool) error { return c.SetMember(ctx, chat, who, in) },
			Leave:     func(chat string) error { return c.LeaveGroup(ctx, chat) },
			Avatar:    c.Avatar,
			SetName:   func(name string) error { return c.SetProfileName(ctx, name) },
			SetInfo:   func(text string) error { return c.SetProfileInfo(ctx, text) },
			SetPhoto:  func(path string) error { return c.SetProfilePhoto(ctx, path) },
			Media:     c.Media,
			Fetch: func(ctx context.Context, chat, id string, ask bool) (string, error) {
				path, _, err := c.Download(ctx, chat, id, ask)
				return path, err
			},
			SaveFile: func(chat, id string) (string, error) {
				path, name, err := c.Download(ctx, chat, id, true)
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
