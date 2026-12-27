package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/kandev/kandev/internal/task/models"
)

const canonicalDeliveryTurnIDPrefix = "agent-delivery-turn-"

func canonicalDeliveryTurnID(streamID string, sequence int64) string {
	return fmt.Sprintf("%s%s-%d", canonicalDeliveryTurnIDPrefix, streamID, sequence)
}

// stampTurnWorkflowInvocationTx records the prompted turn whose completion
// endpoint this self-started turn continues. Consecutive self-started turns
// name the same prompted turn. A predecessor from another step, entry or owner
// epoch, or a self-started one that records no prompted turn, leaves the turn
// without a continuation. An accepted prompt counts as the predecessor before
// its publication.
func (r *Repository) stampTurnWorkflowInvocationTx(ctx context.Context, tx stepTransitionTx, turn *models.Turn) error {
	// The key marks every self-started turn; an empty value continues nothing.
	turn.Metadata[models.TurnMetaKeyWorkflowInvocationTurnID] = ""
	if _, owned := turn.Metadata[models.TurnMetaKeyWorkflowSessionOwnerEpochAtStart]; !owned {
		return nil
	}
	driver := r.db.DriverName()
	query := fmt.Sprintf(`
		SELECT id, COALESCE(NULLIF(metadata, ''), '{}') FROM task_session_turns turn_row
		WHERE turn_row.task_session_id = ? AND %s AND NOT (%s)
		ORDER BY turn_row.started_at DESC, turn_row.created_at DESC, turn_row.id DESC
		LIMIT 1
	`, turnAuthorityPredicate(driver, "turn_row"),
		turnMetadataFlagPredicate(driver, "turn_row", models.TurnMetaKeyLifecycleOnly))
	var predecessorID, metadataRaw string
	err := tx.QueryRowContext(ctx, r.db.Rebind(query), turn.TaskSessionID).Scan(&predecessorID, &metadataRaw)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	predecessor, err := decodeStepCompletionMetadata(metadataRaw)
	if err != nil {
		return err
	}
	if !models.SameWorkflowOwnerVisit(predecessor, turn.Metadata) {
		return nil
	}
	if inherited, selfStarted := predecessor[models.TurnMetaKeyWorkflowInvocationTurnID]; selfStarted {
		predecessorID = models.StringFromAny(inherited)
	} else if strings.HasPrefix(predecessorID, canonicalDeliveryTurnIDPrefix) {
		return nil
	}
	turn.Metadata[models.TurnMetaKeyWorkflowInvocationTurnID] = predecessorID
	return nil
}
