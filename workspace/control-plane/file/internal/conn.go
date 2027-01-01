// Connection seams between the core (stateful logic) and the transport
// (WS streams). Production wiring: Server implements both (ws.go /
// server.go). Unit tests swap in fakes (server_test.go) to drive the
// full enroll -> bind -> command flow without sockets. Nil seams are
// valid: without an EdgeTransport the caller returns the pending
// challenge itself and delivers it; without an RxNotifier, binding
// expiry is silent locally.
package controlplane

import "github.com/pointflick/control-plane/internal/model"

// EdgeTransport delivers a bind challenge to the edge connection that
// currently hosts the ring (false = edge unreachable -> bind denied).
type EdgeTransport interface {
	SendChallenge(edgeID int, frame model.ChallengeFrame) bool
}

// RxNotifier reports binding termination to the rx stream owner
// (session_expired frame). Reasons match docs/09 session_expired.
type RxNotifier interface {
	SessionExpired(rxID int, reason string)
}
