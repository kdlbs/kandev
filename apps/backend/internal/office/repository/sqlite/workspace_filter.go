package sqlite

import "strings"

// outsideWorkspaces renders a predicate dropping rows of the named workspaces.
// It filters before LIMIT, so skipped rows cannot starve other workspaces.
func outsideWorkspaces(column string, workspaceIDs []string) (string, []interface{}) {
	if len(workspaceIDs) == 0 {
		return "", nil
	}
	args := make([]interface{}, len(workspaceIDs))
	for i, id := range workspaceIDs {
		args[i] = id
	}
	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(workspaceIDs)), ",")
	return " AND " + column + " NOT IN (" + placeholders + ")", args
}
