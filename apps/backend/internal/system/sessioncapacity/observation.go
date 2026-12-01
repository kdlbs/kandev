package sessioncapacity

import (
	"context"
	"time"
)

// Observation is a point-in-time read of the live admission controller. It is
// returned only when a caller asks for it and never changes settings or queue
// ownership. InUse and GradeInUse are absent when the population is unknown;
// GradeLimits is always present and empty when no grade limit applies.
type Observation struct {
	Policy             string         `json:"policy"`
	Enabled            bool           `json:"enabled"`
	Known              bool           `json:"known"`
	InUse              *int           `json:"in_use,omitempty"`
	Limit              int            `json:"limit"`
	GradeInUse         map[string]int `json:"grade_in_use,omitempty"`
	GradeLimits        map[string]int `json:"grade_limits"`
	NeedsConfiguration bool           `json:"needs_configuration,omitempty"`
	ObservedAt         time.Time      `json:"observed_at"`
}

// ObservationSource is implemented by targets that can read their live
// admission population.
type ObservationSource interface {
	SessionCapacityObservation(context.Context) Observation
}

// ReadObservation returns nil when the target cannot observe its population.
func (s *Service) ReadObservation(ctx context.Context) *Observation {
	source, ok := s.target.(ObservationSource)
	if !ok {
		return nil
	}
	observation := source.SessionCapacityObservation(ctx)
	if observation.GradeLimits == nil {
		observation.GradeLimits = map[string]int{}
	}
	return &observation
}
