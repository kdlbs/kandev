package pluginsdk

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type profileModelHost struct {
	dataRecordingHost
	in ReplaceProfileModelInput
}

func (h *profileModelHost) AgentProfileModels() AgentProfileModelWriter { return h }

func (h *profileModelHost) Replace(_ context.Context, in ReplaceProfileModelInput) (*ReplaceProfileModelResult, error) {
	h.in = in
	return &ReplaceProfileModelResult{Outcome: ProfileModelConflict, CurrentModel: "saved"}, nil
}

func TestAgentProfileModelsReplace(t *testing.T) {
	in := ReplaceProfileModelInput{ProfileID: "profile-1", Field: ProfileModelFallback, Expected: "old", Model: "new"}

	impl := &profileModelHost{}
	writer, ok := AgentProfileModels(dialHostOverBufconn(t, impl))
	require.True(t, ok)
	result, err := writer.Replace(context.Background(), in)
	require.NoError(t, err)
	require.Equal(t, in, impl.in)
	require.Equal(t, &ReplaceProfileModelResult{Outcome: ProfileModelConflict, CurrentModel: "saved"}, result)

	writer, ok = AgentProfileModels(dialHostOverBufconn(t, &dataRecordingHost{}))
	require.True(t, ok)
	_, err = writer.Replace(context.Background(), in)
	require.Equal(t, codes.Unimplemented, status.Code(err))
}
