package analytics

import "time"

// RollingStatsRange returns the inclusive UTC cutoff and length of a bounded
// Stats range. Callers choose their own default for unbounded or missing keys.
func RollingStatsRange(key string) (*time.Time, int) {
	var days int
	switch key {
	case "week":
		days = 7
	case "month":
		days = 30
	default:
		return nil, 0
	}
	start := time.Now().UTC().AddDate(0, 0, -days)
	return &start, days
}
