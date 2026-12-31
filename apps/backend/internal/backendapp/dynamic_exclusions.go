package backendapp

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"

	taskmodels "github.com/kandev/kandev/internal/task/models"
)

// taskSessionExcludedProviders reads the durable provider exclusions stored on
// one task session. Missing sessions are not an error: native/utility route
// owners use synthetic session IDs that have no task_sessions row.
func taskSessionExcludedProviders(ctx context.Context, getSession func(context.Context, string) (*taskmodels.TaskSession, error), sessionID string) ([]string, error) {
	if getSession == nil || sessionID == "" {
		return nil, nil
	}
	session, err := getSession(ctx, sessionID)
	if errors.Is(err, sql.ErrNoRows) || errors.Is(err, taskmodels.ErrTaskSessionNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if session == nil || session.Metadata == nil {
		return nil, nil
	}
	raw, ok := session.Metadata[taskmodels.SessionMetaKeyDynamicExcludedProviders]
	if !ok || raw == nil {
		return nil, nil
	}
	payload, err := json.Marshal(raw)
	if err != nil {
		return nil, err
	}
	var providers []string
	if err := json.Unmarshal(payload, &providers); err != nil {
		return nil, err
	}
	out := make([]string, 0, len(providers))
	for _, provider := range providers {
		if provider = strings.TrimSpace(provider); provider != "" {
			out = append(out, provider)
		}
	}
	return out, nil
}
