// Package endpoint holds the one refusal shared by every client of the retired
// upstream services. A client with no configured address returns ErrUnavailable
// before it dials, so callers tell "nothing to reach" apart with errors.Is.
package endpoint

import "errors"

// ErrUnavailable is what a client of a retired upstream service returns,
// wrapped or bare, when no address is configured for it. It never dials.
var ErrUnavailable = errors.New("endpoint not available: the reasonix.io service no longer runs")
