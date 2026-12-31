package tui

import (
	"context"
	"errors"
	"time"

	tea "charm.land/bubbletea/v2"
)

// Run membuka layar sampai user keluar. sync jalan selama layar terbuka dan memanggil changed setiap ada yang baru.
// Kalau sync berhenti karena error, layarnya ikut ditutup.
func Run(ctx context.Context, b Backend, sync func(ctx context.Context, changed func()) error) error {
	m, err := newModel(b)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	p := tea.NewProgram(m, tea.WithContext(ctx), tea.WithFPS(30))

	dirty := make(chan struct{}, 1)
	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case <-dirty:
			}
			time.Sleep(100 * time.Millisecond) // pesan beruntun digabung jadi satu gambar ulang
			select {
			case <-dirty:
			default:
			}
			p.Send(reloadMsg{})
		}
	}()
	synced := make(chan error, 1)
	go func() {
		err := sync(ctx, func() {
			select {
			case dirty <- struct{}{}:
			default:
			}
		})
		synced <- err
		if err != nil {
			p.Quit()
		}
	}()
	_, err = p.Run()
	cancel()
	return errors.Join(<-synced, err)
}
