package wire

import (
	"crypto/ed25519"
	"encoding/base64"
	"time"
)

// Control connection frame types.
const (
	FrameChallenge = "challenge"
	FrameHello     = "hello"
	FrameState     = "state"
	FrameHeartbeat = "heartbeat"
	FrameGoodbye   = "goodbye"
)

// Machine states a helper can receive.
const (
	StatePending    = "pending"
	StateOnline     = "online"
	StateDenied     = "denied"
	StateExpired    = "expired"
	StateRevoked    = "revoked"
	StateEnded      = "ended"
	NonceBytes      = 32
	signaturePrefix = "kandev-machine-v1\n"
)

const (
	// HeartbeatInterval is how often a connected helper reports presence. The
	// server answers each heartbeat with the current state.
	HeartbeatInterval = 15 * time.Second
	// LivenessTimeout is how long a helper waits for any frame before it
	// treats the connection as lost and reconnects.
	LivenessTimeout = 3 * HeartbeatInterval
	// CloseRejected tells the helper its machine may not connect, so it must
	// not retry. Other closes are transient.
	CloseRejected = 4403
	// CloseReplaced tells an older connection that a newer one took over.
	CloseReplaced = 4409
)

// Frame is the single JSON envelope used in both directions.
type Frame struct {
	Type      string `json:"type"`
	Nonce     string `json:"nonce,omitempty"`
	MachineID string `json:"machine_id,omitempty"`
	Signature string `json:"signature,omitempty"`
	State     string `json:"state,omitempty"`
}

// IsTerminalState reports whether a state ends the helper's registration.
func IsTerminalState(state string) bool {
	switch state {
	case StateDenied, StateExpired, StateRevoked, StateEnded:
		return true
	}
	return false
}

// SignaturePayload binds a signature to one server nonce, one machine, and the
// control address the helper believes it is talking to.
func SignaturePayload(nonce []byte, machineID, controlURL string) []byte {
	return []byte(signaturePrefix + base64.RawURLEncoding.EncodeToString(nonce) + "\n" + machineID + "\n" + controlURL)
}

// SignHello answers a challenge.
func SignHello(private ed25519.PrivateKey, nonce []byte, machineID, controlURL string) string {
	return base64.RawURLEncoding.EncodeToString(ed25519.Sign(private, SignaturePayload(nonce, machineID, controlURL)))
}

// VerifyHello checks a challenge answer.
func VerifyHello(public ed25519.PublicKey, nonce []byte, machineID, controlURL, signature string) bool {
	raw, err := base64.RawURLEncoding.DecodeString(signature)
	if err != nil || len(raw) != ed25519.SignatureSize {
		return false
	}
	return ed25519.Verify(public, SignaturePayload(nonce, machineID, controlURL), raw)
}
