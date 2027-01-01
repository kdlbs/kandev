//go:build !darwin

package lifecycle

import "testing"

func linuxGuestTestPath(_ *testing.T, path string) string {
	return path
}
