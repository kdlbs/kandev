package subproc

import "maps"

// WithoutAutolaunchSessionBus returns overrides without an unset session bus
// selection. An empty or autolaunch value would replace the explicit address
// that agentctl exported to its children, so the child inherits that address
// instead. The caller's map is never modified.
func WithoutAutolaunchSessionBus(overrides map[string]string) map[string]string {
	value, ok := overrides[ghSessionBusAddressEnv]
	if !ok || (value != "" && value != ghAutolaunchSessionBusAddress) {
		return overrides
	}
	result := maps.Clone(overrides)
	delete(result, ghSessionBusAddressEnv)
	return result
}
