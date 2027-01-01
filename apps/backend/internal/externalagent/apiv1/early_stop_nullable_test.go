package apiv1

import (
	"encoding/json"
	"testing"

	"github.com/oapi-codegen/nullable"
	"github.com/stretchr/testify/require"
)

func TestUpdateWorkflowStepEarlyStopPreservesUnsetNullAndValue(t *testing.T) {
	var omitted UpdateWorkflowStepRequest
	encoded, err := json.Marshal(omitted)
	require.NoError(t, err)
	require.JSONEq(t, `{}`, string(encoded))

	var explicitNull UpdateWorkflowStepRequest
	require.NoError(t, json.Unmarshal([]byte(`{"early_stop":null}`), &explicitNull))
	require.True(t, explicitNull.EarlyStop.IsSpecified())
	require.True(t, explicitNull.EarlyStop.IsNull())
	encoded, err = json.Marshal(explicitNull)
	require.NoError(t, err)
	require.JSONEq(t, `{"early_stop":null}`, string(encoded))

	policy := WorkflowEarlyStopPolicy{MaxContinues: 3, Then: User}
	withValue := UpdateWorkflowStepRequest{EarlyStop: nullable.NewNullableWithValue(policy)}
	encoded, err = json.Marshal(withValue)
	require.NoError(t, err)
	require.JSONEq(t, `{"early_stop":{"max_continues":3,"then":"user"}}`, string(encoded))

	var decoded UpdateWorkflowStepRequest
	require.NoError(t, json.Unmarshal(encoded, &decoded))
	require.True(t, decoded.EarlyStop.IsSpecified())
	require.False(t, decoded.EarlyStop.IsNull())
	require.Equal(t, policy, decoded.EarlyStop.MustGet())
}

func TestWorkflowStepCreateAndRenameOmitUnsetEarlyStop(t *testing.T) {
	created, err := json.Marshal(CreateWorkflowStepRequest{Name: "Build", Color: "green"})
	require.NoError(t, err)
	require.JSONEq(t, `{"name":"Build","color":"green"}`, string(created))

	rename := "Renamed"
	renamed, err := json.Marshal(UpdateWorkflowStepRequest{Name: &rename})
	require.NoError(t, err)
	require.JSONEq(t, `{"name":"Renamed"}`, string(renamed))
}
