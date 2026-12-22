// Package instanceauth derives credentials scoped to an agentctl instance.
package instanceauth

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
)

// Derive binds an instance identity to the current task control credential.
func Derive(controlToken, instanceID string) string {
	mac := hmac.New(sha256.New, []byte(controlToken))
	_, _ = mac.Write([]byte("kandev-agentctl-instance-auth-v1\x00"))
	_, _ = mac.Write([]byte(instanceID))
	return hex.EncodeToString(mac.Sum(nil))
}
