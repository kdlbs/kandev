package remotemachines

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/auth/authn"
)

const secretPath = "/api/v1/remote-machines/links/%s/secret"

// @covers AC-EXECUTORS-MACHINE-ENROLL-001.7 AC-EXECUTORS-MACHINE-ENROLL-005.1
func TestClaimAcceptsTypedWordSecret(t *testing.T) {
	env := newTestEnv(t, openSQLiteStore(t))
	link := mustCreateLink(t, env)
	for name, typed := range map[string]string{
		"mixed case":    strings.ToUpper(link.Secret[:4]) + link.Secret[4:],
		"spaces":        strings.ReplaceAll(link.Secret, "-", "  "),
		"no separators": strings.ReplaceAll(link.Secret, "-", ""),
	} {
		claim, _ := newClaim(t, link)
		claim.Secret = typed
		if _, err := env.svc.Claim(context.Background(), testSource, claim); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	claim, _ := newClaim(t, link)
	claim.Secret = link.Secret[:strings.LastIndex(link.Secret, "-")] + "-zzz"
	if _, err := env.svc.Claim(context.Background(), testSource, claim); !errors.Is(err, ErrClaimRejected) {
		t.Fatalf("one wrong word = %v, want ErrClaimRejected", err)
	}
	if got := machineCount(t, env); got != 3 {
		t.Fatalf("%d machines, want 3", got)
	}
}

// @covers AC-EXECUTORS-MACHINE-ENROLL-001.2 AC-EXECUTORS-MACHINE-ENROLL-005.3
func TestShowSecretAccess(t *testing.T) {
	env := newTestEnv(t, openSQLiteStore(t))
	active, closed, expired := mustCreateLink(t, env), mustCreateLink(t, env), mustCreateLink(t, env)
	if _, err := env.svc.CloseLink(adminCtx(), closed.Link.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := env.store.db.Exec(`UPDATE remote_machine_links SET expires_at=? WHERE id=?`, env.clock.Now().Add(-time.Second).UnixMilli(), expired.Link.ID); err != nil {
		t.Fatal(err)
	}
	admin := &authn.Identity{UserID: "u-1", Role: authn.RoleAdmin}
	cases := []struct {
		name, link string
		identity   *authn.Identity
		code       int
		body       string
	}{
		{"active", active.Link.ID, admin, http.StatusOK, fmt.Sprintf(`{"secret":%q}`, active.Secret)},
		{"closed", closed.Link.ID, admin, http.StatusConflict, `"state":"closed"`},
		{"expired", expired.Link.ID, admin, http.StatusConflict, `"state":"expired"`},
		{"member", active.Link.ID, &authn.Identity{UserID: "u-2", Role: authn.RoleMember}, http.StatusForbidden, ""},
		{"other organization", active.Link.ID, &authn.Identity{UserID: "u-9", OrgID: "org-2", Role: authn.RoleAdmin}, http.StatusNotFound, ""},
		{"missing", "missing", admin, http.StatusNotFound, ""},
	}
	for _, tc := range cases {
		rec := doJSON(t, routerAs(env, tc.identity), http.MethodGet, fmt.Sprintf(secretPath, tc.link), nil)
		if rec.Code != tc.code || !strings.Contains(rec.Body.String(), tc.body) {
			t.Errorf("%s = %d %s, want %d %s", tc.name, rec.Code, rec.Body, tc.code, tc.body)
		}
		if got := rec.Header().Get("Cache-Control"); rec.Code == http.StatusOK && got != "no-store" {
			t.Errorf("%s Cache-Control = %q, want no-store", tc.name, got)
		}
	}
	retry := validCreate()
	created, err := env.svc.CreateLink(adminCtx(), retry)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = env.svc.CloseLink(adminCtx(), created.Link.ID); err != nil {
		t.Fatal(err)
	}
	if again, err := env.svc.CreateLink(adminCtx(), retry); err != nil || again.Link.ID != created.Link.ID || again.Secret != "" {
		t.Fatalf("retry after close = %+v, %v; want the closed link without a secret", again, err)
	}
}

// @covers AC-EXECUTORS-MACHINE-ENROLL-005.3
func TestSecretIsSealedAtRest(t *testing.T) {
	store := openSQLiteStore(t)
	env := newTestEnv(t, store)
	link := mustCreateLink(t, env)
	readRow := func() map[string]any {
		row := map[string]any{}
		if err := store.db.QueryRowx(`SELECT * FROM remote_machine_links WHERE id=?`, link.Link.ID).MapScan(row); err != nil {
			t.Fatal(err)
		}
		return row
	}
	row := readRow()
	encoded, _ := json.Marshal(row)
	if strings.Contains(string(encoded), link.Secret) || row["secret_sealed"] == "" || row["secret_sealed"] == nil {
		t.Fatalf("stored link does not seal its secret: %s", encoded)
	}
	for column := range row {
		if strings.Contains(column, "sha") || strings.Contains(column, "digest") {
			t.Fatalf("column %s keeps a searchable digest", column)
		}
	}

	otherStore, err := NewStore(store.db, make([]byte, 32))
	if err != nil {
		t.Fatal(err)
	}
	other := newTestEnv(t, otherStore)
	router := routerAs(other, &authn.Identity{Synthetic: true, Role: authn.RoleAdmin})
	rec := doJSON(t, router, http.MethodGet, fmt.Sprintf(secretPath, link.Link.ID), nil)
	if rec.Code != http.StatusInternalServerError || !strings.Contains(rec.Body.String(), "remote_machines_secret_unavailable") {
		t.Fatalf("read with another key = %d %s", rec.Code, rec.Body)
	}
	for range maxRejectsPerAddress + 1 {
		claim, _ := newClaim(t, link)
		if _, err = other.svc.Claim(context.Background(), testSource, claim); !errors.Is(err, ErrSecretUnavailable) {
			t.Fatalf("claim with another key = %v, want ErrSecretUnavailable", err)
		}
	}
	if got := machineCount(t, other); got != 0 {
		t.Fatalf("claim with another key left %d machines", got)
	}

	if _, err = env.svc.CloseLink(adminCtx(), link.Link.ID); err != nil {
		t.Fatal(err)
	}
	if sealed := readRow()["secret_sealed"]; sealed != "" {
		t.Fatalf("closed link still stores a sealed secret: %v", sealed)
	}
}
