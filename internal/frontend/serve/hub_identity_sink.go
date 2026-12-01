package serve

import (
	"reasonix/internal/base/nilutil"
	"reasonix/internal/contract/event"
)

// identityFanout is where the daemon's plugin host announces: every open pane,
// because the server that spoke (mesh, the Telegram poller, the memory store)
// belongs to the daemon and outlives any one conversation. A single sink would
// show a status change in whichever pane built last and hide it everywhere
// else — and closing that pane would silence the daemon's status for good.
type identityFanout struct{ hub *Hub }

// Emit hands the notice to each pane open at this moment. Nothing to deliver to
// is normal: the daemon starts before the first conversation does.
func (f identityFanout) Emit(e event.Event) {
	for _, sink := range f.hub.openPaneSinks() {
		sink.Emit(e)
	}
}

// openPaneSinks copies the sinks of the open panes, so a sink that writes to a
// frontend never runs under the hub's lock.
func (h *Hub) openPaneSinks() []event.Sink {
	h.mu.RLock()
	defer h.mu.RUnlock()
	out := make([]event.Sink, 0, len(h.paneSinks))
	for _, sink := range h.paneSinks {
		out = append(out, sink)
	}
	return out
}

// rememberPaneSink records where a pane's own notices go. The sink is the one
// the controller emits into, decoration included — the same sink a rebuild
// reuses — so a daemon notice reaches the frontend exactly like the pane's own.
func (h *Hub) rememberPaneSink(id string, sink event.Sink) {
	if nilutil.IsNil(sink) {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.paneSinks == nil {
		h.paneSinks = map[string]event.Sink{}
	}
	h.paneSinks[id] = sink
}

// forgetPaneSink drops a pane that is gone: a closed conversation has no client
// left to show a daemon-level notice to.
func (h *Hub) forgetPaneSink(id string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.paneSinks, id)
}
