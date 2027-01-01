package sshconnections

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jmoiron/sqlx"
	"golang.org/x/crypto/ssh"
	"strings"
	"testing"
)

func TestExecutorProbeRequiresEnabledSavedBinding(t *testing.T) {
	if _, _, _, err := NewService(false, nil, nil).OpenExecutor(context.Background(), "executor"); !errors.Is(err, ErrDisabled) {
		t.Fatalf("disabled probe: %v", err)
	}
	s, ctx := identityService(t)
	if _, err := s.store.db.Exec(`CREATE TABLE executors(id TEXT PRIMARY KEY,type TEXT,config TEXT,deleted_at TIMESTAMP)`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.store.db.Exec(`INSERT INTO executors(id,type,config) VALUES ('legacy','ssh','{"ssh_host":"arbitrary"}')`); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := s.OpenExecutor(ctx, "legacy"); !errors.Is(err, ErrInvalidRoute) {
		t.Fatalf("inline config accepted: %v", err)
	}
	if _, _, _, err := s.OpenExecutor(ctx, "missing"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown executor: %v", err)
	}
}

// @covers AC-EXECUTORS-SSH-WORKSPACES-002.10
func TestSSHWorkspaceManagementOpenRequiresScannedRoute(t *testing.T) {
	s, ctx := identityService(t)
	identity := newWireIdentity(t, s, ctx, "workspace")
	hostA := newWireHost(t, identity.PublicKey)
	hostB := newWireHost(t, identity.PublicKey)
	routes := []Route{trustWireRoute(t, s, ctx, hostA, identity, ""), trustWireRoute(t, s, ctx, hostB, identity, "")}
	for i := range routes {
		var err error
		routes[i], err = s.TestConnection(ctx, routes[i].Destination.ID, routes[i].Stamp)
		if err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.store.db.Exec(`CREATE TABLE executors(id TEXT PRIMARY KEY,type TEXT,config TEXT,deleted_at TIMESTAMP)`); err != nil {
		t.Fatal(err)
	}
	bind := func(route Route) {
		t.Helper()
		config := map[string]string{ConnectionConfigKey: route.Destination.ID, "ssh_connection_stamp": route.Stamp}
		data, err := json.Marshal(config)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = s.store.db.Exec(`INSERT INTO executors(id,type,config) VALUES ('workspace','ssh',?) ON CONFLICT(id) DO UPDATE SET config=excluded.config`, string(data)); err != nil {
			t.Fatal(err)
		}
	}
	bind(routes[0])
	client, target, cleanup, err := s.OpenExecutorForManagementAt(ctx, "workspace", routes[0].Stamp)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(cleanup)
	if client == nil || target.PinnedFingerprint != hostA.fingerprint {
		t.Fatal("validated open did not select scanned host")
	}
	bind(routes[1])
	if target.PinnedFingerprint != hostA.fingerprint {
		t.Fatal("rebind changed an already-open target")
	}
	assertWorkspaceClientStaysOnHost(t, client, identity.PublicKey, hostA, hostB)
	cleanup()
	beforeA, beforeB := hostA.keyCalls.Load(), hostB.keyCalls.Load()
	for _, stamp := range []string{routes[0].Stamp, ""} {
		_, _, closeProbe, openErr := s.OpenExecutorForManagementAt(ctx, "workspace", stamp)
		closeProbe()
		want := ErrConflict
		if stamp == "" {
			want = ErrInvalidRoute
		}
		if !errors.Is(openErr, want) {
			t.Fatalf("stamp %q: got %v, want %v", stamp, openErr, want)
		}
	}
	if hostA.keyCalls.Load() != beforeA || hostB.keyCalls.Load() != beforeB {
		t.Fatal("stale scan attempted authentication")
	}
	client, target, cleanup, err = s.OpenExecutorForManagementAt(ctx, "workspace", routes[1].Stamp)
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	if client == nil || target.PinnedFingerprint != hostB.fingerprint {
		t.Fatal("fresh scan did not select rebound host")
	}
	cleanup()
	assertWorkspaceRevisionChanges(t, s, ctx, hostB, routes[1], bind)
}

func assertWorkspaceClientStaysOnHost(t *testing.T, client *ssh.Client, key string, selected, other *wireHost) {
	t.Helper()
	beforeSelected, beforeOther := selected.executions.Load(), other.executions.Load()
	session, err := client.NewSession()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = session.Close() }()
	session.Stdin = strings.NewReader(key)
	if err := session.Run(enrollmentScript); err != nil {
		t.Fatal(err)
	}
	if selected.executions.Load() != beforeSelected+1 || other.executions.Load() != beforeOther {
		t.Fatal("command after executor rebind did not stay on the selected host")
	}
}

func assertWorkspaceRevisionChanges(t *testing.T, s *Service, ctx context.Context, host *wireHost, route Route, bind func(Route)) {
	t.Helper()
	for _, change := range []string{"trust", "endpoint"} {
		t.Run(change, func(t *testing.T) {
			scanned := route.Stamp
			var err error
			if change == "trust" {
				fingerprint := host.changeHostKey(t)
				observation, observeErr := s.Observe(ctx, route.Destination.ID, route.Stamp)
				if observeErr != nil {
					t.Fatal(observeErr)
				}
				route, err = s.Trust(ctx, route.Destination.ID, route.Stamp, observation.Receipt, fingerprint)
			} else {
				connection := route.Destination
				connection.User = "edited-user"
				route, err = s.SaveConnection(ctx, SaveConnectionRequest{Connection: connection, ExpectedVersion: connection.Version})
			}
			if err != nil {
				t.Fatal(err)
			}
			bind(route)
			before := host.keyCalls.Load()
			_, _, cleanup, err := s.OpenExecutorForManagementAt(ctx, "workspace", scanned)
			cleanup()
			if !errors.Is(err, ErrConflict) || host.keyCalls.Load() != before {
				t.Fatalf("changed %s did not reject before authentication: %v", change, err)
			}
		})
	}
}

// @covers AC-EXECUTORS-SSH-CONNECTIONS-002.8, AC-EXECUTORS-SSH-CONNECTIONS-005.3
func TestExecutorConnectionHoldsRouteUntilCleanup(t *testing.T) {
	t.Setenv("SSH_AUTH_SOCK", "")
	s, ctx := identityService(t)
	identity := newWireIdentity(t, s, ctx, "destination")
	host := newWireHost(t, identity.PublicKey)
	route := trustWireRoute(t, s, ctx, host, identity, "")
	route, err := s.TestConnection(ctx, route.Destination.ID, route.Stamp)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.store.db.Exec(`CREATE TABLE executors(id TEXT PRIMARY KEY,type TEXT,config TEXT,deleted_at TIMESTAMP)`); err != nil {
		t.Fatal(err)
	}
	config := map[string]string{ConnectionConfigKey: route.Destination.ID, "ssh_connection_stamp": route.Stamp}
	data, err := json.Marshal(config)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.store.db.Exec(`INSERT INTO executors(id,type,config) VALUES ('executor','ssh',?)`, string(data)); err != nil {
		t.Fatal(err)
	}
	if err = s.store.write(ctx, func(tx *sqlx.Tx) error { return s.BindExecutorIn(ctx, tx, "executor", "ssh", config) }); err != nil {
		t.Fatal(err)
	}
	client, target, cleanup, err := s.OpenExecutor(ctx, "executor")
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	if client == nil || target.PinnedFingerprint != host.fingerprint {
		t.Fatal("missing authenticated pinned transport")
	}
	changed := route.Destination
	changed.User = "changed"
	if _, err = s.store.SaveConnection(ctx, changed, changed.Version); !errors.Is(err, ErrInUse) {
		t.Fatalf("active cleanup route changed: %v", err)
	}
	cleanup()
	cleanup()
	host.rejectKey.Store(true)
	client, target, cleanup, err = s.OpenExecutorProbe(ctx, "executor")
	cleanup()
	if err == nil || client != nil || target == nil || target.Host != route.Destination.Host {
		t.Fatalf("failed reachability probe lost its destination: target=%v err=%v", target, err)
	}
	if _, err = s.store.SaveConnection(ctx, changed, changed.Version); err != nil {
		t.Fatal(err)
	}
	before := host.keyCalls.Load()
	if _, _, _, err = s.OpenExecutor(ctx, "executor"); !errors.Is(err, ErrInvalidRoute) {
		t.Fatalf("stale route accepted: %v", err)
	}
	if host.keyCalls.Load() != before {
		t.Fatal("stale binding attempted authentication")
	}
	var refs int
	if err = s.store.db.Get(&refs, `SELECT COUNT(*) FROM ssh_connection_refs WHERE owner_type='probe'`); err != nil || refs != 0 {
		t.Fatalf("cleanup left probe refs: %d %v", refs, err)
	}
}
