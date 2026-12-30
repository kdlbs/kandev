package codexappserver

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/kandev/kandev/internal/common/sessioncatalog"
	protocol "github.com/kandev/kandev/pkg/codexappserver"
)

var (
	errModelListMalformed = errors.New("codex model/list page is malformed")
	errModelListBound     = errors.New("codex model/list exceeded its bounds")
	errModelListCursor    = errors.New("codex model/list repeated a cursor")
)

// ReadModelCatalog follows every model/list page within the task-probe bounds.
// A page that cannot be followed fails the whole read, so a partial catalogue
// is never reported as complete by either the live adapter or the task helper.
func ReadModelCatalog(ctx context.Context, client *protocol.Client) ([]sessioncatalog.Choice, error) {
	choices := make([]sessioncatalog.Choice, 0)
	seenCursors := make(map[string]struct{})
	seenModels := make(map[string]struct{})
	var cursor *string
	payload := 0
	for range sessioncatalog.MaxTaskProbePages {
		raw, err := client.CallRaw(ctx, protocol.MethodModelList, protocol.ModelListParams{Cursor: cursor})
		if err != nil {
			return nil, err
		}
		payload += len(raw)
		if payload > sessioncatalog.MaxTaskProbePayloadBytes {
			return nil, errModelListBound
		}
		var page struct {
			Data       *[]protocol.Model `json:"data"`
			NextCursor *string           `json:"nextCursor"`
		}
		if err := json.Unmarshal(raw, &page); err != nil || page.Data == nil {
			return nil, errModelListMalformed
		}
		if choices, err = appendModelChoices(choices, *page.Data, seenModels); err != nil {
			return nil, err
		}
		if page.NextCursor == nil {
			return choices, nil
		}
		next := *page.NextCursor
		if next == "" {
			return nil, errModelListMalformed
		}
		if _, repeated := seenCursors[next]; repeated {
			return nil, errModelListCursor
		}
		seenCursors[next] = struct{}{}
		cursor = &next
	}
	return nil, errModelListBound
}

func appendModelChoices(choices []sessioncatalog.Choice, models []protocol.Model, seen map[string]struct{}) ([]sessioncatalog.Choice, error) {
	for _, model := range models {
		id := model.Model
		if id == "" {
			id = model.ID
		}
		if strings.TrimSpace(id) == "" {
			return nil, errModelListMalformed
		}
		if _, duplicate := seen[id]; duplicate {
			return nil, errModelListMalformed
		}
		seen[id] = struct{}{}
		name := model.DisplayName
		if name == "" {
			name = id
		}
		choices = append(choices, sessioncatalog.Choice{ID: id, Name: name, Description: model.Description})
		if len(choices) > sessioncatalog.MaxTaskProbeChoices {
			return nil, errModelListBound
		}
	}
	return choices, nil
}
