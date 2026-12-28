package sqlite

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"

	kandevdb "github.com/kandev/kandev/internal/db"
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
	// hostColumn and pathExpr name the provider repository a record observes.
	provider   string
	hostColumn string
	pathExpr   string
	// detachable is true for a table that keeps unlinked rows.
	detachable bool
	// automation marks provider automation, see transferRepositoryAuthorityRelations.
	automation bool
	// settled tells which rows of an authority relation can still act. Without
	// it, all of them can.
	settled *transferSettledRule
}

const (
	transferTableRepositories          = "repositories"
	transferTableTaskEnvironments      = "task_environments"
	transferTableAutomationRuns        = "automation_runs"
	transferTableCredentialSettings    = "github_workspace_settings"
	transferTableAutomations           = "automations"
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
)

// transferRepositoryRemapRelations are rebound in place. Each has a stable
// text `id` and a `repository_id` column.
var transferRepositoryRemapRelations = []transferRepositoryRelation{
	{table: transferTableTaskRepositories, reaches: []transferRepositoryReach{transferReachTask}},
	{table: transferTableTaskSessions, reaches: []transferRepositoryReach{transferReachTask}},
	{table: tableTaskEnvRepos, reaches: []transferRepositoryReach{transferReachEnvironment}},
	{table: transferTableDeliveryLedger, reaches: []transferRepositoryReach{transferReachTask}},
	{table: transferTableGitHubPRWatches, reaches: []transferRepositoryReach{transferReachTask}, providerRecord: true,
		provider: models.RemoteContributionProviderGitHub, hostColumn: transferColumnGitHubHost, pathExpr: transferGitHubPathExpr},
	{table: transferTableGitHubTaskPRs, reaches: []transferRepositoryReach{transferReachTask}, providerRecord: true,
		provider: models.RemoteContributionProviderGitHub, hostColumn: transferColumnGitHubHost, pathExpr: transferGitHubPathExpr},
	{table: "gitlab_mr_watches", reaches: []transferRepositoryReach{transferReachTask}, providerRecord: true,
		provider: models.RemoteContributionProviderGitLab, hostColumn: transferColumnGitLabHost, pathExpr: transferColumnProjectPath},
	{table: "gitlab_task_mrs", reaches: []transferRepositoryReach{transferReachTask}, providerRecord: true,
		provider: models.RemoteContributionProviderGitLab, hostColumn: transferColumnGitLabHost, pathExpr: transferColumnProjectPath},
	{table: transferTableTaskReviewFindings, reaches: []transferRepositoryReach{transferReachTask}},
}

// transferRepositoryAuthorityRelations can still act with source repository
// authority. A reachable row keeps the task in its workspace, unless
// transferSettledRules proves it settled.
// The value is true for provider automation: it follows a pull request or merge
// request, which can be linked without naming a repository.
var transferRepositoryAuthorityRelations = map[string]bool{
	transferTableRecoveryOperations:    false,
	transferTableRecoveryArtifacts:     false,
	transferTableForkApprovalClaims:    true,
	transferTableGitHubAutomationState: true,
	transferTableGitHubAutomation:      true,
	transferTableGitLabAutomation:      true,
	transferTableGitLabAutomationState: true,
	transferTablePluginInstances:       false,
	"turn_history_cleanup_intents":     false,
}

// transferRepositoryHistoryRelations are not operational references and stay
// unchanged: settled turn provenance (unfinished turn content is refused as live
// work), the immutable recovery fence (already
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
	quiescence []transferQuiescenceGuard
	creators   []transferTaskCreator
	// automationRuns is set when the database records automation runs.
	automationRuns bool
	// connections hold the provider host each workspace is configured for.
	connections []transferProviderConnectionRelation
	// credentialSettings is set when the database records Git credential modes.
	credentialSettings bool
	// taskAutomation and taskMRAutomation are set when the database has task-wide
	// options of GitHub and GitLab automation.
	taskAutomation, taskMRAutomation bool
	changeSets                       bool
}

func (c transferRepositoryCatalog) tables() []string {
	tables := []string{transferTableRepositories, transferTableTaskEnvironments}
	for _, group := range [][]transferRepositoryRelation{c.remap, c.authority, c.unknown} {
		for _, relation := range group {
			tables = append(tables, relation.table)
		}
	}
	for _, guard := range c.quiescence {
		tables = append(tables, guard.relation.table)
	}
	for _, connection := range c.connections {
		tables = append(tables, connection.table)
	}
	if c.credentialSettings {
		tables = append(tables, transferTableCredentialSettings)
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
	scope      *transferRepositoryScope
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

// UnclassifiedTransferTables names the tables that hold repository references of
// a task without a rule for workspace transfers, or with a rule that does not fit
// the table. A row in one of them keeps its task from moving.
func (r *Repository) UnclassifiedTransferTables(ctx context.Context) ([]string, error) {
	catalog, err := r.inspectTransferRepositoryCatalog(ctx)
	tables := make([]string, 0, len(catalog.unknown))
	for _, relation := range catalog.unknown {
		tables = append(tables, relation.table)
	}
	for _, relation := range catalog.authority {
		if _, ruled := transferSettledRules[relation.table]; ruled && relation.settled == nil {
			tables = append(tables, relation.table)
		}
	}
	return tables, err
}

func (r *Repository) inspectTransferRepositoryCatalog(ctx context.Context) (transferRepositoryCatalog, error) {
	var catalog transferRepositoryCatalog
	changeSets, err := r.relationHasColumns(ctx, "turn_change_sets", "id", "task_id")
	if err != nil {
		return catalog, err
	}
	catalog.changeSets = changeSets
	if catalog.remap, err = r.presentTransferRemapRelations(ctx); err != nil {
		return catalog, err
	}
	if catalog.quiescence, err = r.presentTransferQuiescenceGuards(ctx); err != nil {
		return catalog, err
	}
	if catalog.creators, err = r.presentTransferTaskCreators(ctx); err != nil {
		return catalog, err
	}
	if catalog.automationRuns, err = r.relationHasColumns(ctx, transferTableAutomationRuns, "id", "task_id", "status", "retry_group_id"); err != nil {
		return catalog, err
	}
	if catalog.connections, err = r.presentTransferProviderConnections(ctx); err != nil {
		return catalog, err
	}
	if catalog.credentialSettings, err = r.relationHasColumns(ctx, transferTableCredentialSettings, "workspace_id", "task_git_credentials_mode"); err != nil {
		return catalog, err
	}
	if catalog.taskAutomation, err = r.relationHasColumns(ctx, transferTableGitHubTaskOptions, "task_id", "pr_scope_migrated_at", "updated_at"); err != nil {
		return catalog, err
	}
	if catalog.taskMRAutomation, err = r.relationHasColumns(ctx, transferTableGitLabTaskOptions, "task_id", "automation_revision"); err != nil {
		return catalog, err
	}
	tables, err := r.transferRelationTableNames(ctx)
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
		relation, reachable, err := r.discoverTransferRepositoryRelation(ctx, table)
		if err != nil {
			return catalog, err
		}
		if !reachable {
			continue
		}
		automation, authority := transferRepositoryAuthorityRelations[table]
		if !authority {
			catalog.unknown = append(catalog.unknown, relation)
			continue
		}
		relation.automation = automation
		if err := r.settleTransferRelation(ctx, &relation); err != nil {
			return catalog, err
		}
		catalog.authority = append(catalog.authority, relation)
	}
	return catalog, nil
}

func (r *Repository) presentTransferRemapRelations(ctx context.Context) ([]transferRepositoryRelation, error) {
	var relations []transferRepositoryRelation
	for _, relation := range transferRepositoryRemapRelations {
		columns := []string{"id", columnRepositoryID}
		for _, reach := range relation.reaches {
			columns = append(columns, string(reach))
		}
		present, err := r.relationHasColumns(ctx, relation.table, columns...)
		if err != nil {
			return nil, err
		}
		if !present {
			continue
		}
		relation.repoColumns = []string{columnRepositoryID}
		if relation.hostColumn != "" {
			hasHost, err := r.relationHasColumns(ctx, relation.table, relation.hostColumn)
			if err != nil {
				return nil, err
			}
			if !hasHost {
				relation.hostColumn = ""
			}
			if relation.detachable, err = r.relationHasColumns(ctx, relation.table, "detached_at"); err != nil {
				return nil, err
			}
		}
		relations = append(relations, relation)
	}
	return relations, nil
}

func transferRepositoryRemapRelation(table string) bool {
	for _, relation := range transferRepositoryRemapRelations {
		if relation.table == table {
			return true
		}
	}
	return false
}

// discoverTransferRepositoryRelation reports the columns through which a table
// can reach the task and name a repository: repository_id, and any declared
// foreign key to repositories whatever its name.
func (r *Repository) discoverTransferRepositoryRelation(
	ctx context.Context, table string,
) (transferRepositoryRelation, bool, error) {
	relation := transferRepositoryRelation{table: table}
	if !validTransferRelationName(table) {
		return relation, false, nil
	}
	columns, err := kandevdb.TableColumns(r.ro, table)
	if err != nil {
		return relation, false, err
	}
	for _, reach := range transferRepositoryReaches {
		if columns[string(reach)] {
			relation.reaches = append(relation.reaches, reach)
		}
	}
	if len(relation.reaches) == 0 {
		return relation, false, nil
	}
	if columns[columnRepositoryID] {
		relation.repoColumns = append(relation.repoColumns, columnRepositoryID)
	}
	keys, err := kandevdb.ForeignKeysContext(ctx, r.ro, table)
	if err != nil {
		return relation, false, err
	}
	for _, key := range keys {
		if key.ReferencedTable != transferTableRepositories {
			continue
		}
		for _, column := range key.Columns {
			if column != columnRepositoryID {
				relation.repoColumns = append(relation.repoColumns, column)
			}
		}
	}
	return relation, len(relation.repoColumns) > 0, nil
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
	if err := r.readTransferSnapshotReferences(ctx, q, catalog, scope, snapshot); err != nil {
		return nil, nil, err
	}
	if snapshot.Slots, err = r.readTransferRepositorySlots(ctx, q, scope.environmentIDs); err != nil {
		return nil, nil, err
	}
	if snapshot.Attachments, err = r.readTransferRepositoryAttachments(ctx, q, taskID); err != nil {
		return nil, nil, err
	}
	if err := sqlx.SelectContext(ctx, q, &snapshot.FolderNames, r.db.Rebind(
		`SELECT COALESCE(NULLIF(workspace_relative_path, ''), display_name) FROM task_workspace_folders WHERE task_id = ? ORDER BY id`),
		taskID); err != nil {
		return nil, nil, err
	}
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
	snapshot.Connections, err = r.readTransferProviderConnections(ctx, q, catalog.connections, destinationWorkspaceID)
	if err != nil {
		return nil, nil, err
	}
	snapshot.ExecutorGitCredentials, err = r.usesExecutorGitCredentials(ctx, q, catalog, destinationWorkspaceID)
	return snapshot, scope, err
}

// usesExecutorGitCredentials reads the Git credential mode of a workspace.
// Without a stored one Kandev manages the credentials.
func (r *Repository) usesExecutorGitCredentials(
	ctx context.Context, q sqlx.QueryerContext, catalog transferRepositoryCatalog, workspaceID string,
) (executor bool, err error) {
	if !catalog.credentialSettings {
		return false, nil
	}
	err = sqlx.GetContext(ctx, q, &executor, r.db.Rebind(`SELECT EXISTS (SELECT 1 FROM `+transferTableCredentialSettings+`
		WHERE workspace_id = ? AND LOWER(TRIM(task_git_credentials_mode)) = 'executor')`), workspaceID)
	return executor, err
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
		ID            string `db:"id"`
		OwnerID       string `db:"task_id"`
		Generation    int64  `db:"ownership_generation"`
		ExecutorType  string `db:"executor_type"`
		Status        string `db:"status"`
		WorkspacePath string `db:"workspace_path"`
		TaskDirName   string `db:"task_dir_name"`
		ContainerID   string `db:"container_id"`
		SandboxID     string `db:"sandbox_id"`
	}
	if err := sqlx.SelectContext(ctx, q, &rows, r.db.Rebind(`
		SELECT id, task_id, ownership_generation, COALESCE(executor_type, '') AS executor_type, status,
			COALESCE(workspace_path, '') AS workspace_path, COALESCE(task_dir_name, '') AS task_dir_name,
			COALESCE(container_id, '') AS container_id, COALESCE(sandbox_id, '') AS sandbox_id
		FROM task_environments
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
			ExecutorType: row.ExecutorType, Status: row.Status, WorkspacePath: row.WorkspacePath,
			TaskDirName: row.TaskDirName, ContainerID: row.ContainerID, SandboxID: row.SandboxID,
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

// readTransferRepositorySlots reads the retained storage of every slot, whatever
// its status: deleted rows are still used by reactivation and maintenance.
func (r *Repository) readTransferRepositorySlots(
	ctx context.Context, q sqlx.QueryerContext, environmentIDs []string,
) ([]models.TaskTransferRepositorySlot, error) {
	if len(environmentIDs) == 0 {
		return nil, nil
	}
	var rows []struct {
		ID              string `db:"id"`
		EnvironmentID   string `db:"task_environment_id"`
		RepositoryID    string `db:"repository_id"`
		BranchSlug      string `db:"branch_slug"`
		Active          bool   `db:"active"`
		WorktreeID      string `db:"worktree_id"`
		WorktreePath    string `db:"worktree_path"`
		WorktreeBranch  string `db:"worktree_branch"`
		RecoveryHeadSHA string `db:"worktree_recovery_head_sha"`
		SourceClonePath string `db:"worktree_source_clone_path"`
		SourceCommonDir string `db:"worktree_source_common_dir"`
	}
	if err := sqlx.SelectContext(ctx, q, &rows, r.db.Rebind(`
		SELECT id, task_environment_id, repository_id, COALESCE(branch_slug, '') AS branch_slug, (status = 'active' AND deleted_at IS NULL) AS active,
			COALESCE(worktree_id, '') AS worktree_id, COALESCE(worktree_path, '') AS worktree_path,
			COALESCE(worktree_branch, '') AS worktree_branch, worktree_recovery_head_sha,
			worktree_source_clone_path, worktree_source_common_dir
		FROM task_environment_repos WHERE task_environment_id IN (`+transferPlaceholders(len(environmentIDs))+`)
		ORDER BY id`), stringArgs(environmentIDs)...); err != nil {
		return nil, err
	}
	slots := make([]models.TaskTransferRepositorySlot, 0, len(rows))
	for _, row := range rows {
		slots = append(slots, models.TaskTransferRepositorySlot(row))
	}
	return slots, nil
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

// readTransferSnapshotReferences reads the rows that name a repository, and the
// active provider records that name none.
func (r *Repository) readTransferSnapshotReferences(
	ctx context.Context, q sqlx.QueryerContext, catalog transferRepositoryCatalog,
	scope *transferRepositoryScope, snapshot *models.TaskTransferRepositorySnapshot,
) error {
	for _, relation := range catalog.remap {
		references, err := r.readTransferRepositoryReferences(ctx, q, relation, scope, "<> ''")
		if err != nil {
			return err
		}
		snapshot.References = append(snapshot.References, references...)
		if !relation.providerRecord {
			continue
		}
		unbound := "= ''"
		if relation.detachable {
			unbound += " AND detached_at IS NULL"
		}
		if references, err = r.readTransferRepositoryReferences(ctx, q, relation, scope, unbound); err != nil {
			return err
		}
		snapshot.UnboundObservations = append(snapshot.UnboundObservations, references...)
	}
	sortTransferReferences(snapshot.References)
	sortTransferReferences(snapshot.UnboundObservations)
	return nil
}

func sortTransferReferences(references []models.TaskTransferRepositoryReference) {
	sort.Slice(references, func(i, j int) bool {
		left, right := references[i], references[j]
		if left.Relation != right.Relation {
			return left.Relation < right.Relation
		}
		return left.RowID < right.RowID
	})
}

// readTransferRepositoryReferences reads the rows of the task whose repository
// ID, empty when missing, satisfies the condition.
func (r *Repository) readTransferRepositoryReferences(
	ctx context.Context, q sqlx.QueryerContext, relation transferRepositoryRelation, scope *transferRepositoryScope, condition string,
) ([]models.TaskTransferRepositoryReference, error) {
	predicate, args, ok := transferReachPredicate(relation, scope)
	if !ok {
		return nil, nil
	}
	var rows []struct {
		RowID        string `db:"row_id"`
		RepositoryID string `db:"repository_id"`
		ProviderHost string `db:"provider_host"`
		ProviderPath string `db:"provider_path"`
	}
	host, path := `''`, `''`
	if relation.hostColumn != "" {
		host = relation.hostColumn
	}
	if relation.pathExpr != "" {
		path = relation.pathExpr
	}
	query := `SELECT CAST(id AS TEXT) AS row_id, COALESCE(repository_id, '') AS repository_id, ` + host + ` AS provider_host, ` + path + ` AS provider_path
		FROM "` + relation.table + `"
		WHERE ` + predicate + ` AND COALESCE(repository_id, '') ` + condition + ` ORDER BY 1`
	if err := sqlx.SelectContext(ctx, q, &rows, r.db.Rebind(query), args...); err != nil {
		return nil, err
	}
	references := make([]models.TaskTransferRepositoryReference, 0, len(rows))
	for _, row := range rows {
		references = append(references, models.TaskTransferRepositoryReference{
			Relation: relation.table, RowID: row.RowID, RepositoryID: row.RepositoryID,
			ProviderHost: row.ProviderHost, ProviderPath: row.ProviderPath,
		})
	}
	return references, nil
}

func (r *Repository) readTransferRepositoryRegistrations(
	ctx context.Context, q sqlx.QueryerContext, where string, args ...interface{},
) ([]models.TaskTransferRepositoryRegistration, error) {
	var rows []struct {
		ID             string    `db:"id"`
		Name           string    `db:"name"`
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
		DefaultBranch  string    `db:"default_branch"`
		Deleted        bool      `db:"deleted"`
		UpdatedAt      time.Time `db:"updated_at"`
	}
	query := `SELECT id, name, workspace_id, COALESCE(source_type, '') AS source_type, COALESCE(local_path, '') AS local_path,
		COALESCE(provider, '') AS provider, COALESCE(provider_host, '') AS provider_host,
		COALESCE(provider_scope, '') AS provider_scope, COALESCE(provider_repo_id, '') AS provider_repo_id,
		COALESCE(provider_owner, '') AS provider_owner, COALESCE(provider_name, '') AS provider_name,
		COALESCE(remote_url, '') AS remote_url, COALESCE(default_branch, '') AS default_branch, deleted_at IS NOT NULL AS deleted, updated_at
		FROM repositories WHERE ` + where + ` ORDER BY id`
	if err := sqlx.SelectContext(ctx, q, &rows, r.db.Rebind(query), args...); err != nil {
		return nil, err
	}
	registrations := make([]models.TaskTransferRepositoryRegistration, 0, len(rows))
	for _, row := range rows {
		registrations = append(registrations, models.TaskTransferRepositoryRegistration{
			ID: row.ID, Name: row.Name, WorkspaceID: row.WorkspaceID, SourceType: row.SourceType, LocalPath: row.LocalPath,
			Provider: row.Provider, ProviderHost: row.ProviderHost, ProviderScope: row.ProviderScope,
			ProviderRepoID: row.ProviderRepoID, ProviderOwner: row.ProviderOwner, ProviderName: row.ProviderName,
			RemoteURL: row.RemoteURL, DefaultBranch: row.DefaultBranch, Deleted: row.Deleted, UpdatedAt: row.UpdatedAt.UTC(),
		})
	}
	return registrations, nil
}

// countTransferRepositoryRows counts the unsettled rows of the task that name a repository.
// Provider automation of a repository-backed task counts without naming one.
func (r *Repository) countTransferRepositoryRows(
	ctx context.Context, tx *sqlx.Tx, relations []transferRepositoryRelation, scope *transferRepositoryScope, repositoryBacked bool,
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
		query := `SELECT COUNT(*) FROM "` + relation.table + `" WHERE ` + predicate
		if relation.settled != nil {
			query += ` AND ` + relation.settled.unsettled
		}
		if !repositoryBacked || !relation.automation {
			query += ` AND (` + strings.Join(references, " OR ") + `)`
		}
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
	repositoryBacked := len(current.References) > 0
	authorityRows, err := r.countTransferRepositoryRows(ctx, tx, catalog.authority, scope, repositoryBacked)
	if err != nil {
		return nil, err
	}
	unknownRows, err := r.countTransferRepositoryRows(ctx, tx, catalog.unknown, scope, repositoryBacked)
	if err != nil {
		return nil, err
	}
	if !repositoryBacked && authorityRows == 0 && unknownRows == 0 {
		return nil, r.validateRepositoryFreeTransfer(ctx, tx, command)
	}
	if unknownRows != 0 {
		return nil, repositoryTransferConflict(repoerrors.TaskTransferRepositoryUnsupported, "unclassified repository reference")
	}
	if err := r.validateTransferRepositorySource(ctx, tx, command, current, scope); err != nil {
		return nil, err
	}
	if err := r.validateTransferTaskOwner(ctx, tx, catalog, command.TaskID); err != nil {
		return nil, err
	}
	if err := r.validateTransferRepositoryQuiescence(ctx, tx, catalog.quiescence, scope); err != nil {
		return nil, err
	}
	mapping, err := validateTransferRepositoryProof(command.RepositoryProof, catalog, current)
	if err != nil {
		return nil, err
	}
	if authorityRows != 0 {
		return nil, repositoryTransferConflict(repoerrors.TaskTransferRepositoryRecordsRetained, "repository automation is on or unsettled")
	}
	if err := validateTransferRepositoryStorage(command.RepositoryProof.Storage); err != nil {
		return nil, err
	}
	return &transferRepositoryRemap{mapping: mapping, references: current.References, scope: scope}, nil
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
	if !slices.Equal(proof.Snapshot.References, current.References) ||
		!slices.Equal(proof.Snapshot.UnboundObservations, current.UnboundObservations) ||
		!slices.Equal(proof.Snapshot.Environments, current.Environments) ||
		!slices.Equal(proof.Snapshot.Slots, current.Slots) ||
		!slices.Equal(proof.Snapshot.Attachments, current.Attachments) ||
		!slices.Equal(proof.Snapshot.FolderNames, current.FolderNames) {
		return nil, repositoryTransferConflict(repoerrors.TaskTransferRepositoryRuntimeBusy, "repository inventory changed since preflight")
	}
	if !sameTransferRegistrations(proof.Snapshot.Registrations, current.Registrations) ||
		!sameTransferRegistrations(proof.Snapshot.Candidates, current.Candidates) ||
		!slices.Equal(proof.Snapshot.Connections, current.Connections) ||
		proof.Snapshot.ExecutorGitCredentials != current.ExecutorGitCredentials {
		return nil, repositoryTransferConflict(repoerrors.TaskTransferRepositoryMappingRequired, "repository registrations changed since preflight")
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
	if err := validateTransferEnvironmentRuntime(current.Environments); err != nil {
		return err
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
	if err := r.rebindSettledTransferRows(ctx, tx, catalog, remap); err != nil {
		return err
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
