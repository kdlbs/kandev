package handlers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestWorkflowConditions(t *testing.T) {
	t.Run("conditions-1", func(t *testing.T) {
		for _, test := range []struct {
			name    string
			fields  map[string]json.RawMessage
			allowed bool
			status  int
		}{
			{name: "omitted", fields: map[string]json.RawMessage{}, allowed: true},
			{name: "set", fields: map[string]json.RawMessage{"completion_conditions": json.RawMessage(`{"version":1}`)}, status: http.StatusBadRequest},
			{name: "cleared", fields: map[string]json.RawMessage{"completion_conditions": json.RawMessage("null")}, status: http.StatusBadRequest},
		} {
			t.Run(test.name, func(t *testing.T) {
				recorder := httptest.NewRecorder()
				ctx, _ := gin.CreateTestContext(recorder)
				allowed := rejectExternalWorkflowCompletionConditions(ctx, test.fields)
				require.Equal(t, test.allowed, allowed)
				if !test.allowed {
					require.Equal(t, test.status, recorder.Code)
					require.Contains(t, recorder.Body.String(), "workflow settings API")
				}
			})
		}
	})
}
