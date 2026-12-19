package backendapp

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/require"

	authstore "github.com/kandev/kandev/internal/auth/store"
	"github.com/kandev/kandev/internal/db"
)

func (target *ssoUpgradeTarget) rollbackRealAuthExpansionBeforeCommit(t *testing.T) {
	t.Helper()
	raw := target.rawDB(t)
	if target.engine == "postgres" {
		cfg, err := pgx.ParseConfig(target.adminDSN)
		require.NoError(t, err)
		cfg.Database = target.pgDBName
		cfg.DefaultQueryExecMode = pgx.QueryExecModeSimpleProtocol
		isolated := sql.OpenDB(ssoExpansionConnector{stdlib.GetConnector(*cfg)})
		defer func() { _ = isolated.Close() }()
		isolated.SetMaxOpenConns(1)
		raw = sqlx.NewDb(isolated, "pgx")
	}

	tokenColumns, err := db.TableColumns(raw, "auth_api_tokens")
	require.NoError(t, err)
	require.False(t, tokenColumns["workspace_id"], "prior fixture unexpectedly has inline workspace grants")
	require.False(t, tokenColumns["access"], "prior fixture unexpectedly has inline access grants")
	inviteColumns, err := db.TableColumns(raw, "auth_invites")
	require.NoError(t, err)
	require.True(t, inviteColumns["org_id"], "prior fixture is missing the compatibility migration's target column")
	_, err = authstore.New(raw, raw)
	require.NoError(t, err, "pre-initialize the separately versioned SSO schema")
	_, err = raw.Exec(`DROP TABLE auth_external_agent_grants`)
	require.NoError(t, err, "restore the order 01 expansion precondition")

	_, err = raw.Exec(`BEGIN`)
	require.NoError(t, err)
	transactionOpen := true
	defer func() {
		if transactionOpen {
			_, _ = raw.Exec(`ROLLBACK`)
		}
	}()

	// Make the earlier compatibility migration applicable in this transaction;
	// PostgreSQL aborts a transaction after its duplicate-column error.
	_, err = raw.Exec(`ALTER TABLE auth_invites DROP COLUMN org_id`)
	require.NoError(t, err)
	_, err = authstore.New(raw, raw)
	require.NoError(t, err)

	exists, err := db.TableExists(raw, "auth_external_agent_grants")
	require.NoError(t, err)
	require.True(t, exists, "real auth store initializer did not create its expansion table")
	grantColumns, err := db.TableColumns(raw, "auth_external_agent_grants")
	require.NoError(t, err)
	require.Equal(t, map[string]bool{
		"token_id": true, "workspace_mode": true, "access": true,
		"workspace_ids_json": true, "management_grants_json": true,
	}, grantColumns, "real auth store initializer created an unexpected expansion schema")

	_, err = raw.Exec(`ROLLBACK`)
	require.NoError(t, err)
	transactionOpen = false

	target.assertExpansionAbsent(t)
	rolledBackInviteColumns, err := db.TableColumns(raw, "auth_invites")
	require.NoError(t, err)
	require.True(t, rolledBackInviteColumns["org_id"], "rollback did not restore the prior invite schema")
}

// authstore.New takes a DB and issues multiple statements. Keep them on one
// disposable connection until the explicit rollback. The pgx session reset
// normally discards connections with an open transaction between DB calls.
type ssoExpansionConnector struct{ driver.Connector }

func (c ssoExpansionConnector) Connect(ctx context.Context) (driver.Conn, error) {
	conn, err := c.Connector.Connect(ctx)
	if err != nil {
		return nil, err
	}
	pg, ok := conn.(*stdlib.Conn)
	if !ok {
		_ = conn.Close()
		return nil, fmt.Errorf("unexpected expansion driver %T", conn)
	}
	return ssoExpansionConn{pg}, nil
}

type ssoExpansionConn struct{ *stdlib.Conn }

func (ssoExpansionConn) ResetSession(context.Context) error { return nil }
