package gui

import (
	"context"
	"time"

	"fyne.io/fyne/v2"
)

const (
	defaultAutomaticSyncInterval = 2 * time.Second
	fastAutomaticSyncInterval    = 350 * time.Millisecond
	fastAutomaticSyncBurst       = 12 * time.Second
	automaticSyncFailureBackoff  = 9 * time.Second
)

// StartAutomaticSync keeps local history current using adaptive polling:
// calm 2s idle checks, automatically boosting to 350ms for 12s after any send,
// receive, or delivery confirmation so active chats feel near-instant without
// extra idle battery or ESP32 load. Empty checks stay local to the node and do
// not create LoRa traffic.
func (w *Window) StartAutomaticSync() {
	w.startAutomaticSyncWithRates(
		defaultAutomaticSyncInterval,
		fastAutomaticSyncInterval,
		fastAutomaticSyncBurst,
	)
}

func (w *Window) startAutomaticSync(interval time.Duration) {
	fast := fastAutomaticSyncInterval
	if interval < fast {
		fast = interval
	}
	w.startAutomaticSyncWithRates(interval, fast, fastAutomaticSyncBurst)
}

func (w *Window) startAutomaticSyncWithRates(idleInterval, fastInterval, burstWindow time.Duration) {
	if w == nil || idleInterval <= 0 || w.automaticSyncCancel != nil {
		return
	}
	if fastInterval <= 0 || fastInterval > idleInterval {
		fastInterval = idleInterval
	}
	if burstWindow < 0 {
		burstWindow = 0
	}
	ctx, cancel := context.WithCancel(context.Background())
	wake := make(chan struct{}, 1)
	w.automaticSyncCancel = cancel
	w.automaticSyncWake = wake
	w.automaticSyncBurst = burstWindow
	go w.runAutomaticSync(ctx, idleInterval, fastInterval, wake)
}

// boostAutomaticSync temporarily switches the background poller into its fast
// burst cadence so Delivery ACKs and active back-and-forth replies arrive with
// minimal polling wait.
func (w *Window) boostAutomaticSync() {
	if w == nil {
		return
	}
	burst := w.automaticSyncBurst
	if burst <= 0 {
		burst = fastAutomaticSyncBurst
	}
	deadline := time.Now().Add(burst).UnixNano()
	for {
		current := w.automaticSyncBoostUntil.Load()
		if current >= deadline {
			break
		}
		if w.automaticSyncBoostUntil.CompareAndSwap(current, deadline) {
			break
		}
	}
	if wake := w.automaticSyncWake; wake != nil {
		select {
		case wake <- struct{}{}:
		default:
		}
	}
}

func (w *Window) nextAutomaticSyncInterval(now time.Time, idleInterval, fastInterval time.Duration) time.Duration {
	if boostUntil := w.automaticSyncBoostUntil.Load(); boostUntil > now.UnixNano() {
		return fastInterval
	}
	return idleInterval
}

func (w *Window) runAutomaticSync(
	ctx context.Context,
	idleInterval time.Duration,
	fastInterval time.Duration,
	wake <-chan struct{},
) {
	timer := time.NewTimer(w.nextAutomaticSyncInterval(time.Now(), idleInterval, fastInterval))
	defer timer.Stop()

	resetTimer := func(d time.Duration) {
		if !timer.Stop() {
			select {
			case <-timer.C:
			default:
			}
		}
		timer.Reset(d)
	}

	for {
		select {
		case <-ctx.Done():
			return
		case <-wake:
			// Switch immediately from a long idle sleep to the fast burst rate.
			resetTimer(w.nextAutomaticSyncInterval(time.Now(), idleInterval, fastInterval))
		case now := <-timer.C:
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
			resetTimer(w.nextAutomaticSyncInterval(time.Now(), idleInterval, fastInterval))
		}
	}
}

// StopAutomaticSync releases the background timer when the window exits.
func (w *Window) StopAutomaticSync() {
	if w == nil || w.automaticSyncCancel == nil {
		return
	}
	w.automaticSyncCancel()
	w.automaticSyncCancel = nil
	w.automaticSyncWake = nil
}
