package sqlite

import (
	"strings"
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/db/dialect"
	usermodels "github.com/kdlbs/kandev/apps/backend/internal/user/models"
)

func TestTaskListOrderBy_UsesDialectTitleOrdering(t *testing.T) {
	sqliteOrder := taskListOrderBy("sqlite3", "t", usermodels.TasksListSortTitleAsc)
	if !strings.Contains(sqliteOrder, "t.title COLLATE NOCASE ASC") {
		t.Fatalf("sqlite order = %q, want NOCASE title ordering", sqliteOrder)
	}

	postgresOrder := taskListOrderBy(dialect.PGX, "t", usermodels.TasksListSortTitleAsc)
	if strings.Contains(postgresOrder, "COLLATE NOCASE") {
		t.Fatalf("postgres order = %q, must not use SQLite-only COLLATE NOCASE", postgresOrder)
	}
	if !strings.Contains(postgresOrder, "LOWER(t.title) ASC") {
		t.Fatalf("postgres order = %q, want LOWER(title) ordering", postgresOrder)
	}
}

func TestTaskSearchSelectQuery_OrdersOutsideDistinctForPostgres(t *testing.T) {
	query := taskSearchSelectQuery(dialect.PGX, "", "ILIKE", usermodels.TasksListSortTitleAsc)
	distinctIndex := strings.Index(query, "SELECT DISTINCT")
	orderIndex := strings.LastIndex(query, "ORDER BY")
	if distinctIndex == -1 {
		t.Fatalf("query = %q, want SELECT DISTINCT", query)
	}
	if orderIndex == -1 {
		t.Fatalf("query = %q, want ORDER BY", query)
	}
	if orderIndex < distinctIndex {
		t.Fatalf("query = %q, ORDER BY must be outside SELECT DISTINCT subquery", query)
	}
	if strings.Contains(query[distinctIndex:orderIndex], "LOWER(") {
		t.Fatalf("query = %q, distinct subquery must not order by LOWER(title)", query)
	}
	if !strings.Contains(query, "ORDER BY LOWER(task_search.title) ASC") {
		t.Fatalf("query = %q, want outer Postgres title ordering", query)
	}
}

func TestDetachTaskQueryUsesDialectJSONFunctions(t *testing.T) {
	sqliteQuery := detachTaskQuery(dialect.SQLite3)
	if !strings.Contains(sqliteQuery, "json_set") || strings.Contains(sqliteQuery, "jsonb_set") {
		t.Fatalf("SQLite detach query uses wrong JSON functions: %s", sqliteQuery)
	}

	postgresQuery := detachTaskQuery(dialect.PGX)
	if !strings.Contains(postgresQuery, "jsonb_set") || !strings.Contains(postgresQuery, "jsonb_extract_path_text") {
		t.Fatalf("Postgres detach query must use JSONB functions: %s", postgresQuery)
	}
	if strings.Contains(postgresQuery, "json_extract(") || strings.Contains(postgresQuery, "json_set(") {
		t.Fatalf("Postgres detach query uses SQLite JSON functions: %s", postgresQuery)
	}
}

// A facet selection is page-local and never an order-by input: a facet sort
// string must produce exactly the default ordering.
func TestTaskListOrderBy_FacetSortUsesDefaultOrdering(t *testing.T) {
	defaultOrder := taskListOrderBy("sqlite3", "t", usermodels.TasksListSortDefault)
	for _, sort := range []string{"facet:kandev-plugin-tags:tags", "facet:com.example.tags:tags"} {
		if got := taskListOrderBy("sqlite3", "t", sort); got != defaultOrder {
			t.Fatalf("taskListOrderBy(%q) = %q, want default ordering %q", sort, got, defaultOrder)
		}
	}
}
