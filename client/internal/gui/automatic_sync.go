package gui

import (
	"context"
	"time"

	"fyne.io/fyne/v2"
)

const (
	defaultAutomaticSyncInterval = 2 * time.Second
	automaticSyncFailureBackoff  = 9 * time.Second
)

// StartAutomaticSync keeps local history current while the desktop client is
// open. Empty checks stay local to the node and do not create LoRa traffic.
func (w *Window) StartAutomaticSync() {
	w.startAutomaticSync(defaultAutomaticSyncInterval)
}

func (w *Window) startAutomaticSync(interval time.Duration) {
	if w == nil || interval <= 0 || w.automaticSyncCancel != nil {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	w.automaticSyncCancel = cancel
	go w.runAutomaticSync(ctx, interval)
}

func (w *Window) runAutomaticSync(ctx context.Context, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			fyne.Do(func() {
				if now.Before(w.automaticSyncRetryAfter) {
					return
				}
				if w.connectedNodeID == 0 {
					w.startNodeConnection(true)
					return
				}
				w.startMessageSync(false)
			})
		}
	}
}

// StopAutomaticSync releases the background ticker when the window exits.
func (w *Window) StopAutomaticSync() {
	if w == nil || w.automaticSyncCancel == nil {
		return
	}
	w.automaticSyncCancel()
	w.automaticSyncCancel = nil
}
