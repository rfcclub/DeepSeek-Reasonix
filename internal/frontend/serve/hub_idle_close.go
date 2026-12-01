package serve

import (
	"context"
	"log/slog"
	"time"

	"reasonix/internal/contract/config"
)

// idleSweepInterval is how often the background sweep looks. It is finer than
// any sensible threshold, so a pane closes close to when it goes stale rather
// than a whole interval late.
const idleSweepInterval = time.Minute

// idleActivity is when a pane was last interesting: a subscriber attached, a
// turn ran, or input was queued. A zero value means "not yet observed", which
// the sweep reads as now — a pane opened a moment ago is not stale.
func (rt *Runtime) lastActivity() time.Time {
	rt.activityMu.Lock()
	defer rt.activityMu.Unlock()
	return rt.activity
}

// touchActivity records that something happened on this pane.
func (rt *Runtime) touchActivity() {
	rt.activityMu.Lock()
	defer rt.activityMu.Unlock()
	rt.activity = time.Now()
}

// noteViewer records that a client attached (+1) or left (-1). A pane with a
// viewer is being looked at and is never stale.
func (s *Server) noteViewer(delta int) {
	s.viewersMu.Lock()
	s.viewers += delta
	if s.viewers < 0 {
		s.viewers = 0
	}
	viewing := s.viewers > 0
	s.viewersMu.Unlock()
	if viewing && s.viewed != nil {
		s.viewed()
	}
}

// viewers counts the clients attached to this pane right now. The wire log's
// own subscription is not one: it records frames, it does not look at them.
func (s *Server) viewerCount() int {
	s.viewersMu.Lock()
	defer s.viewersMu.Unlock()
	return s.viewers
}

// idle reports whether this pane may be retired. A pane is not idle while a
// client is attached (a browser tab, a phone), while a turn or a background job
// is running, or while input is queued — each is work the person asked for that
// a timer must not interrupt.
func (rt *Runtime) idle(threshold time.Duration, now time.Time) bool {
	if rt.remote != nil || rt.Server == nil {
		return false
	}
	if rt.Server.viewerCount() > 0 {
		return false
	}

	if controllerHasActiveRuntimeWork(rt.Server.Controller()) {
		return false
	}
	if items := rt.Server.Controller().InboxSnapshot().Items; len(items) > 0 {
		return false
	}
	since := rt.lastActivity()
	if since.IsZero() {
		return false
	}
	return now.Sub(since) >= threshold
}

// closeIdleRuntimes retires project panes that have gone stale, keeping the
// home runtime always. order is the hub's open order, so "home" is the first
// local pane — the one the daemon opened for itself.
func (h *Hub) closeIdleRuntimes(threshold time.Duration, now time.Time) {
	if threshold <= 0 {
		return
	}
	local := h.localRuntimes()
	for i, rt := range local {
		if i == 0 {
			continue // the home runtime is the daemon's own conversation
		}
		if !rt.idle(threshold, now) {
			continue
		}
		if err := h.Close(rt.ID); err != nil {
			slog.Warn("serve: close idle runtime", "id", rt.ID, "err", err)
		}
	}
}

// StartIdleSweep runs the sweep on the daemon's own clock until ctx ends. A
// daemon that never sets IdleClose does not start it at all.
func (h *Hub) StartIdleSweep(ctx context.Context) {
	cfg, err := config.LoadForRootReadOnly(config.ReasonixHomeDir())
	if err != nil {
		// A config that cannot be read is not an instruction to start closing
		// panes: the sweep stays off and the daemon keeps working.
		slog.Warn("serve: idle close was not read from config", "err", err)
		return
	}
	minutes := cfg.Serve.IdleCloseMinutes()
	if minutes <= 0 {
		return
	}
	threshold := time.Duration(minutes) * time.Minute
	go func() {
		ticker := time.NewTicker(idleSweepInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case now := <-ticker.C:
				h.closeIdleRuntimes(threshold, now)
			}
		}
	}()
}
