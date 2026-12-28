package models

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestLatestAgentTurn(t *testing.T) {
	require.Nil(t, LatestAgentTurn(nil))

	agent := &Turn{ID: "agent"}
	for raw, lifecycle := range map[string]bool{
		`true`: true, `1`: true, `"true"`: true, `"1"`: true,
		`false`: false, `0`: false, `"false"`: false, `"yes"`: false, `null`: false, `["1"]`: false,
	} {
		t.Run(raw, func(t *testing.T) {
			newest := &Turn{ID: "newest"}
			require.NoError(t, json.Unmarshal([]byte(`{"lifecycle_only":`+raw+`}`), &newest.Metadata))
			want := newest
			if lifecycle {
				want = agent
				require.Nil(t, LatestAgentTurn([]*Turn{newest}))
			}
			require.Same(t, want, LatestAgentTurn([]*Turn{agent, newest, nil}))
		})
	}
}
