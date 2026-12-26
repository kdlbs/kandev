package sqlite

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
)

// readTransferRepositoryAttachments reads the fields that name the checkouts of
// each attachment.
func (r *Repository) readTransferRepositoryAttachments(
	ctx context.Context, q sqlx.QueryerContext, taskID string,
) ([]models.TaskTransferRepositoryAttachment, error) {
	var rows []struct {
		ID             string `db:"id"`
		RepositoryID   string `db:"repository_id"`
		BaseBranch     string `db:"base_branch"`
		CheckoutBranch string `db:"checkout_branch"`
		Position       int    `db:"position"`
		RelativePath   string `db:"workspace_relative_path"`
		Metadata       string `db:"metadata"`
	}
	if err := sqlx.SelectContext(ctx, q, &rows, r.db.Rebind(`SELECT id, repository_id, COALESCE(base_branch, '') AS base_branch,
		COALESCE(checkout_branch, '') AS checkout_branch, position, workspace_relative_path,
		COALESCE(CAST(metadata AS TEXT), '') AS metadata
		FROM task_repositories WHERE task_id = ? ORDER BY id`), taskID); err != nil {
		return nil, err
	}
	attachments := make([]models.TaskTransferRepositoryAttachment, 0, len(rows))
	for _, row := range rows {
		attachments = append(attachments, models.TaskTransferRepositoryAttachment(row))
	}
	return attachments, nil
}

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
