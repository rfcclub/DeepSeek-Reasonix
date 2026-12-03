package serve

import (
	"reasonix/internal/ext/plugin"
)

// projectHost is one project folder's plugin host. Every runtime opening that
// folder registers on the same host, so the folder's MCP servers run once for
// the folder instead of once per conversation; the host closes when the last
// runtime of the folder does.
//
// A folder's servers stay invisible to another folder: the host is per root,
// not per daemon, and boot is only ever handed the host of the root it builds.
type projectHost struct {
	host *plugin.Host
	refs int
}

// acquireProjectHost returns root's host, creating it on first use and counting
// this runtime as one more pane that needs it. The host belongs to the hub, so
// boot is told it is shared (Options.SharedHost) and leaves closing it alone.
func (h *Hub) acquireProjectHost(root string) *plugin.Host {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.projectHosts == nil {
		h.projectHosts = map[string]*projectHost{}
	}
	entry := h.projectHosts[root]
	if entry == nil {
		entry = &projectHost{host: plugin.NewHost()}
		h.projectHosts[root] = entry
	}
	entry.refs++
	return entry.host
}

// releaseProjectHost retires one runtime's claim on root. The last pane of a
// folder closes its servers; while another pane still works there, they stay
// running — a conversation ending is not the project ending.
func (h *Hub) releaseProjectHost(root string) {
	if root == "" {
		return
	}
	h.mu.Lock()
	entry := h.projectHosts[root]
	if entry == nil {
		h.mu.Unlock()
		return
	}
	entry.refs--
	last := entry.refs <= 0
	if last {
		delete(h.projectHosts, root)
	}
	h.mu.Unlock()
	if last {
		entry.host.Close()
	}
}

// closeProjectHosts is Shutdown's half. Every runtime is released by then, so
// normally there is nothing left; this covers a host an interrupted Open
// created and never handed on.
func (h *Hub) closeProjectHosts() {
	h.mu.Lock()
	hosts := h.projectHosts
	h.projectHosts = map[string]*projectHost{}
	h.mu.Unlock()
	for _, entry := range hosts {
		entry.host.Close()
	}
}
