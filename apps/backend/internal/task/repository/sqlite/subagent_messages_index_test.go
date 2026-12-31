package sqlite

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestSubagentRosterReadsUseMessageIndexes(t *testing.T) {
	repo := newRepoForSessionTests(t)
	plan := func(query string) string {
		rows, err := repo.db.Query("EXPLAIN QUERY PLAN "+query, "session")
		require.NoError(t, err)
		defer func() { _ = rows.Close() }()
		var details []string
		for rows.Next() {
			var id, parent, unused int
			var detail string
			require.NoError(t, rows.Scan(&id, &parent, &unused, &detail))
			details = append(details, detail)
		}
		require.NoError(t, rows.Err())
		return strings.Join(details, "\n")
	}

	require.Contains(t, plan(subagentParentCallIDsQuery(repo.db.DriverName())),
		"idx_messages_metadata_parent_tool_call_id")
	require.Contains(t, plan(subagentWaitingCallIDsQuery(repo.db.DriverName())),
		"idx_messages_permission_requests")
}
