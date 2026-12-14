package sqlite

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/require"
	"golang.org/x/sync/errgroup"

	dynamicruntime "github.com/kdlbs/kandev/apps/backend/internal/agent/runtime/dynamic"
	"github.com/kdlbs/kandev/apps/backend/internal/db/dialect"
	"github.com/kdlbs/kandev/apps/backend/internal/testutil"
)

func TestNativeRouteOwnerCutoverRollsBackOnSQLite(t *testing.T) {
	checkNativeRouteOwnerRollback(t, openNativeRouteSQLite, []string{
		"create_state_shadow", "copy_states", "create_attempt_shadow", "copy_attempts",
		"drop_attempts", "drop_states", "rename_states", "rename_attempts",
		"add_history_scope", "create_indexes",
	})
}

func TestNativeRouteOwnerCutoverRollsBackOnPostgres(t *testing.T) {
	dsn := testutil.PostgresDSNFromEnv(t)
	checkNativeRouteOwnerRollback(t, func(t *testing.T) *sqlx.DB {
		return openIsolatedPostgresMultiConn(t, dsn, 2)
	}, []string{
		"drop_state_primary_key", "relax_state_session", "add_state_owner", "check_state_owner",
		"relax_attempt_session", "add_attempt_owner", "check_attempt_owner",
		"add_history_scope", "create_indexes",
	})
}

func TestPostgresNativeRouteHistorySerializesLogicalAliases(t *testing.T) {
	ctx := context.Background()
	db := openIsolatedPostgresMultiConn(t, testutil.PostgresDSNFromEnv(t), 4)
	ts := seedPreNativeRouteOwners(t, db)
	repo, err := NewWithDB(db, db, nil)
	require.NoError(t, err)
	_, err = db.Exec(`CREATE TABLE office_run_sessions (id TEXT PRIMARY KEY)`)
	require.NoError(t, err)
	for i := range 4 {
		_, err := db.Exec(db.Rebind(`INSERT INTO office_run_sessions (id) VALUES (?)`), fmt.Sprintf("run-%d", i))
		require.NoError(t, err)
	}
	var group errgroup.Group
	start := make(chan struct{})
	for i := range 4 {
		group.Go(func() error {
			<-start
			decision := dynamicruntime.RouteDecision{
				SessionID:        fmt.Sprintf("native:office-run-session:run-%d", i),
				LogicalProfileID: fmt.Sprintf("office-logical-%d", i), HistoryProfileID: "prof-dyn",
				ExecutionProfileID: fmt.Sprintf("office-candidate-%d", i), Generation: 1,
				ProfileVersion: 3, Status: "starting",
			}
			state := dynamicruntime.RouteState{
				SessionID: decision.SessionID, LogicalProfileID: decision.LogicalProfileID,
				ExecutionProfileID: decision.ExecutionProfileID, Generation: 1,
				ProfileVersion: 3, Status: "starting", UpdatedAt: ts,
			}
			return repo.RecordRouteDecision(ctx, decision, state)
		})
	}
	close(start)
	require.NoError(t, group.Wait())
	history, err := repo.LastRouteSelectionOrdinals(ctx, "prof-dyn")
	require.NoError(t, err)
	ordinals := make([]int64, 0, len(history))
	for _, ordinal := range history {
		ordinals = append(ordinals, ordinal)
	}
	require.ElementsMatch(t, []int64{9, 10, 11, 12, 13}, ordinals)
}

func checkNativeRouteOwnerRollback(t *testing.T, open func(*testing.T) *sqlx.DB, steps []string) {
	t.Helper()
	for _, step := range steps {
		t.Run(step, func(t *testing.T) {
			db := open(t)
			ts := seedPreNativeRouteOwners(t, db)
			before := snapshotNativeRouteTables(t, db)
			repo := &Repository{db: db, failNativeRouteOwnersAfter: step}
			err := repo.ensureNativeRouteOwners(context.Background())
			require.ErrorContains(t, err, "injected failure after "+step)
			require.Equal(t, before, snapshotNativeRouteTables(t, db))

			reopened, err := NewWithDB(db, db, nil)
			require.NoError(t, err)
			assertNativeRouteHistory(t, context.Background(), reopened, ts)
		})
	}
}

func snapshotNativeRouteTables(t *testing.T, db *sqlx.DB) []byte {
	t.Helper()
	queries := []string{
		`SELECT * FROM dynamic_route_states ORDER BY session_id`,
		`SELECT * FROM dynamic_route_attempts ORDER BY id`,
	}
	if dialect.IsPostgres(db.DriverName()) {
		queries = append(queries,
			`SELECT table_name, ordinal_position, column_name, data_type, is_nullable, column_default
			 FROM information_schema.columns WHERE table_schema = current_schema() AND table_name LIKE 'dynamic_route_%'
			 ORDER BY table_name, ordinal_position`,
			`SELECT conrelid::regclass::text, conname, pg_get_constraintdef(oid)
			 FROM pg_constraint WHERE conrelid IN ('dynamic_route_states'::regclass, 'dynamic_route_attempts'::regclass)
			 ORDER BY conrelid::regclass::text, conname`,
			`SELECT tablename, indexname, indexdef FROM pg_indexes
			 WHERE schemaname = current_schema() AND tablename LIKE 'dynamic_route_%' ORDER BY indexname`,
		)
	} else {
		queries = append(queries, `SELECT type, name, tbl_name, sql FROM sqlite_master
			WHERE tbl_name LIKE 'dynamic_route_%' ORDER BY type, name`)
	}
	var result [][]any
	for _, query := range queries {
		rows, err := db.Queryx(query)
		require.NoError(t, err)
		for rows.Next() {
			row, err := rows.SliceScan()
			if err != nil {
				_ = rows.Close()
				t.Fatalf("scan migration checkpoint: %v", err)
			}
			result = append(result, row)
		}
		require.NoError(t, rows.Close())
		require.NoError(t, rows.Err())
	}
	encoded, err := json.Marshal(result)
	require.NoError(t, err)
	return encoded
}
