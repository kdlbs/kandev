package remotemachines

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/testutil"
)

func createWithEnding(env testEnv, ending string) (CreatedLink, error) {
	req := validCreate()
	req.Code = ending
	return env.svc.CreateLink(adminCtx(), req)
}

func linkCount(t *testing.T, env testEnv) int {
	t.Helper()
	overview, err := env.svc.List(adminCtx())
	if err != nil {
		t.Fatal(err)
	}
	return len(overview.Links)
}

// @covers AC-EXECUTORS-MACHINE-ENROLL-001.1 AC-EXECUTORS-MACHINE-ENROLL-001.8
func TestLinkEndingPolicy(t *testing.T) {
	env := newTestEnv(t, openSQLiteStore(t))
	generated := regexp.MustCompile(`^[0-9a-hjkmnp-tv-z]{6}$`)
	for _, blank := range []string{"", "  "} {
		link, err := createWithEnding(env, blank)
		if err != nil || !generated.MatchString(link.Link.Code) {
			t.Fatalf("blank ending = %q, %v; want a generated code", link.Link.Code, err)
		}
	}
	long := strings.Repeat("a", 32)
	for _, tc := range []struct{ typed, want string }{{" Lab-Boxes ", "lab-boxes"}, {"a1b", "a1b"}, {"a--b", "a--b"}, {long, long}} {
		link, err := createWithEnding(env, tc.typed)
		if err != nil || link.Link.Code != tc.want {
			t.Errorf("ending %q = %q, %v; want %q", tc.typed, link.Link.Code, err, tc.want)
			continue
		}
		if !strings.Contains(link.Link.Setup.Command, "/m/"+tc.want+" ") {
			t.Errorf("command %q does not use the ending %q", link.Link.Setup.Command, tc.want)
		}
	}
	before := linkCount(t, env)
	router := routerAs(env, &authn.Identity{Synthetic: true, Role: authn.RoleAdmin})
	for _, bad := range []string{"ab", long + "a", "-lab", "lab-", "lab_box", "lab box", "lab/box", "läb", "lab.box"} {
		req := validCreate()
		req.Code = bad
		rec := doJSON(t, router, http.MethodPost, "/api/v1/remote-machines/links", req)
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "remote_machines_invalid_code") {
			t.Errorf("ending %q = %d %s, want 400 invalid code", bad, rec.Code, rec.Body)
		}
	}
	if got := linkCount(t, env); got != before {
		t.Fatalf("refused endings created %d links", got-before)
	}
}

// @covers AC-EXECUTORS-MACHINE-ENROLL-001.9
func TestEndingInUseIsRefused(t *testing.T) {
	env := newTestEnv(t, openSQLiteStore(t))
	req := validCreate()
	req.Code = "lab-boxes"
	first, err := env.svc.CreateLink(adminCtx(), req)
	if err != nil {
		t.Fatal(err)
	}
	again := req
	again.Code = "LAB-boxes"
	if retry, err := env.svc.CreateLink(adminCtx(), again); err != nil || retry.Link.ID != first.Link.ID {
		t.Fatalf("retry = %+v, %v; want link %s", retry.Link, err, first.Link.ID)
	}
	changed := req
	changed.Code = "other-boxes"
	if _, err = env.svc.CreateLink(adminCtx(), changed); !errors.Is(err, ErrInvalid) {
		t.Fatalf("same request with another ending = %v, want ErrInvalid", err)
	}
	router := routerAs(env, &authn.Identity{Synthetic: true, Role: authn.RoleAdmin})
	second := validCreate()
	second.Code = "Lab-Boxes"
	rec := doJSON(t, router, http.MethodPost, "/api/v1/remote-machines/links", second)
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "remote_machines_code_in_use") {
		t.Fatalf("second link with the ending = %d %s, want 409", rec.Code, rec.Body)
	}
	if got := linkCount(t, env); got != 1 {
		t.Fatalf("%d links, want 1", got)
	}
}

// @covers AC-EXECUTORS-MACHINE-ENROLL-001.5 AC-EXECUTORS-MACHINE-ENROLL-001.9
func TestEndedLinkReleasesItsEnding(t *testing.T) {
	endings := map[string]func(testEnv, string) error{
		"closed": func(env testEnv, id string) error {
			_, err := env.svc.CloseLink(adminCtx(), id)
			return err
		},
		"expired": func(env testEnv, _ string) error {
			env.clock.Advance(2 * time.Hour)
			return nil
		},
	}
	for name, end := range endings {
		t.Run(name, func(t *testing.T) {
			env := newTestEnv(t, openSQLiteStore(t))
			old, err := createWithEnding(env, "lab-boxes")
			if err != nil {
				t.Fatal(err)
			}
			machine := seedMachine(t, env, old.Link.ID)
			if _, err = env.svc.Decide(adminCtx(), machine, ActionApprove); err != nil {
				t.Fatal(err)
			}
			if err = end(env, old.Link.ID); err != nil {
				t.Fatal(err)
			}
			if link, ok := env.svc.activeLinkByCode(context.Background(), "lab-boxes"); ok {
				t.Fatalf("ended link %s still serves its script", link.ID)
			}
			renewed, err := createWithEnding(env, "lab-boxes")
			if err != nil || renewed.Link.ID == old.Link.ID {
				t.Fatalf("reuse = %+v, %v; want a new link", renewed.Link, err)
			}
			stale, _ := newClaim(t, old)
			if _, err = env.svc.Claim(context.Background(), testSource, stale); !errors.Is(err, ErrClaimRejected) {
				t.Fatalf("old secret = %v, want ErrClaimRejected", err)
			}
			fresh, _ := newClaim(t, renewed)
			resp, err := env.svc.Claim(context.Background(), testSource, fresh)
			if err != nil {
				t.Fatal(err)
			}
			overview, err := env.svc.List(adminCtx())
			if err != nil {
				t.Fatal(err)
			}
			owners := map[string]string{}
			for _, m := range overview.Machines {
				owners[m.ID] = m.LinkID + " " + m.State
			}
			if owners[machine] != old.Link.ID+" "+StateDisconnected || owners[resp.MachineID] != renewed.Link.ID+" "+StatusPending {
				t.Fatalf("machines after reuse = %v", owners)
			}
			// Closing the old link again must not release the new link's ending.
			if _, err = env.svc.CloseLink(adminCtx(), old.Link.ID); err != nil {
				t.Fatal(err)
			}
			if link, ok := env.svc.activeLinkByCode(context.Background(), "lab-boxes"); !ok || link.ID != renewed.Link.ID {
				t.Fatalf("ending serves %q (active %v), want %s", link.ID, ok, renewed.Link.ID)
			}
		})
	}
}

// @covers AC-EXECUTORS-MACHINE-ENROLL-001.9
func TestConcurrentCreatesWithOneEnding(t *testing.T) {
	testConcurrentEndings(t, openSQLiteStore(t))
}

func TestPostgresConcurrentCreatesWithOneEnding(t *testing.T) {
	db := testutil.OpenIsolatedPostgres(t, testutil.PostgresDSNFromEnv(t))
	db.SetMaxOpenConns(8)
	store, err := NewStore(db, testMasterKey)
	if err != nil {
		t.Fatal(err)
	}
	testConcurrentEndings(t, store)
}

// Different requests race for one ending. The ending belongs to an expired
// link after the first round, so the race also covers its release.
func testConcurrentEndings(t *testing.T, store *Store) {
	env := newTestEnv(t, store)
	const rounds, callers = 20, 8
	for round := range rounds {
		errs := make([]error, callers)
		start := make(chan struct{})
		var wg sync.WaitGroup
		for i := range callers {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-start
				_, errs[i] = createWithEnding(env, "lab-boxes")
			}()
		}
		close(start)
		wg.Wait()
		created := 0
		for i, err := range errs {
			switch {
			case err == nil:
				created++
			case !errors.Is(err, ErrCodeInUse):
				t.Fatalf("round %d create %d = %v, want ErrCodeInUse", round, i, err)
			}
		}
		if created != 1 {
			t.Fatalf("round %d created %d links, want 1", round, created)
		}
		env.clock.Advance(2 * time.Hour)
	}
	if got := linkCount(t, env); got != rounds {
		t.Fatalf("%d links, want %d", got, rounds)
	}
}
