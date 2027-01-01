package dto

import (
	"testing"

	"github.com/kandev/kandev/internal/task/models"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

type steerProvider struct {
	activity     v1.ForegroundActivity
	steerable    bool
	steerQueried []string
}

func (p *steerProvider) ForegroundActivity(string) v1.ForegroundActivity { return p.activity }

func (p *steerProvider) SteerEligible(sessionID string, _ models.TaskSessionState) bool {
	p.steerQueried = append(p.steerQueried, sessionID)
	return p.steerable
}

// TestEnrichForegroundActivity_OmitsWithdrawnSupportsSteering pins the
// withdrawal contract: even a provider that still exposes eligibility never
// advertises legacy steering on session or summary wire shapes.
func TestEnrichForegroundActivity_OmitsWithdrawnSupportsSteering(t *testing.T) {
	for _, steerable := range []bool{true, false} {
		provider := &steerProvider{activity: v1.ForegroundActivityGenerating, steerable: steerable}
		session := &TaskSessionDTO{ID: "s1", State: models.TaskSessionStateRunning}
		EnrichForegroundActivity(session, provider)
		if session.SupportsSteering {
			t.Fatalf("session SupportsSteering = true for steerable=%v; want false", steerable)
		}
		summary := &TaskSessionSummaryDTO{ID: "s2", State: models.TaskSessionStateRunning}
		EnrichForegroundActivitySummary(summary, provider)
		if summary.SupportsSteering {
			t.Fatalf("summary SupportsSteering = true for steerable=%v; want false", steerable)
		}
		if len(provider.steerQueried) != 0 {
			t.Fatalf("legacy steer eligibility queried: %v", provider.steerQueried)
		}
	}
}

func TestSupportsSteering_NotSetByFromTaskSession(t *testing.T) {
	session := &models.TaskSession{ID: "s3", State: models.TaskSessionStateRunning}
	if FromTaskSession(session).SupportsSteering {
		t.Fatal("FromTaskSession set SupportsSteering; it must remain absent")
	}
}
