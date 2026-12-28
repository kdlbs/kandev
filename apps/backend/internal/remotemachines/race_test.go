package remotemachines

import (
	"errors"
	"sync"
	"testing"

	"github.com/kandev/kandev/internal/testutil"
)

// @covers AC-EXECUTORS-MACHINE-ENROLL-004.3
func TestApproveRacesLinkClose(t *testing.T) {
	testApproveRacesLinkClose(t, openSQLiteStore(t), 200)
}

func TestPostgresApproveRacesLinkClose(t *testing.T) {
	db := testutil.OpenIsolatedPostgres(t, testutil.PostgresDSNFromEnv(t))
	store, err := NewStore(db, testMasterKey)
	if err != nil {
		t.Fatal(err)
	}
	testApproveRacesLinkClose(t, store, 200)
}

// Each pair races one approval against the closure of its link. Exactly one
// outcome commits: approved before the close, or expired and rejected.
func testApproveRacesLinkClose(t *testing.T, store *Store, pairs int) {
	env := newTestEnv(t, store)
	type pair struct{ link, machine string }
	all := make([]pair, pairs)
	for i := range all {
		link := mustCreateLink(t, env)
		all[i] = pair{link.Link.ID, seedMachine(t, env, link.Link.ID)}
	}
	approveErrs := make([]error, pairs)
	var wg sync.WaitGroup
	for i, p := range all {
		wg.Add(2)
		go func() {
			defer wg.Done()
			_, approveErrs[i] = env.svc.Decide(adminCtx(), p.machine, ActionApprove)
		}()
		go func() {
			defer wg.Done()
			if _, err := env.svc.CloseLink(adminCtx(), p.link); err != nil {
				t.Errorf("close: %v", err)
			}
		}()
	}
	wg.Wait()
	for i, p := range all {
		state := machineState(t, env, p.machine)
		var conflict *StateConflict
		switch {
		case approveErrs[i] == nil && state == StateDisconnected:
		case errors.As(approveErrs[i], &conflict) && conflict.State == StatusExpired && state == StatusExpired:
		default:
			t.Fatalf("pair %d: approve err=%v, final state=%q", i, approveErrs[i], state)
		}
	}
}

func TestPostgresConcurrentClaims(t *testing.T) {
	db := testutil.OpenIsolatedPostgres(t, testutil.PostgresDSNFromEnv(t))
	store, err := NewStore(db, testMasterKey)
	if err != nil {
		t.Fatal(err)
	}
	testConcurrentClaims(t, store)
}

// @covers AC-EXECUTORS-MACHINE-ENROLL-001.1
func TestConcurrentCreatesShareOneLink(t *testing.T) {
	testConcurrentCreates(t, openSQLiteStore(t))
}

func TestPostgresConcurrentCreatesShareOneLink(t *testing.T) {
	db := testutil.OpenIsolatedPostgres(t, testutil.PostgresDSNFromEnv(t))
	db.SetMaxOpenConns(8)
	store, err := NewStore(db, testMasterKey)
	if err != nil {
		t.Fatal(err)
	}
	testConcurrentCreates(t, store)
}

// Retries of one create request racing each other return one link and its
// secret.
func testConcurrentCreates(t *testing.T, store *Store) {
	env := newTestEnv(t, store)
	const rounds, callers = 20, 8
	for range rounds {
		req := validCreate()
		results := make([]CreatedLink, callers)
		errs := make([]error, callers)
		start := make(chan struct{})
		var wg sync.WaitGroup
		for i := range callers {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-start
				results[i], errs[i] = env.svc.CreateLink(adminCtx(), req)
			}()
		}
		close(start)
		wg.Wait()
		for i := range callers {
			if errs[i] != nil {
				t.Fatalf("create %d: %v", i, errs[i])
			}
			if results[i].Link.ID != results[0].Link.ID {
				t.Fatalf("create %d made link %s, want %s", i, results[i].Link.ID, results[0].Link.ID)
			}
			if results[i].Secret == "" || results[i].Secret != results[0].Secret {
				t.Fatalf("create %d returned secret %q, want %q", i, results[i].Secret, results[0].Secret)
			}
		}
	}
}
