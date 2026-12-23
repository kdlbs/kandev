package sqlite

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/db/dialect"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
)

func (r *Repository) lockTaskTransferRelations(
	ctx context.Context,
	tx *sqlx.Tx,
	projections []transferWorkspaceProjection,
	counts []transferWorkspaceProjection,
	inventory transferRelationInventory,
	repositoryBacked bool,
) error {
	if !dialect.IsPostgres(r.db.DriverName()) {
		_, err := tx.ExecContext(ctx, `UPDATE task_transfer_serialization SET version = version WHERE id = 1`)
		return err
	}
	tableSet := map[string]struct{}{
		"tasks": {}, "task_step_transitions": {}, "workspaces": {}, "workflows": {}, "workflow_steps": {}, "task_transfer_operations": {},
		"task_transfer_audit": {}, "task_transfer_serialization": {},
	}
	if inventory.labels {
		tableSet["office_labels"] = struct{}{}
	}
	if inventory.treeHolds {
		tableSet["office_task_tree_holds"] = struct{}{}
	}
	if inventory.agentProfiles {
		tableSet["agent_profiles"] = struct{}{}
	}
	// A task without repositories needs no repository reservation: every writer
	// that could give it one also locks the task row reserved above.
	if repositoryBacked {
		for _, table := range inventory.repositories.tables() {
			tableSet[table] = struct{}{}
		}
	}
	for _, relation := range append(append([]transferWorkspaceProjection{}, projections...), counts...) {
		tableSet[relation.table] = struct{}{}
	}
	var workspaceTable string
	tables := make([]string, 0, len(tableSet))
	for table := range tableSet {
		if !validTransferRelationName(table) {
			return fmt.Errorf("invalid task transfer relation name")
		}
		quoted := `"` + strings.ReplaceAll(table, `"`, `""`) + `"`
		if table == "workspaces" {
			workspaceTable = quoted
			continue
		}
		tables = append(tables, quoted)
	}
	sort.Strings(tables)
	if workspaceTable != "" {
		if err := lockTaskTransferRelationsNowait(ctx, tx, workspaceTable, "SHARE ROW EXCLUSIVE"); err != nil {
			return err
		}
	}
	return lockTaskTransferRelationsNowait(ctx, tx, strings.Join(tables, ", "), "EXCLUSIVE")
}

func lockTaskTransferRelationsNowait(ctx context.Context, tx *sqlx.Tx, tables, mode string) error {
	if tables == "" {
		return nil
	}
	_, err := tx.ExecContext(ctx, `LOCK TABLE `+tables+` IN `+mode+` MODE NOWAIT`)
	var busy *pgconn.PgError
	if errors.As(err, &busy) && busy.Code == "55P03" {
		return repoerrors.NewTaskTransferConflict(repoerrors.TaskTransferRelationsBusy, "transfer relations busy")
	}
	return err
}

func validTransferRelationName(name string) bool {
	if name == "" {
		return false
	}
	for _, character := range name {
		if (character < 'a' || character > 'z') && (character < '0' || character > '9') && character != '_' {
			return false
		}
	}
	return true
}

func (r *Repository) inspectTaskTransferRelations(
	ctx context.Context,
) ([]transferWorkspaceProjection, []transferWorkspaceProjection, transferRelationInventory, error) {
	projections, err := r.presentTransferTables(ctx, transferWorkspaceProjections, true)
	if err != nil {
		return nil, nil, transferRelationInventory{}, err
	}
	counts, err := r.presentTransferTables(ctx, transferPreservationTables, false)
	if err != nil {
		return nil, nil, transferRelationInventory{}, err
	}
	projections, counts, err = r.addDiscoveredTaskTransferRelations(ctx, projections, counts)
	if err != nil {
		return nil, nil, transferRelationInventory{}, err
	}
	inventory, err := r.inspectTransferRelationInventory(ctx)
	if err != nil {
		return nil, nil, transferRelationInventory{}, err
	}
	inventory.repositories, err = r.inspectTransferRepositoryCatalog(ctx)
	if err != nil {
		return nil, nil, transferRelationInventory{}, err
	}
	return projections, counts, inventory, nil
}

func (r *Repository) inspectTransferRelationInventory(ctx context.Context) (transferRelationInventory, error) {
	has := func(table string, columns ...string) (bool, error) {
		return r.relationHasColumns(ctx, table, columns...)
	}
	taskLabels, err := has("office_task_labels", "task_id", "label_id")
	if err != nil {
		return transferRelationInventory{}, err
	}
	labels, err := has("office_labels", "id", "workspace_id")
	if err != nil {
		return transferRelationInventory{}, err
	}
	groups, err := has("task_workspace_groups", "owner_task_id")
	if err != nil {
		return transferRelationInventory{}, err
	}
	members, err := has("task_workspace_group_members", "task_id")
	if err != nil {
		return transferRelationInventory{}, err
	}
	pendingMoves, err := has("pending_moves", "task_id", "workflow_id", "workflow_step_id")
	if err != nil {
		return transferRelationInventory{}, err
	}
	participants, err := has("workflow_step_participants", "task_id", "step_id", "id")
	if err != nil {
		return transferRelationInventory{}, err
	}
	decisions, err := has("workflow_step_decisions", "task_id", "step_id", "id")
	if err != nil {
		return transferRelationInventory{}, err
	}
	holds, err := has("office_task_tree_holds", "root_task_id", "workspace_id")
	if err != nil {
		return transferRelationInventory{}, err
	}
	holdMembers, err := has("office_task_tree_hold_members", "hold_id", "task_id")
	if err != nil {
		return transferRelationInventory{}, err
	}
	agentProfiles, err := has("agent_profiles", "id", "workspace_id", "role", "deleted_at", "enabled", "status")
	automationCleanupJobs, cleanupErr := has("automation_task_cleanup_jobs", "task_id", "state")
	if err == nil {
		err = cleanupErr
	}
	return transferRelationInventory{
		labels: taskLabels && labels, groups: groups && members, pendingMoves: pendingMoves,
		participants: participants, decisions: decisions, treeHolds: holds && holdMembers,
		agentProfiles: agentProfiles, automationCleanupJobs: automationCleanupJobs,
	}, err
}

func (r *Repository) addDiscoveredTaskTransferRelations(
	ctx context.Context,
	projections []transferWorkspaceProjection,
	counts []transferWorkspaceProjection,
) ([]transferWorkspaceProjection, []transferWorkspaceProjection, error) {
	tables, err := r.transferRelationTableNames(ctx)
	if err != nil {
		return nil, nil, err
	}
	for _, table := range tables {
		if table == "task_step_transitions" || table == "task_transfer_operations" || table == "task_transfer_audit" {
			continue
		}
		hasTaskID, relationErr := r.relationHasColumns(ctx, table, "task_id")
		if relationErr != nil {
			return nil, nil, relationErr
		}
		if !hasTaskID {
			continue
		}
		count := transferWorkspaceProjection{table: table, taskColumn: "task_id", identityColumn: "task_id"}
		hasWorkspaceID, relationErr := r.relationHasColumns(ctx, table, "workspace_id")
		if relationErr != nil {
			return nil, nil, relationErr
		}
		if hasWorkspaceID {
			count.unmappedOwner = !approvedTransferWorkspaceOwner(table, projections, counts)
		}
		counts = appendTransferRelationIfMissing(counts, count)
	}
	sort.Slice(projections, func(i, j int) bool { return projections[i].table < projections[j].table })
	sort.Slice(counts, func(i, j int) bool {
		if counts[i].table == counts[j].table {
			return counts[i].receiptKey < counts[j].receiptKey
		}
		return counts[i].table < counts[j].table
	})
	return projections, counts, nil
}

func approvedTransferWorkspaceOwner(table string, projections, preserved []transferWorkspaceProjection) bool {
	for _, relation := range projections {
		if relation.table == table {
			return true
		}
	}
	for _, relation := range preserved {
		if relation.table == table && relation.taskColumn == "task_id" && relation.workspaceOwnership == transferWorkspaceCaptured {
			return true
		}
	}
	return false
}

func (r *Repository) validateUnmappedTransferRelations(ctx context.Context, tx *sqlx.Tx, taskID string, relations []transferWorkspaceProjection) error {
	for _, relation := range relations {
		if !relation.unmappedOwner {
			continue
		}
		var count int
		query := `SELECT COUNT(*) FROM "` + relation.table + `" WHERE task_id = ?`
		if err := tx.GetContext(ctx, &count, r.db.Rebind(query), taskID); err != nil {
			return err
		}
		if count != 0 {
			return repoerrors.NewTaskTransferConflict(repoerrors.TaskTransferWorkspaceRelationUnmapped,
				fmt.Sprintf("task transfer relation %q has unapproved workspace ownership", relation.table))
		}
	}
	return nil
}

func (r *Repository) transferRelationTableNames(ctx context.Context) ([]string, error) {
	var tables []string
	if dialect.IsPostgres(r.db.DriverName()) {
		err := r.ro.SelectContext(ctx, &tables, `
			SELECT table_name FROM information_schema.tables
			WHERE table_schema = current_schema() AND table_type = 'BASE TABLE' ORDER BY table_name`)
		return tables, err
	}
	err := r.ro.SelectContext(ctx, &tables, `
		SELECT name FROM sqlite_master WHERE type = 'table' AND name NOT LIKE 'sqlite_%' ORDER BY name`)
	return tables, err
}

func appendTransferRelationIfMissing(
	relations []transferWorkspaceProjection,
	candidate transferWorkspaceProjection,
) []transferWorkspaceProjection {
	for index, existing := range relations {
		if existing.table == candidate.table && existing.taskColumn == candidate.taskColumn {
			relations[index].unmappedOwner = existing.unmappedOwner || candidate.unmappedOwner
			return relations
		}
	}
	return append(relations, candidate)
}

func (r *Repository) presentTransferTables(
	ctx context.Context,
	candidates []transferWorkspaceProjection,
	requireWorkspace bool,
) ([]transferWorkspaceProjection, error) {
	present := make([]transferWorkspaceProjection, 0, len(candidates))
	for _, candidate := range candidates {
		columns := []string{candidate.taskColumn}
		if candidate.identityColumn != "" && candidate.identityColumn != candidate.taskColumn {
			columns = append(columns, candidate.identityColumn)
		}
		if requireWorkspace {
			columns = append(columns, "workspace_id")
		}
		hasColumns, err := r.relationHasColumns(ctx, candidate.table, columns...)
		if err != nil {
			return nil, err
		}
		if hasColumns {
			present = append(present, candidate)
		}
	}
	sort.Slice(present, func(i, j int) bool { return present[i].table < present[j].table })
	return present, nil
}

func (r *Repository) relationHasColumns(ctx context.Context, table string, columns ...string) (bool, error) {
	if dialect.IsPostgres(r.db.DriverName()) {
		var found []string
		err := r.ro.SelectContext(ctx, &found, r.ro.Rebind(`
			SELECT column_name FROM information_schema.columns
			WHERE table_schema = current_schema() AND table_name = ?`), table)
		return containsTransferColumns(found, columns), err
	}
	query := fmt.Sprintf(`PRAGMA table_info(%q)`, table)
	rows, err := r.ro.QueryxContext(ctx, query)
	if err != nil {
		return false, err
	}
	defer func() { _ = rows.Close() }()
	found := make([]string, 0, len(columns))
	for rows.Next() {
		var cid int
		var name, dataType string
		var notNull, primaryKey int
		var defaultValue interface{}
		if err := rows.Scan(&cid, &name, &dataType, &notNull, &defaultValue, &primaryKey); err != nil {
			return false, err
		}
		found = append(found, name)
	}
	return containsTransferColumns(found, columns), rows.Err()
}

func containsTransferColumns(found, required []string) bool {
	set := make(map[string]struct{}, len(found))
	for _, column := range found {
		set[column] = struct{}{}
	}
	for _, column := range required {
		if _, ok := set[column]; !ok {
			return false
		}
	}
	return len(found) > 0
}
