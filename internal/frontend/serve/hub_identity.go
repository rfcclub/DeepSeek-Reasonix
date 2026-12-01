package serve

import "reasonix/internal/ext/plugin"

// identityHost is the daemon's own plugin host. Every runtime the hub opens
// receives it, so a server declared `scope = "identity"` (mesh, Telegram,
// memory) runs once for the daemon instead of once per project — and a
// closing a conversation does not take the resident agent off the mesh.
//
// The hub owns the host: it is created with the hub and closed by Shutdown,
// never by Close(id).
func (h *Hub) IdentityHost() *plugin.Host {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.identityHost
}

// newIdentityHost gives the hub its daemon host. A host the caller already
// assembled is adopted instead of replaced: the serve frontend builds the
// window's first pane before the hub exists, and that build must have
// registered the identity servers on the host the hub will hand to every
// later pane — otherwise the daemon's own session owns the mesh process and
// closing that conversation takes the resident agent off the bus.
func newIdentityHost(adopted *plugin.Host) *plugin.Host {
	if adopted != nil {
		return adopted
	}
	return plugin.NewHost()
}

// closeIdentityHost is the daemon going away; every runtime is already closed
// by the time Shutdown gets here. A host the caller assembled is the caller's
// to close — releasing it here would kill the servers a still-running window
// depends on.
func (h *Hub) closeIdentityHost() {
	h.mu.Lock()
	host := h.identityHost
	owned := h.ownsIdentityHost
	h.identityHost = nil
	h.mu.Unlock()
	if owned && host != nil {
		host.Close()
	}
}
