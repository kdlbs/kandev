package process

import (
	"time"

	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/common/logger"
)

// slowTeardownThreshold is when stage timings become visible without debug logs.
const slowTeardownThreshold = 10 * time.Second

// teardownStages records how long each step of a shutdown took.
type teardownStages struct {
	started time.Time
	last    time.Time
	fields  []zap.Field
}

func newTeardownStages() *teardownStages {
	now := time.Now()
	return &teardownStages{started: now, last: now}
}

// mark closes the stage that ran since the previous mark.
func (s *teardownStages) mark(name string) {
	now := time.Now()
	s.fields = append(s.fields, zap.Duration(name, now.Sub(s.last)))
	s.last = now
}

func (s *teardownStages) report(log *logger.Logger, message string) {
	total := time.Since(s.started)
	s.fields = append(s.fields, zap.Duration("total", total))
	if total >= slowTeardownThreshold {
		log.Warn(message, s.fields...)
		return
	}
	log.Debug(message, s.fields...)
}
