package sqlite

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
)

// validateTransferRepositoryAttachments refuses attachments bound to source
// registration state: a branch policy, a remote contribution, or a managed
// contribution destination, which names a source credential. Any non-null
// contribution value is refused, valid or not, and unreadable metadata cannot
// prove its absence. None is interpreted or copied.
func (r *Repository) validateTransferRepositoryAttachments(ctx context.Context, tx *sqlx.Tx, taskID string) error {
	var attachments []struct {
		BranchPolicyID string `db:"branch_policy_id"`
		Metadata       string `db:"metadata"`
	}
	if err := tx.SelectContext(ctx, &attachments, r.db.Rebind(`SELECT COALESCE(branch_policy_id, '') AS branch_policy_id,
		COALESCE(CAST(metadata AS TEXT), '') AS metadata FROM task_repositories WHERE task_id = ?`), taskID); err != nil {
		return err
	}
	for _, attachment := range attachments {
		if attachment.BranchPolicyID != "" {
			return repositoryTransferConflict(repoerrors.TaskTransferRepositoryUnsupported, "repository branch policy is bound to the source")
		}
		if transferAttachmentHasContribution(attachment.Metadata) {
			return repositoryTransferConflict(repoerrors.TaskTransferRepositoryUnsupported, "contribution is bound to the source")
		}
	}
	return nil
}

func transferAttachmentHasContribution(metadata string) bool {
	if strings.TrimSpace(metadata) == "" {
		return false
	}
	var decoded map[string]json.RawMessage
	if err := json.Unmarshal([]byte(metadata), &decoded); err != nil {
		return true
	}
	for _, key := range []string{models.RemoteContributionMetadataKey, models.ContributionDestinationMetadataKey} {
		if raw, ok := decoded[key]; ok && strings.TrimSpace(string(raw)) != jsonNull {
			return true
		}
	}
	return false
}
