package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/kandev/kandev/internal/analytics/models"
	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/common/usagehistory"
)

func (r *Repository) ReadLiveUsageSource(ctx context.Context, workspace, task, session string) (models.LiveUsageSource, error) {
	identity, ok := authn.IdentityFromContext(ctx)
	if !ok || identity.UserID == "" || workspace == "" || task == "" || session == "" ||
		!usagehistory.WorkspaceAllowed(ctx, workspace) {
		return models.LiveUsageSource{}, ErrUsageNotVisible
	}
	options := sql.TxOptions{ReadOnly: true}
	if r.ro.DriverName() == usageDriverPostgres {
		options.Isolation = sql.LevelRepeatableRead
	}
	tx, err := r.ro.BeginTxx(ctx, &options)
	if err != nil {
		return models.LiveUsageSource{}, err
	}
	defer func() { _ = tx.Rollback() }()

	source, err := r.resolveLiveUsageSourceTx(ctx, tx, identity, workspace, task, session)
	if err != nil {
		return models.LiveUsageSource{}, err
	}
	return source, tx.Commit()
}

func (r *Repository) resolveLiveUsageSourceTx(ctx context.Context, tx *sqlx.Tx, identity authn.Identity, workspace, task, session string) (models.LiveUsageSource, error) {
	target, organization, unsafeMetadata, err := r.readLiveUsageTargetTx(ctx, tx, workspace, task, session)
	if err != nil {
		return models.LiveUsageSource{}, err
	}
	if !identity.Synthetic && (identity.Instance || identity.OrgID != organization) {
		return models.LiveUsageSource{}, ErrUsageNotVisible
	}
	source := models.LiveUsageSource{
		ScopeID: target.ScopeID, TaskIncarnationID: target.TaskIncarnationID, SessionIncarnationID: target.SessionIncarnationID,
		Ineligible: unsafeMetadata || target.Forked,
	}
	if !source.Ineligible {
		source.Ineligible, err = r.liveUsageSourceUnsafeTx(ctx, tx, target, organization)
		if err != nil {
			return models.LiveUsageSource{}, err
		}
	}
	if !source.Ineligible {
		source.TranscriptID = target.ExternalSessionID
		reported, err := r.agentReportedUsageTx(ctx, tx, target.SessionID)
		if err != nil {
			return models.LiveUsageSource{}, err
		}
		if reported != nil && reported.Reported {
			source.AgentReportedUsage = &models.AgentReportedUsage{
				Reported:    true,
				InputTokens: scalarUsageToken(reported.Tokens.InputTokens), OutputTokens: scalarUsageToken(reported.Tokens.OutputTokens),
				CacheReadTokens: scalarUsageToken(reported.Tokens.CacheReadTokens), CacheWriteTokens: scalarUsageToken(reported.Tokens.CacheWriteTokens),
				ReasoningTokens: scalarUsageToken(reported.Tokens.ReasoningTokens), TotalTokens: scalarUsageToken(reported.Tokens.TotalTokens),
				CostSubcents: reported.CostSubcents, Currency: reported.Currency,
			}
		}
	}
	return source, nil
}

func (r *Repository) readLiveUsageTargetTx(ctx context.Context, tx *sqlx.Tx, workspace, task, session string) (retainedTarget, string, bool, error) {
	target := retainedTarget{WorkspaceID: workspace, TaskID: task, SessionID: session}
	var organization, metadata, resumeToken string
	var taskCreated time.Time
	err := tx.QueryRowxContext(ctx, r.db.Rebind(`SELECT COALESCE(w.org_id,''), t.created_at,
		COALESCE(NULLIF(ts.queue_incarnation_id,''),ts.id), COALESCE(ts.metadata,'{}'), COALESCE(e.resume_token,'')
		FROM task_sessions ts JOIN tasks t ON t.id=ts.task_id JOIN workspaces w ON w.id=t.workspace_id
		LEFT JOIN executors_running e ON e.session_id=ts.id AND e.task_id=t.id
		WHERE w.id=? AND t.id=? AND ts.id=?`), workspace, task, session).
		Scan(&organization, &taskCreated, &target.SessionIncarnationID, &metadata, &resumeToken)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrUsageNotVisible
	}
	if err != nil {
		return retainedTarget{}, "", false, err
	}
	target.ScopeID = usageScopeID(workspace, organization)
	target.TaskIncarnationID = usageTaskIncarnationID(taskCreated)
	transcript, forked, parseErr := usageTranscriptMetadata(metadata)
	if transcript == "" {
		transcript = resumeToken
	}
	target.ExternalSessionID, target.Forked = transcript, forked
	return target, organization, parseErr != nil || strings.TrimSpace(transcript) != transcript, nil
}

func (r *Repository) liveUsageSourceUnsafeTx(ctx context.Context, tx *sqlx.Tx, target retainedTarget, organization string) (bool, error) {
	unsafe, err := r.liveUsageSourceGuardedTx(ctx, tx, target, organization)
	if err != nil || unsafe || target.ExternalSessionID == "" {
		return unsafe, err
	}
	foreign, err := r.usageRetainedSourceCrossesScopeTx(ctx, tx, target)
	if err != nil || foreign {
		return foreign, err
	}
	return r.usageLiveTranscriptCrossesScopeTx(ctx, tx, target, organization)
}

// These guards outlive retained observations and can deny a live read without
// creating a scope, an adoption record, or a new source guard.
func (r *Repository) liveUsageSourceGuardedTx(ctx context.Context, tx *sqlx.Tx, target retainedTarget, organization string) (bool, error) {
	var guarded bool
	err := tx.GetContext(ctx, &guarded, r.db.Rebind(`SELECT EXISTS(SELECT 1 FROM usage_scope_fences
		WHERE state <> ? AND ((fence_kind='workspace' AND fence_id=?) OR (fence_kind='organization' AND fence_id=?)))
		OR EXISTS(SELECT 1 FROM task_transfer_audit WHERE task_id=? AND result IN ('transferred','idempotent_replay'))
		OR EXISTS(SELECT 1 FROM usage_collection_contexts WHERE context_id=? AND (scope_id<>? OR mixed<>0))
		OR EXISTS(SELECT 1 FROM usage_collection_source_guards WHERE source_hash=? AND (scope_hash<>? OR mixed<>0 OR erased<>0))`),
		usageFenceActive, target.WorkspaceID, organization, target.TaskID, sourceContextKey(target), target.ScopeID,
		usageSourceGuardHash("usage-transcript", target.ExternalSessionID), usageSourceGuardHash("usage-scope", target.ScopeID))
	return guarded, err
}
