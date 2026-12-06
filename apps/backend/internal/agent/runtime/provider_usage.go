package runtime

import (
	"context"
	"time"

	agentsettingsmodels "github.com/kandev/kandev/internal/agent/settings/models"
)

// ProviderUsageAdmission supplies the observation deadline for a candidate
// whose default credential source can be established before dispatch.
type ProviderUsageAdmission func(context.Context, string, *agentsettingsmodels.AgentProfile) func(time.Time) time.Time

func (r *ProfileExecutionResolver) SetProviderUsageAdmission(admit ProviderUsageAdmission) {
	r.providerUsageAdmission = admit
}
