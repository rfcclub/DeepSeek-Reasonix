package serve

import (
	"net"
	"net/http"
	"os"
	"time"
)

// healthPath answers a self-check from the machine that hosts the kernel. It is
// deliberately not an API: no runtimes are opened, nothing is mutated, and the
// only caller it serves is one already on this host.
const healthPath = "/healthz"

// daemonStartedAt approximates process start. Initialisation order guarantees
// this runs before any listener accepts a connection, which is all uptime needs.
var daemonStartedAt = time.Now()

type runtimeHealthView struct {
	ID       string `json:"id"`
	Root     string `json:"root"`
	Model    string `json:"model,omitempty"`
	ReadOnly bool   `json:"read_only"`
}

type healthView struct {
	OK            bool                `json:"ok"`
	PID           int                 `json:"pid"`
	UptimeSeconds int                 `json:"uptime_seconds"`
	MeshInstance  string              `json:"mesh_instance,omitempty"`
	Runtimes      []runtimeHealthView `json:"runtimes"`
}

// healthz reports the few facts a self-check needs: the process, how long it has
// been up, which runtimes it serves, and the model each runtime resolved. A
// resident agent's own turn cannot read the token file, so requiring one here
// left every diagnosis with no way in; loopback-only keeps that door narrow.
func (h *Hub) healthz(w http.ResponseWriter, r *http.Request) {
	if !healthCallerAllowed(r) {
		// A bare 404: the remote caller does not need a machine-readable code to
		// explain why a path it was never offered is absent.
		http.NotFound(w, r)
		return
	}
	view := healthView{
		OK:            true,
		PID:           os.Getpid(),
		UptimeSeconds: int(time.Since(daemonStartedAt).Seconds()),
		MeshInstance:  os.Getenv("MESH_INSTANCE_ID"),
		Runtimes:      make([]runtimeHealthView, 0, 1),
	}
	for _, rt := range h.Runtimes() {
		if rt.Server == nil {
			// A pane driven by a kernel on another machine has no controller
			// here; its health is that machine's to report.
			continue
		}
		ctrl := rt.Server.Controller()
		view.Runtimes = append(view.Runtimes, runtimeHealthView{
			ID:       rt.ID,
			Root:     ctrl.WorkspaceRoot(),
			Model:    ctrl.ModelRef(),
			ReadOnly: !rt.writable(),
		})
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, view)
}

// healthCallerAllowed pins a self-check to the machine: the TCP peer and the
// Host header must both be loopback. RemoteAddr is used rather than the
// X-Forwarded-For aware client IP, so a proxy cannot lend a remote caller the
// host's authority, and Host keeps a rebound page from reading through the
// listener.
func healthCallerAllowed(r *http.Request) bool {
	return loopbackPeer(r) && isLoopbackHost(hostOnlyName(r.Host))
}

func loopbackPeer(r *http.Request) bool {
	host := r.RemoteAddr
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
