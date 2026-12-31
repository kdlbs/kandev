package sqlite

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/task/recoveryoperation"
)

const (
	transferTableGitHubAutomation      = "github_task_pr_automation_options"
	transferTableGitHubAutomationState = "github_task_ci_pr_state"
	transferTableGitLabAutomation      = "gitlab_task_mr_automation_options"
	transferTableGitLabAutomationState = "gitlab_task_mr_state"
	transferTableForkApprovalClaims    = "github_fork_ci_approval_claims"
	transferTableGitHubTaskOptions     = "github_task_ci_options"
	transferTableGitLabTaskOptions     = "gitlab_task_mr_options"

	transferColumnPRNumber = "pr_number"
	transferColumnState    = "state"

	transferAnySwitchOn = `(auto_fix_enabled OR auto_merge_enabled OR prompt_on_review_requested OR prompt_on_merged OR prompt_on_closed)`
	// transferAttemptUnsettled selects a repair that a session has not finished.
	// A late write can leave state after the unlink that nobody could remove, so
	// it counts only while its pull request is linked.
	transferAttemptUnsettled = `(auto_fix_attempt_state IN ('queued', 'running') AND EXISTS (
		SELECT 1 FROM github_task_prs linked WHERE linked.task_id = github_task_ci_pr_state.task_id
			AND linked.repository_id = github_task_ci_pr_state.repository_id
			AND linked.pr_number = github_task_ci_pr_state.pr_number AND linked.detached_at IS NULL))`
)

// transferSettledRule tells the rows that can still act from the settled ones,
// which do not keep a task in its workspace.
type transferSettledRule struct {
	// columns and linkColumns, of github_task_prs, are the ones unsettled reads.
	columns, linkColumns []string
	unsettled            string
	// rebind is set when settled rows follow the task to its destination
	// repositories. The others belong to the workspace and stay as history.
	rebind bool
	// selection is a JSON list of repository IDs that follows as well.
	selection string
	// conclude is the assignment and condition that end interrupted work, whose
	// record names the source repository and would never match again.
	conclude [2]string
}

var transferSettledRules = map[string]transferSettledRule{
	transferTableGitHubAutomation: {unsettled: transferAnySwitchOn, rebind: true, columns: transferSwitchColumns},
	transferTableGitLabAutomation: {unsettled: transferAnySwitchOn, rebind: true, columns: transferSwitchColumns},
	transferTableGitHubAutomationState: {unsettled: transferAttemptUnsettled, rebind: true,
		columns: []string{string(transferReachTask), transferColumnPRNumber, "auto_fix_attempt_state", "last_merge_result", "last_error", "last_error_kind"},
		// Automation holds the task while it merges, so this attempt has no owner left.
		conclude: [2]string{`last_merge_result = 'failed', last_error_kind = 'auto_merge',
			last_error = 'merge PR: previous automatic merge attempt did not reach a terminal state'`, `last_merge_result = 'in_flight'`},
		linkColumns: []string{string(transferReachTask), columnRepositoryID, transferColumnPRNumber, "detached_at"}},
	// Work of a merge request is covered by its queue entry, turn and reservation.
	transferTableGitLabAutomationState: {unsettled: `1 = 0`, rebind: true},
	transferTableForkApprovalClaims:    {unsettled: `state = 'claimed'`, columns: []string{transferColumnState}},
	transferTableRecoveryOperations: {unsettled: `state = '` + recoveryoperation.StateRunning + `'`, rebind: true,
		columns: []string{transferColumnState, "selected_repository_ids_json"}, selection: "selected_repository_ids_json"},
}

var transferSwitchColumns = []string{
	"auto_fix_enabled", "auto_merge_enabled", "prompt_on_review_requested", "prompt_on_merged", "prompt_on_closed",
}

// settleTransferRelation adds the settled rule of an authority relation. Without
// the columns the rule reads, every row counts as unsettled.
func (r *Repository) settleTransferRelation(ctx context.Context, relation *transferRepositoryRelation) error {
	rule, ok := transferSettledRules[relation.table]
	if !ok {
		return nil
	}
	if ok, err := r.relationHasColumns(ctx, relation.table, rule.columns...); err != nil || !ok {
		return err
	}
	if len(rule.linkColumns) > 0 {
		if ok, err := r.relationHasColumns(ctx, transferTableGitHubTaskPRs, rule.linkColumns...); err != nil || !ok {
			return err
		}
	}
	relation.settled = &rule
	return nil
}

// rebindSettledTransferRows moves the settled rows of the task to the
// destination repositories.
func (r *Repository) rebindSettledTransferRows(
	ctx context.Context, tx *sqlx.Tx, catalog transferRepositoryCatalog, remap *transferRepositoryRemap,
) error {
	for _, relation := range catalog.authority {
		if relation.settled == nil || !relation.settled.rebind {
			continue
		}
		predicate, args, ok := transferReachPredicate(relation, remap.scope)
		if !ok {
			continue
		}
		for source, destination := range remap.mapping {
			steps := [][2]string{{source, destination}}
			if relation.automation {
				// Rows under the destination repository are leftovers of an earlier
				// stay there and follow no linked change. They trade places, because
				// a move keeps every row and the key holds only one of the two.
				parked := "transfer:" + destination
				steps = [][2]string{{destination, parked}, {source, destination}, {parked, source}}
			}
			for _, step := range steps {
				if _, err := tx.ExecContext(ctx, r.db.Rebind(`UPDATE "`+relation.table+`" SET repository_id = ? WHERE `+predicate+` AND repository_id = ?`),
					append(append([]interface{}{step[1]}, args...), step[0])...); err != nil {
					return fmt.Errorf("rebind %s: %w", relation.table, err)
				}
			}
		}
		if conclude := relation.settled.conclude; conclude[0] != "" {
			if _, err := tx.ExecContext(ctx, r.db.Rebind(`UPDATE "`+relation.table+`" SET `+conclude[0]+` WHERE `+predicate+` AND `+conclude[1]), args...); err != nil {
				return fmt.Errorf("conclude %s: %w", relation.table, err)
			}
		}
		if relation.settled.selection == "" {
			continue
		}
		if err := r.rebindTransferSelection(ctx, tx, relation, predicate, args, remap.mapping); err != nil {
			return err
		}
	}
	return r.settleTransferTaskOptions(ctx, tx, catalog, remap.scope.taskID)
}

// settleTransferTaskOptions closes the task-wide options of the workspace the
// task leaves. Their version lets clients prefer the moved settings to a late
// answer or push that precedes them.
func (r *Repository) settleTransferTaskOptions(
	ctx context.Context, tx *sqlx.Tx, catalog transferRepositoryCatalog, taskID string,
) error {
	if catalog.taskMRAutomation {
		if _, err := tx.ExecContext(ctx, r.db.Rebind(`UPDATE `+transferTableGitLabTaskOptions+`
			SET automation_revision = automation_revision + 1 WHERE task_id = ?`), taskID); err != nil {
			return err
		}
	}
	if !catalog.taskAutomation {
		return nil
	}
	// The next start of the backend copies the switches of an unmarked row to every
	// pull request without settings. Rows from before those settings existed were
	// marked at the last start, so this one has nothing to hand down.
	now := r.nowUTC()
	_, err := tx.ExecContext(ctx, r.db.Rebind(`UPDATE `+transferTableGitHubTaskOptions+` SET
			pr_scope_migrated_at = COALESCE(pr_scope_migrated_at, ?),
			updated_at = CASE WHEN updated_at < ? THEN ? ELSE updated_at END
		WHERE task_id = ?`), now, now, now, taskID)
	return err
}

func (r *Repository) rebindTransferSelection(
	ctx context.Context, tx *sqlx.Tx, relation transferRepositoryRelation,
	predicate string, args []interface{}, mapping map[string]string,
) error {
	column := relation.settled.selection
	var stored []string
	if err := tx.SelectContext(ctx, &stored, r.db.Rebind(
		`SELECT DISTINCT `+column+` FROM "`+relation.table+`" WHERE `+predicate), args...); err != nil {
		return err
	}
	for _, selection := range stored {
		if strings.TrimSpace(selection) == "" {
			continue
		}
		var selected []string
		if err := json.Unmarshal([]byte(selection), &selected); err != nil {
			return fmt.Errorf("decode %s.%s: %w", relation.table, column, err)
		}
		for i, repositoryID := range selected {
			if destination, ok := mapping[repositoryID]; ok {
				selected[i] = destination
			}
		}
		rebound, err := json.Marshal(selected)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, r.db.Rebind(`UPDATE "`+relation.table+`" SET `+column+` = ? WHERE `+predicate+` AND `+column+` = ?`),
			append(append([]interface{}{string(rebound)}, args...), selection)...); err != nil {
			return fmt.Errorf("rebind %s.%s: %w", relation.table, column, err)
		}
	}
	return nil
}
