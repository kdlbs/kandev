package pluginsdk

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestLiveUsageActionContext(t *testing.T) {
	before := VerifiedActionContext{
		ActorID: "user", WorkspaceID: "workspace", TaskID: "task", SessionID: "session",
	}
	require.Equal(t, before, verifiedActionContextFromProto(before.toProto()))

	for _, source := range []LiveUsageSource{
		{Status: LiveUsageSourceEligible, TranscriptID: "local-transcript"},
		{Status: LiveUsageSourceNoTranscript},
		{Status: LiveUsageSourceIneligible},
	} {
		before.LiveUsageSource = &source
		require.Equal(t, before, verifiedActionContextFromProto(before.toProto()))
	}
}
