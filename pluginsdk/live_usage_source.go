package pluginsdk

import pluginv1 "github.com/kdlbs/kandev/pluginsdk/proto/kandev/plugin/v1"

type LiveUsageSourceStatus string

const (
	LiveUsageSourceEligible     LiveUsageSourceStatus = "eligible"
	LiveUsageSourceNoTranscript LiveUsageSourceStatus = "no_transcript"
	LiveUsageSourceIneligible   LiveUsageSourceStatus = "ineligible"
)

// LiveUsageSource authorizes an estimate from the current session's transcript.
// It grants no access to retained usage. TranscriptID is set only when eligible.
type LiveUsageSource struct {
	Status       LiveUsageSourceStatus
	TranscriptID string
	// AgentReportedUsage is present only on Hosts that advertise it.
	AgentReportedUsage *UsageAgentReportedUsageV1
}

func (s *LiveUsageSource) toProto() *pluginv1.LiveUsageSource {
	if s == nil {
		return nil
	}
	return &pluginv1.LiveUsageSource{Status: string(s.Status), TranscriptId: s.TranscriptID, AgentReportedUsage: s.AgentReportedUsage.toProto()}
}

func liveUsageSourceFromProto(s *pluginv1.LiveUsageSource) *LiveUsageSource {
	if s == nil {
		return nil
	}
	return &LiveUsageSource{Status: LiveUsageSourceStatus(s.GetStatus()), TranscriptID: s.GetTranscriptId(), AgentReportedUsage: usageAgentReportedUsageV1FromProto(s.GetAgentReportedUsage())}
}
