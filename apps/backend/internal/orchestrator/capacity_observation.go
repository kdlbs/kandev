package orchestrator

import (
	"context"
	"maps"

	"github.com/kdlbs/kandev/apps/backend/internal/system/sessioncapacity"
)

// SessionCapacityObservation projects the admission controller's current
// reading for the settings API. It reads the same population and lock as
// admission and never grants, releases or dispatches work.
func (s *Service) SessionCapacityObservation(ctx context.Context) sessioncapacity.Observation {
	observation, err := s.CurrentSessionCeilingObservation(ctx)
	result := sessioncapacity.Observation{
		Policy:             observation.Policy,
		Enabled:            observation.Limit != unlimitedSessionCeiling,
		Known:              err == nil && observation.Known,
		Limit:              observation.Limit,
		GradeLimits:        map[string]int{},
		NeedsConfiguration: observation.NeedsConfiguration,
		ObservedAt:         observation.ObservedAt,
	}
	maps.Copy(result.GradeLimits, observation.GradeLimits)
	if result.Known {
		inUse := observation.InUse
		result.InUse = &inUse
		result.GradeInUse = maps.Clone(observation.GradeInUse)
	}
	return result
}
