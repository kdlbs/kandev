package stepusage

import (
	"sort"
	"time"
)

// Span is a half-open interval [Start, End).
type Span struct {
	Start time.Time
	End   time.Time
}

// union merges overlapping spans and drops empty ones.
func union(spans []Span) []Span {
	sorted := make([]Span, 0, len(spans))
	for _, s := range spans {
		if s.End.After(s.Start) {
			sorted = append(sorted, s)
		}
	}
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].Start.Before(sorted[j].Start) })
	merged := sorted[:0]
	for _, s := range sorted {
		last := len(merged) - 1
		if last >= 0 && !s.Start.After(merged[last].End) {
			if s.End.After(merged[last].End) {
				merged[last].End = s.End
			}
			continue
		}
		merged = append(merged, s)
	}
	return merged
}

// subtract removes cuts from spans.
func subtract(spans, cuts []Span) []Span {
	cuts = union(cuts)
	var out []Span
	for _, s := range spans {
		start := s.Start
		for _, c := range cuts {
			if !c.End.After(start) || !c.Start.Before(s.End) {
				continue
			}
			if c.Start.After(start) {
				out = append(out, Span{start, c.Start})
			}
			start = c.End
		}
		if s.End.After(start) {
			out = append(out, Span{start, s.End})
		}
	}
	return out
}

// intersect returns the parts of spans inside bounds. bounds must be disjoint.
func intersect(spans, bounds []Span) []Span {
	var out []Span
	for _, s := range spans {
		for _, b := range bounds {
			start, end := s.Start, s.End
			if b.Start.After(start) {
				start = b.Start
			}
			if b.End.Before(end) {
				end = b.End
			}
			if end.After(start) {
				out = append(out, Span{start, end})
			}
		}
	}
	return out
}

func millis(spans []Span) int64 {
	var total time.Duration
	for _, s := range spans {
		total += s.End.Sub(s.Start)
	}
	return total.Milliseconds()
}
