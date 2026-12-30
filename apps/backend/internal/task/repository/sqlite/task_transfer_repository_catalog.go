package sqlite

import (
	"context"

	kandevdb "github.com/kandev/kandev/internal/db"
)

const (
	columnWorkspaceID           = "workspace_id"
	transferTableTurnChangeSets = "turn_change_sets"
)

func (r *Repository) inspectTransferRepositoryCatalog(ctx context.Context) (transferRepositoryCatalog, error) {
	var catalog transferRepositoryCatalog
	for _, optional := range []struct {
		present *bool
		table   string
		columns []string
	}{
		{&catalog.changeSets, transferTableTurnChangeSets, []string{"id", string(transferReachTask)}},
		{&catalog.automationRuns, transferTableAutomationRuns, []string{"id", string(transferReachTask), columnStatus, "retry_group_id"}},
		{&catalog.credentialSettings, transferTableCredentialSettings, []string{columnWorkspaceID, "task_git_credentials_mode"}},
		{&catalog.taskAutomation, transferTableGitHubTaskOptions, []string{string(transferReachTask), "pr_scope_migrated_at", columnUpdatedAt}},
		{&catalog.taskMRAutomation, transferTableGitLabTaskOptions, []string{string(transferReachTask), "automation_revision"}},
	} {
		present, err := r.relationHasColumns(ctx, optional.table, optional.columns...)
		if err != nil {
			return catalog, err
		}
		*optional.present = present
	}
	var err error
	if catalog.remap, err = r.presentTransferRemapRelations(ctx); err != nil {
		return catalog, err
	}
	if catalog.quiescence, err = r.presentTransferQuiescenceGuards(ctx); err != nil {
		return catalog, err
	}
	if catalog.creators, err = r.presentTransferTaskCreators(ctx); err != nil {
		return catalog, err
	}
	if catalog.connections, err = r.presentTransferProviderConnections(ctx); err != nil {
		return catalog, err
	}
	err = r.classifyTransferRelations(ctx, &catalog)
	return catalog, err
}

// classifyTransferRelations sorts the tables that can hold repository references
// of a task and are neither rebound nor history into authority and unknown.
func (r *Repository) classifyTransferRelations(ctx context.Context, catalog *transferRepositoryCatalog) error {
	tables, err := r.transferRelationTableNames(ctx)
	if err != nil {
		return err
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
			return err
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
			return err
		}
		catalog.authority = append(catalog.authority, relation)
	}
	return nil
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
