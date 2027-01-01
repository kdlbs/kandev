package shared

import "runtime"

// ProviderWorkloadProbeSupported requires an OS implementation that can
// attribute background work to a provider independently of its workspace.
func ProviderWorkloadProbeSupported() bool {
	switch runtime.GOOS {
	case "linux", "darwin", "windows":
		return true
	default:
		return false
	}
}
