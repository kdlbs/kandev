package sqlite

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/db/dialect"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
)

// transferRepositoryReach names how a relation row is reachable from the
// moving task.
type transferRepositoryReach string

const (
	transferReachTask        transferRepositoryReach = "task_id"
	transferReachOwnerTask   transferRepositoryReach = "owner_task_id"
	transferReachSession     transferRepositoryReach = "session_id"
	transferReachTaskSession transferRepositoryReach = "task_session_id"
	transferReachEnvironment transferRepositoryReach = "task_environment_id"
	transferReachChangeSet   transferRepositoryReach = "change_set_id"
)

var transferRepositoryReaches = []transferRepositoryReach{
	transferReachTask, transferReachOwnerTask, transferReachSession,
	transferReachTaskSession, transferReachEnvironment, transferReachChangeSet,
}

// transferRepositoryRelation is one catalogued relation holding repository
// references.
type transferRepositoryRelation struct {
	table          string
	repoColumns    []string
	reaches        []transferRepositoryReach
	providerRecord bool
}

const (
	transferTableRepositories          = "repositories"
	transferTableTaskEnvironments      = "task_environments"
	transferTableTaskRepositories      = "task_repositories"
	transferTableTaskSessions          = "task_sessions"
	transferTableDeliveryLedger        = "task_delivery_ledger"
	transferTableGitHubPRWatches       = "github_pr_watches"
	transferTableGitHubTaskPRs         = "github_task_prs"
	transferTableTaskReviewFindings    = "task_review_findings"
	transferTableRecoveryOperations    = "task_environment_recovery_operations"
	transferTableRecoveryArtifacts     = "task_environment_recovery_artifacts"
	transferTablePluginInstances       = "plugin_instances"
	transferTableTurnRepositoryChanges = "turn_repository_changes"
	transferProviderGitHub             = "github"
	transferProviderGitHubHost         = "https://github.com"
)

// transferRepositoryRemapRelations are rebound in place. Each has a stable
// text `id` and a `repository_id` column.
var transferRepositoryRemapRelations = []transferRepositoryRelation{
	{table: transferTableTaskRepositories, reaches: []transferRepositoryReach{transferReachTask}},
	{table: transferTableTaskSessions, reaches: []transferRepositoryReach{transferReachTask}},
	{table: tableTaskEnvRepos, reaches: []transferRepositoryReach{transferReachEnvironment}},
	{table: transferTableDeliveryLedger, reaches: []transferRepositoryReach{transferReachTask}},
	{table: transferTableGitHubPRWatches, reaches: []transferRepositoryReach{transferReachTask}, providerRecord: true},
	{table: transferTableGitHubTaskPRs, reaches: []transferRepositoryReach{transferReachTask}, providerRecord: true},
	{table: "gitlab_mr_watches", reaches: []transferRepositoryReach{transferReachTask}, providerRecord: true},
	{table: "gitlab_task_mrs", reaches: []transferRepositoryReach{transferReachTask}, providerRecord: true},
	{table: transferTableTaskReviewFindings, reaches: []transferRepositoryReach{transferReachTask}},
}

// transferRepositoryAuthorityRelations can still act with source repository
// authority. Any reachable row keeps the task in its workspace.
var transferRepositoryAuthorityRelations = map[string]struct{}{
	transferTableRecoveryOperations:     {},
	transferTableRecoveryArtifacts:      {},
	"github_fork_ci_approval_claims":    {},
	"github_task_ci_pr_state":           {},
	"github_task_pr_automation_options": {},
	"gitlab_task_mr_automation_options": {},
	"gitlab_task_mr_state":              {},
	transferTablePluginInstances:        {},
	"turn_history_cleanup_intents":      {},
}

// transferRepositoryHistoryRelations are not operational references and stay
// unchanged: settled turn provenance, the immutable recovery fence (already
// refused by its unmapped workspace ownership), and the unread legacy
// task_environments.repository_id column kept by migrated databases.
var transferRepositoryHistoryRelations = map[string]struct{}{
	transferTableTurnRepositoryChanges:      {},
	"workspace_inventory_recovery_receipts": {},
	transferTableTaskEnvironments:           {},
}

// transferRepositoryCatalog is the present subset of the reference catalog
// plus every unclassified relation that can reach the task.
type transferRepositoryCatalog struct {
	remap      []transferRepositoryRelation
	authority  []transferRepositoryRelation
	unknown    []transferRepositoryRelation
	changeSets bool
}

func (c transferRepositoryCatalog) tables() []string {
	tables := []string{transferTableRepositories, transferTableTaskEnvironments}
	for _, group := range [][]transferRepositoryRelation{c.remap, c.authority, c.unknown} {
		for _, relation := range group {
			tables = append(tables, relation.table)
		}
	}
	return tables
}

// transferRepositoryScope is the set of rows through which a relation can
// reach the moving task.
type transferRepositoryScope struct {
	taskID         string
	sessionIDs     []string
	environmentIDs []string
	changeSetIDs   []string
}

// transferRepositoryRemap is a validated mapping ready to apply.
type transferRepositoryRemap struct {
	mapping    map[string]string
	references []models.TaskTransferRepositoryReference
}

// ReadTaskTransferRepositorySnapshot reads the task's repository references and
// the destination registrations a transfer mapping can use.
func (r *Repository) ReadTaskTransferRepositorySnapshot(
	ctx context.Context, taskID, destinationWorkspaceID string,
) (*models.TaskTransferRepositorySnapshot, error) {
	catalog, err := r.inspectTransferRepositoryCatalog(ctx)
	if err != nil {
		return nil, err
	}
	snapshot, _, err := r.readTransferRepositorySnapshot(ctx, r.ro, catalog, taskID, destinationWorkspaceID)
	return snapshot, err
}

func (r *Repository) inspectTransferRepositoryCatalog(ctx context.Context) (transferRepositoryCatalog, error) {
	var catalog transferRepositoryCatalog
	changeSets, err := r.relationHasColumns(ctx, "turn_change_sets", "id", "task_id")
	if err != nil {
		return catalog, err
	}
	catalog.changeSets = changeSets
	for _, relation := range transferRepositoryRemapRelations {
		columns := []string{"id", columnRepositoryID}
		for _, reach := range relation.reaches {
			columns = append(columns, string(reach))
		}
		present, err := r.relationHasColumns(ctx, relation.table, columns...)
		if err != nil {
			return catalog, err
		}
		if present {
			relation.repoColumns = []string{columnRepositoryID}
			catalog.remap = append(catalog.remap, relation)
		}
	}
	tables, err := r.transferRelationTableNames(ctx)
	if err != nil {
		return catalog, err
	}
	foreignKeys, err := r.repositoryForeignKeyColumns(ctx)
	if err != nil {
		return catalog, err
	}
	for _, table := range tables {
		if transferRepositoryRemapRelation(table) {
			continue
		}
		if _, history := transferRepositoryHistoryRelations[table]; history {
			continue
		}
		relation, reachable, err := r.discoverTransferRepositoryRelation(ctx, table, foreignKeys[table])
		if err != nil {
			return catalog, err
		}
		if !reachable {
			continue
		}
		if _, authority := transferRepositoryAuthorityRelations[table]; authority {
			catalog.authority = append(catalog.authority, relation)
		} else {
			catalog.unknown = append(catalog.unknown, relation)
		}
	}
	return catalog, nil
}

func transferRepositoryRemapRelation(table string) bool {
	for _, relation := range transferRepositoryRemapRelations {
		if relation.table == table {
			return true
		}
	}
	return false
}

func (r *Repository) discoverTransferRepositoryRelation(
	ctx context.Context, table string, foreignKeyColumns []string,
) (transferRepositoryRelation, bool, error) {
	columns, err := r.relationColumns(ctx, table)
	if err != nil {
		return transferRepositoryRelation{}, false, err
	}
	present := make(map[string]struct{}, len(columns))
	for _, column := range columns {
		present[column] = struct{}{}
	}
	relation := transferRepositoryRelation{table: table}
	if _, ok := present[columnRepositoryID]; ok {
		relation.repoColumns = append(relation.repoColumns, columnRepositoryID)
	}
	for _, column := range foreignKeyColumns {
		if column != columnRepositoryID {
			relation.repoColumns = append(relation.repoColumns, column)
		}
	}
	for _, reach := range transferRepositoryReaches {
		if _, ok := present[string(reach)]; ok {
			relation.reaches = append(relation.reaches, reach)
		}
	}
	if !validTransferRelationName(table) {
		return relation, false, nil
	}
	return relation, len(relation.repoColumns) > 0 && len(relation.reaches) > 0, nil
}

func (r *Repository) relationColumns(ctx context.Context, table string) ([]string, error) {
	var columns []string
	if dialect.IsPostgres(r.db.DriverName()) {
		err := r.ro.SelectContext(ctx, &columns, r.ro.Rebind(`
			SELECT column_name FROM information_schema.columns
			WHERE table_schema = current_schema() AND table_name = ?`), table)
		return columns, err
	}
	err := r.ro.SelectContext(ctx, &columns, `SELECT name FROM pragma_table_info(?)`, table)
	return columns, err
}

// repositoryForeignKeyColumns maps each table to its columns declared as
// foreign keys to repositories, whatever their names.
func (r *Repository) repositoryForeignKeyColumns(ctx context.Context) (map[string][]string, error) {
	var rows []struct {
		Table  string `db:"table_name"`
		Column string `db:"column_name"`
	}
	var err error
	if dialect.IsPostgres(r.db.DriverName()) {
		err = r.ro.SelectContext(ctx, &rows, `
			SELECT kcu.table_name, kcu.column_name
			FROM information_schema.table_constraints tc
			JOIN information_schema.key_column_usage kcu
				ON kcu.constraint_name = tc.constraint_name AND kcu.table_schema = tc.table_schema
			JOIN information_schema.constraint_column_usage ccu
				ON ccu.constraint_name = tc.constraint_name AND ccu.table_schema = tc.table_schema
			WHERE tc.constraint_type = 'FOREIGN KEY' AND tc.table_schema = current_schema()
				AND ccu.table_name = 'repositories'`)
	} else {
		err = r.ro.SelectContext(ctx, &rows, `
			SELECT m.name AS table_name, fk."from" AS column_name
			FROM sqlite_master m, pragma_foreign_key_list(m.name) fk
			WHERE m.type = 'table' AND fk."table" = 'repositories'`)
	}
	if err != nil {
		return nil, err
	}
	columns := make(map[string][]string, len(rows))
	for _, row := range rows {
		columns[row.Table] = append(columns[row.Table], row.Column)
	}
	return columns, nil
}

func (r *Repository) readTransferRepositorySnapshot(
	ctx context.Context,
	q sqlx.QueryerContext,
	catalog transferRepositoryCatalog,
	taskID, destinationWorkspaceID string,
) (*models.TaskTransferRepositorySnapshot, *transferRepositoryScope, error) {
	scope, environments, err := r.readTransferRepositoryScope(ctx, q, catalog, taskID)
	if err != nil {
		return nil, nil, err
	}
	snapshot := &models.TaskTransferRepositorySnapshot{Environments: environments}
	for _, relation := range catalog.remap {
		references, err := r.readTransferRepositoryReferences(ctx, q, relation, scope)
		if err != nil {
			return nil, nil, err
		}
		snapshot.References = append(snapshot.References, references...)
	}
	sort.Slice(snapshot.References, func(i, j int) bool {
		left, right := snapshot.References[i], snapshot.References[j]
		if left.Relation != right.Relation {
			return left.Relation < right.Relation
		}
		return left.RowID < right.RowID
	})
	referenced := make([]string, 0, len(snapshot.References))
	seen := map[string]struct{}{}
	for _, reference := range snapshot.References {
		if _, ok := seen[reference.RepositoryID]; !ok {
			seen[reference.RepositoryID] = struct{}{}
			referenced = append(referenced, reference.RepositoryID)
		}
	}
	if len(referenced) > 0 {
		snapshot.Registrations, err = r.readTransferRepositoryRegistrations(ctx, q,
			`id IN (`+transferPlaceholders(len(referenced))+`)`, stringArgs(referenced)...)
		if err != nil {
			return nil, nil, err
		}
	}
	snapshot.Candidates, err = r.readTransferRepositoryRegistrations(ctx, q,
		`workspace_id = ? AND deleted_at IS NULL`, destinationWorkspaceID)
	if err != nil {
		return nil, nil, err
	}
	return snapshot, scope, nil
}

func (r *Repository) readTransferRepositoryScope(
	ctx context.Context, q sqlx.QueryerContext, catalog transferRepositoryCatalog, taskID string,
) (*transferRepositoryScope, []models.TaskTransferRepositoryEnvironment, error) {
	scope := &transferRepositoryScope{taskID: taskID}
	if err := sqlx.SelectContext(ctx, q, &scope.sessionIDs, r.db.Rebind(
		`SELECT id FROM task_sessions WHERE task_id = ? ORDER BY id`), taskID); err != nil {
		return nil, nil, err
	}
	var rows []struct {
		ID         string `db:"id"`
		OwnerID    string `db:"task_id"`
		Generation int64  `db:"ownership_generation"`
	}
	if err := sqlx.SelectContext(ctx, q, &rows, r.db.Rebind(`
		SELECT id, task_id, ownership_generation FROM task_environments
		WHERE task_id = ? OR id IN (
			SELECT task_environment_id FROM task_sessions
			WHERE task_id = ? AND COALESCE(task_environment_id, '') <> '')
		ORDER BY id`), taskID, taskID); err != nil {
		return nil, nil, err
	}
	environments := make([]models.TaskTransferRepositoryEnvironment, 0, len(rows))
	for _, row := range rows {
		scope.environmentIDs = append(scope.environmentIDs, row.ID)
		environments = append(environments, models.TaskTransferRepositoryEnvironment{
			ID: row.ID, OwnerTaskID: row.OwnerID, OwnershipGeneration: row.Generation,
		})
	}
	if catalog.changeSets {
		if err := sqlx.SelectContext(ctx, q, &scope.changeSetIDs, r.db.Rebind(
			`SELECT CAST(id AS TEXT) FROM turn_change_sets WHERE task_id = ? ORDER BY 1`), taskID); err != nil {
			return nil, nil, err
		}
	}
	return scope, environments, nil
}

// transferReachPredicate returns the row filter reaching the task, or false
// when the relation has no reachable rows in this scope.
func transferReachPredicate(relation transferRepositoryRelation, scope *transferRepositoryScope) (string, []interface{}, bool) {
	var clauses []string
	var args []interface{}
	add := func(column string, values []string) {
		if len(values) == 0 {
			return
		}
		clauses = append(clauses, `"`+column+`" IN (`+transferPlaceholders(len(values))+`)`)
		args = append(args, stringArgs(values)...)
	}
	for _, reach := range relation.reaches {
		switch reach {
		case transferReachTask, transferReachOwnerTask:
			add(string(reach), []string{scope.taskID})
		case transferReachSession, transferReachTaskSession:
			add(string(reach), scope.sessionIDs)
		case transferReachEnvironment:
			add(string(reach), scope.environmentIDs)
		case transferReachChangeSet:
			add(string(reach), scope.changeSetIDs)
		}
	}
	if len(clauses) == 0 {
		return "", nil, false
	}
	return "(" + strings.Join(clauses, " OR ") + ")", args, true
}

func (r *Repository) readTransferRepositoryReferences(
	ctx context.Context, q sqlx.QueryerContext, relation transferRepositoryRelation, scope *transferRepositoryScope,
) ([]models.TaskTransferRepositoryReference, error) {
	predicate, args, ok := transferReachPredicate(relation, scope)
	if !ok {
		return nil, nil
	}
	var rows []struct {
		RowID        string `db:"row_id"`
		RepositoryID string `db:"repository_id"`
	}
	query := `SELECT CAST(id AS TEXT) AS row_id, repository_id FROM "` + relation.table + `"
		WHERE ` + predicate + ` AND COALESCE(repository_id, '') <> '' ORDER BY 1`
	if err := sqlx.SelectContext(ctx, q, &rows, r.db.Rebind(query), args...); err != nil {
		return nil, err
	}
	references := make([]models.TaskTransferRepositoryReference, 0, len(rows))
	for _, row := range rows {
		references = append(references, models.TaskTransferRepositoryReference{
			Relation: relation.table, RowID: row.RowID, RepositoryID: row.RepositoryID,
		})
	}
	return references, nil
}

func (r *Repository) readTransferRepositoryRegistrations(
	ctx context.Context, q sqlx.QueryerContext, where string, args ...interface{},
) ([]models.TaskTransferRepositoryRegistration, error) {
	var rows []struct {
		ID             string    `db:"id"`
		WorkspaceID    string    `db:"workspace_id"`
		SourceType     string    `db:"source_type"`
		LocalPath      string    `db:"local_path"`
		Provider       string    `db:"provider"`
		ProviderHost   string    `db:"provider_host"`
		ProviderScope  string    `db:"provider_scope"`
		ProviderRepoID string    `db:"provider_repo_id"`
		ProviderOwner  string    `db:"provider_owner"`
		ProviderName   string    `db:"provider_name"`
		RemoteURL      string    `db:"remote_url"`
		Deleted        bool      `db:"deleted"`
		UpdatedAt      time.Time `db:"updated_at"`
	}
	query := `SELECT id, workspace_id, COALESCE(source_type, '') AS source_type, COALESCE(local_path, '') AS local_path,
		COALESCE(provider, '') AS provider, COALESCE(provider_host, '') AS provider_host,
		COALESCE(provider_scope, '') AS provider_scope, COALESCE(provider_repo_id, '') AS provider_repo_id,
		COALESCE(provider_owner, '') AS provider_owner, COALESCE(provider_name, '') AS provider_name,
		COALESCE(remote_url, '') AS remote_url, deleted_at IS NOT NULL AS deleted, updated_at
		FROM repositories WHERE ` + where + ` ORDER BY id`
	if err := sqlx.SelectContext(ctx, q, &rows, r.db.Rebind(query), args...); err != nil {
		return nil, err
	}
	registrations := make([]models.TaskTransferRepositoryRegistration, 0, len(rows))
	for _, row := range rows {
		registrations = append(registrations, models.TaskTransferRepositoryRegistration{
			ID: row.ID, WorkspaceID: row.WorkspaceID, SourceType: row.SourceType, LocalPath: row.LocalPath,
			Provider: row.Provider, ProviderHost: row.ProviderHost, ProviderScope: row.ProviderScope,
			ProviderRepoID: row.ProviderRepoID, ProviderOwner: row.ProviderOwner, ProviderName: row.ProviderName,
			RemoteURL: row.RemoteURL, Deleted: row.Deleted, UpdatedAt: row.UpdatedAt.UTC(),
		})
	}
	return registrations, nil
}

func (r *Repository) countTransferRepositoryRows(
	ctx context.Context, tx *sqlx.Tx, relations []transferRepositoryRelation, scope *transferRepositoryScope,
) (int, error) {
	total := 0
	for _, relation := range relations {
		predicate, args, ok := transferReachPredicate(relation, scope)
		if !ok {
			continue
		}
		references := make([]string, 0, len(relation.repoColumns))
		for _, column := range relation.repoColumns {
			references = append(references, `COALESCE(CAST("`+column+`" AS TEXT), '') <> ''`)
		}
		var count int
		query := `SELECT COUNT(*) FROM "` + relation.table + `" WHERE ` + predicate +
			` AND (` + strings.Join(references, " OR ") + `)`
		if err := tx.GetContext(ctx, &count, r.db.Rebind(query), args...); err != nil {
			return 0, err
		}
		total += count
	}
	return total, nil
}

// prepareTransferRepositoryRemap validates the task's repository references
// under the transfer reservation. It returns nil for a repository-free task.
func (r *Repository) prepareTransferRepositoryRemap(
	ctx context.Context,
	tx *sqlx.Tx,
	command models.TaskTransferCommand,
	catalog transferRepositoryCatalog,
) (*transferRepositoryRemap, error) {
	current, scope, err := r.readTransferRepositorySnapshot(ctx, tx, catalog, command.TaskID, command.DestinationWorkspaceID)
	if err != nil {
		return nil, err
	}
	authorityRows, err := r.countTransferRepositoryRows(ctx, tx, catalog.authority, scope)
	if err != nil {
		return nil, err
	}
	unknownRows, err := r.countTransferRepositoryRows(ctx, tx, catalog.unknown, scope)
	if err != nil {
		return nil, err
	}
	if len(current.References) == 0 && authorityRows == 0 && unknownRows == 0 {
		return nil, nil
	}
	if unknownRows != 0 {
		return nil, repositoryTransferConflict(repoerrors.TaskTransferRepositoryUnsupported, "unclassified repository reference")
	}
	if err := r.validateTransferRepositorySource(ctx, tx, command, current, scope); err != nil {
		return nil, err
	}
	mapping, err := validateTransferRepositoryProof(command.RepositoryProof, catalog, current)
	if err != nil {
		return nil, err
	}
	if authorityRows != 0 || !command.RepositoryProof.RuntimeQuiescenceProved {
		return nil, repositoryTransferConflict(repoerrors.TaskTransferRepositoryRuntimeBusy, "repository work is not proved quiescent")
	}
	return &transferRepositoryRemap{mapping: mapping, references: current.References}, nil
}

// validateTransferRepositoryProof accepts the preflight mapping only when the
// reserved snapshot still equals the one it was resolved from. Changed
// registrations need a new mapping; a changed inventory means work moved.
func validateTransferRepositoryProof(
	proof *models.TaskTransferRepositoryProof,
	catalog transferRepositoryCatalog,
	current *models.TaskTransferRepositorySnapshot,
) (map[string]string, error) {
	if proof == nil {
		return nil, repositoryTransferConflict(repoerrors.TaskTransferRepositoryRuntimeBusy, "repository inventory changed since preflight")
	}
	if !sameTransferRegistrations(proof.Snapshot.Registrations, current.Registrations) ||
		!sameTransferRegistrations(proof.Snapshot.Candidates, current.Candidates) {
		return nil, repositoryTransferConflict(repoerrors.TaskTransferRepositoryMappingRequired, "repository registrations changed since preflight")
	}
	if !sameTransferReferences(proof.Snapshot.References, current.References) ||
		!sameTransferEnvironments(proof.Snapshot.Environments, current.Environments) {
		return nil, repositoryTransferConflict(repoerrors.TaskTransferRepositoryRuntimeBusy, "repository inventory changed since preflight")
	}
	mapping, err := validateTransferRepositoryMapping(proof.Mapping, current)
	if err != nil {
		return nil, err
	}
	return mapping, validateTransferProviderRecords(catalog, current, mapping)
}

func repositoryTransferConflict(reason repoerrors.TaskTransferConflictReason, detail string) error {
	return repoerrors.NewTaskTransferConflict(reason, detail)
}

// validateTransferRepositorySource requires every live reference to resolve to
// an active source registration and every in-scope environment to belong to
// the moving task alone. A violation is confirmed source drift.
func (r *Repository) validateTransferRepositorySource(
	ctx context.Context,
	tx *sqlx.Tx,
	command models.TaskTransferCommand,
	current *models.TaskTransferRepositorySnapshot,
	scope *transferRepositoryScope,
) error {
	registrations := make(map[string]models.TaskTransferRepositoryRegistration, len(current.Registrations))
	for _, registration := range current.Registrations {
		registrations[registration.ID] = registration
	}
	for _, reference := range current.References {
		registration, ok := registrations[reference.RepositoryID]
		if !ok || registration.Deleted || registration.WorkspaceID != command.ExpectedSourceWorkspaceID {
			return repositoryTransferConflict(repoerrors.TaskTransferRepositoryUnsupported, "repository reference is outside the source workspace")
		}
	}
	for _, environment := range current.Environments {
		if environment.OwnerTaskID != command.TaskID {
			return repositoryTransferConflict(repoerrors.TaskTransferRepositoryUnsupported, "task environment is not owned by the task")
		}
	}
	if len(scope.environmentIDs) > 0 {
		var foreignSessions int
		if err := tx.GetContext(ctx, &foreignSessions, r.db.Rebind(`SELECT COUNT(*) FROM task_sessions
			WHERE task_id <> ? AND task_environment_id IN (`+transferPlaceholders(len(scope.environmentIDs))+`)`),
			append([]interface{}{command.TaskID}, stringArgs(scope.environmentIDs)...)...); err != nil {
			return err
		}
		if foreignSessions != 0 {
			return repositoryTransferConflict(repoerrors.TaskTransferRepositoryUnsupported, "task environment is shared")
		}
	}
	return r.validateTransferRepositoryAttachments(ctx, tx, command.TaskID)
}

// validateTransferRepositoryAttachments refuses attachments bound to source
// registration state: a branch policy or a remote contribution. Any non-null
// contribution value is refused, valid or not, and unreadable metadata cannot
// prove its absence. Neither is interpreted or copied.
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
		if transferAttachmentHasRemoteContribution(attachment.Metadata) {
			return repositoryTransferConflict(repoerrors.TaskTransferRepositoryUnsupported, "remote contribution is bound to the source")
		}
	}
	return nil
}

func transferAttachmentHasRemoteContribution(metadata string) bool {
	if strings.TrimSpace(metadata) == "" {
		return false
	}
	var decoded map[string]json.RawMessage
	if err := json.Unmarshal([]byte(metadata), &decoded); err != nil {
		return true
	}
	raw, ok := decoded[models.RemoteContributionMetadataKey]
	return ok && strings.TrimSpace(string(raw)) != jsonNull
}

// validateTransferRepositoryMapping requires one active destination candidate
// per referenced registration and no shared target.
func validateTransferRepositoryMapping(
	proposed map[string]string, current *models.TaskTransferRepositorySnapshot,
) (map[string]string, error) {
	candidates := make(map[string]struct{}, len(current.Candidates))
	for _, candidate := range current.Candidates {
		candidates[candidate.ID] = struct{}{}
	}
	mapping := make(map[string]string, len(current.Registrations))
	targets := make(map[string]struct{}, len(current.Registrations))
	for _, registration := range current.Registrations {
		target, ok := proposed[registration.ID]
		if _, candidate := candidates[target]; !ok || !candidate {
			return nil, repositoryTransferConflict(repoerrors.TaskTransferRepositoryMappingRequired, "repository has no unique destination registration")
		}
		if _, shared := targets[target]; shared {
			return nil, repositoryTransferConflict(repoerrors.TaskTransferRepositoryMappingRequired, "repository mapping is not one-to-one")
		}
		targets[target] = struct{}{}
		mapping[registration.ID] = target
	}
	return mapping, nil
}

// validateTransferProviderRecords requires provider observations to keep the
// exact provider resource identity across the mapping.
func validateTransferProviderRecords(
	catalog transferRepositoryCatalog, current *models.TaskTransferRepositorySnapshot, mapping map[string]string,
) error {
	providerRelations := map[string]struct{}{}
	for _, relation := range catalog.remap {
		if relation.providerRecord {
			providerRelations[relation.table] = struct{}{}
		}
	}
	registrations := map[string]models.TaskTransferRepositoryRegistration{}
	for _, registration := range append(append([]models.TaskTransferRepositoryRegistration{}, current.Registrations...), current.Candidates...) {
		registrations[registration.ID] = registration
	}
	for _, reference := range current.References {
		if _, provider := providerRelations[reference.Relation]; !provider {
			continue
		}
		source, destination := registrations[reference.RepositoryID], registrations[mapping[reference.RepositoryID]]
		if transferProviderIdentity(source) != transferProviderIdentity(destination) {
			return repositoryTransferConflict(repoerrors.TaskTransferRepositoryUnsupported, "provider resource identity differs in the destination")
		}
	}
	return nil
}

func transferProviderIdentity(registration models.TaskTransferRepositoryRegistration) string {
	provider := strings.ToLower(strings.TrimSpace(registration.Provider))
	host := strings.ToLower(strings.TrimRight(strings.TrimSpace(registration.ProviderHost), "/"))
	if host == "" && provider == transferProviderGitHub {
		host = transferProviderGitHubHost
	}
	return strings.Join([]string{provider, host, registration.ProviderScope, registration.ProviderRepoID,
		registration.ProviderOwner, registration.ProviderName}, "\x00")
}

func sameTransferRegistrations(left, right []models.TaskTransferRepositoryRegistration) bool {
	if len(left) != len(right) {
		return false
	}
	for index := range left {
		a, b := left[index], right[index]
		if !a.UpdatedAt.Equal(b.UpdatedAt) {
			return false
		}
		a.UpdatedAt, b.UpdatedAt = time.Time{}, time.Time{}
		if a != b {
			return false
		}
	}
	return true
}

func sameTransferReferences(left, right []models.TaskTransferRepositoryReference) bool {
	if len(left) != len(right) {
		return false
	}
	for index := range left {
		if left[index] != right[index] {
			return false
		}
	}
	return true
}

func sameTransferEnvironments(left, right []models.TaskTransferRepositoryEnvironment) bool {
	if len(left) != len(right) {
		return false
	}
	for index := range left {
		if left[index] != right[index] {
			return false
		}
	}
	return true
}

// applyTransferRepositoryRemap rebinds every reference in place and verifies
// that no operational reference still names a source registration.
func (r *Repository) applyTransferRepositoryRemap(
	ctx context.Context,
	tx *sqlx.Tx,
	command models.TaskTransferCommand,
	catalog transferRepositoryCatalog,
	remap *transferRepositoryRemap,
) error {
	if remap == nil {
		return nil
	}
	for _, reference := range remap.references {
		result, err := tx.ExecContext(ctx, r.db.Rebind(`UPDATE "`+reference.Relation+`" SET repository_id = ?
			WHERE id = ? AND repository_id = ?`),
			remap.mapping[reference.RepositoryID], reference.RowID, reference.RepositoryID)
		if err != nil {
			return err
		}
		if rows, err := result.RowsAffected(); err != nil || rows != 1 {
			return errors.Join(err, fmt.Errorf("repository reference %s changed during transfer", reference.Relation))
		}
	}
	after, _, err := r.readTransferRepositorySnapshot(ctx, tx, catalog, command.TaskID, command.DestinationWorkspaceID)
	if err != nil {
		return err
	}
	destination := make(map[string]struct{}, len(after.Candidates))
	for _, candidate := range after.Candidates {
		destination[candidate.ID] = struct{}{}
	}
	for _, reference := range after.References {
		if _, ok := destination[reference.RepositoryID]; !ok {
			return fmt.Errorf("repository reference %s still names a non-destination registration", reference.Relation)
		}
	}
	return nil
}

func transferPlaceholders(count int) string {
	return strings.TrimSuffix(strings.Repeat("?, ", count), ", ")
}

func stringArgs(values []string) []interface{} {
	args := make([]interface{}, len(values))
	for index, value := range values {
		args[index] = value
	}
	return args
}
