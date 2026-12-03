package serve

import (
	"context"
	"log/slog"

	"reasonix/internal/assembly/boot"
	"reasonix/internal/contract/config"
	"reasonix/internal/ext/plugin"
)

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

// PrewarmIdentity starts the daemon's identity servers now, before any
// conversation exists, so a message that arrives while the daemon is idle is
// still answered. It is the one thing a hub cannot do for itself: the servers
// are declared in the user's config, and reading that config is the host's
// call, not the hub's.
//
// home is the daemon root the servers were described against; specs must come
// from boot.IdentitySpecs so a runtime build recognises the clients started
// here instead of spawning its own.
func (h *Hub) PrewarmIdentity(ctx context.Context, specs []plugin.Spec) {
	host := h.IdentityHost()
	if host == nil || len(specs) == 0 {
		return
	}
	go func() {
		for _, spec := range specs {
			if _, err := host.EnsureConnected(ctx, spec); err != nil {
				// Logged once and not retried here: the first runtime that needs
				// the server retries through its own registration path.
				slog.Warn("serve: identity server did not start with the daemon", "server", spec.Name, "err", err)
			}
		}
	}()
}

// IdentitySpecsFor is PrewarmIdentity's other half: the daemon-level servers of
// this machine's config, described against the hub's home.
func IdentitySpecsFor(home string) []plugin.Spec {
	cfg, err := config.LoadForRootReadOnly(home)
	if err != nil {
		slog.Warn("serve: identity servers were not read from config", "err", err)
		return nil
	}
	return boot.IdentitySpecs(cfg, home, nil)
}
