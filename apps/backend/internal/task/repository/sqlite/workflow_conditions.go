package sqlite

import (
	"encoding/json"
	"fmt"

	wfmodels "github.com/kandev/kandev/internal/workflow/models"
)

func encodeWorkflowCompletionConditions(conditions *wfmodels.CompletionConditions) (any, error) {
	if conditions == nil {
		return nil, nil
	}
	if err := conditions.Validate(); err != nil {
		return nil, err
	}
	data, err := json.Marshal(conditions)
	if err != nil {
		return nil, fmt.Errorf("marshal workflow completion conditions: %w", err)
	}
	return string(data), nil
}
