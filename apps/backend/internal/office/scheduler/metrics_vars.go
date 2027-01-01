package scheduler

import "strings"

// metricLabel builds a "k1=v1;k2=v2;..." label string for an expvar map key.
// Routing counters themselves are published by the shared dynamic router.
func metricLabel(pairs ...string) string {
	if len(pairs)%2 != 0 {
		return ""
	}
	parts := make([]string, 0, len(pairs)/2)
	for i := 0; i < len(pairs); i += 2 {
		parts = append(parts, pairs[i]+"="+pairs[i+1])
	}
	return strings.Join(parts, ";")
}
