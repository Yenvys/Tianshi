package tui

import (
	"context"
	"errors"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/Yenvys/Tianshi/internal/store"
)

// Run membuka layar sampai user keluar. sync jalan selama layar terbuka dan memanggil changed setiap ada yang baru,
// dan incoming untuk pesan yang perlu diberitahukan.
// Kalau sync berhenti karena error, layarnya ikut ditutup.
func Run(ctx context.Context, b Backend, sync func(ctx context.Context, changed func(), incoming func(store.Message)) error) error {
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
		}, func(x store.Message) { p.Send(incomingMsg(x)) })
		synced <- err
		if err != nil {
			p.Quit()
		}
	}()
	_, err = p.Run()
	if last := m.player; last != nil {
		m.stopPlayer()
		for range last.out { // tunggu ffmpeg dan ffplay berhenti
		}
	}
	m.stopPics()
	m.loaders.Wait()
	cancel()
	return errors.Join(<-synced, err)
}
