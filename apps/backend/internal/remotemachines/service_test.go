package remotemachines

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/db"
	"github.com/kandev/kandev/internal/remotemachines/wire"
)

const testWorkspace = "ws-1"

type fakeClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *fakeClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

type recordingPublisher struct {
	mu       sync.Mutex
	subjects []string
}

func (p *recordingPublisher) publish(_ context.Context, subject string, _ any) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.subjects = append(p.subjects, subject)
}

func (p *recordingPublisher) count() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.subjects)
}

func openSQLiteStore(t *testing.T) *Store {
	t.Helper()
	conn, err := db.OpenSQLite(filepath.Join(t.TempDir(), "machines.db"))
	if err != nil {
		t.Fatal(err)
	}
	sqlDB := sqlx.NewDb(conn, "sqlite3")
	t.Cleanup(func() { _ = sqlDB.Close() })
	store, err := NewStore(sqlDB)
	if err != nil {
		t.Fatal(err)
	}
	return store
}

type testEnv struct {
	svc   *Service
	store *Store
	clock *fakeClock
	pub   *recordingPublisher
}

func newTestEnv(t *testing.T, store *Store) testEnv {
	t.Helper()
	clock := &fakeClock{now: time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)}
	pub := &recordingPublisher{}
	workspaces := func(_ context.Context, id string) (string, error) {
		switch id {
		case testWorkspace:
			return "", nil
		case "ws-other-org":
			return "org-2", nil
		}
		return "", ErrNotFound
	}
	svc := NewService(store, workspaces, nil)
	svc.now = clock.Now
	svc.publish = func(ctx context.Context, subject string, data any) {
		pub.publish(ctx, subject, data)
		svc.dispatchLocal(ctx, subject, data)
	}
	return testEnv{svc: svc, store: store, clock: clock, pub: pub}
}

func adminCtx() context.Context {
	return authn.WithIdentity(context.Background(), authn.Identity{Synthetic: true, Role: authn.RoleAdmin})
}

func memberCtx() context.Context {
	return authn.WithIdentity(context.Background(), authn.Identity{UserID: "u-2", Role: authn.RoleMember})
}

func validCreate() CreateLinkRequest {
	return CreateLinkRequest{
		RequestID: uuid.NewString(), WorkspaceID: testWorkspace, Label: "Lab boxes",
		ExpiresInSeconds: 3600, Address: "https://kandev.example.com/",
	}
}

func mustCreateLink(t *testing.T, env testEnv) CreatedLink {
	t.Helper()
	created, err := env.svc.CreateLink(adminCtx(), validCreate())
	if err != nil {
		t.Fatal(err)
	}
	return created
}

// seedMachine inserts a pending machine directly, standing in for a claim.
func seedMachine(t *testing.T, env testEnv, linkID string) string {
	t.Helper()
	public, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	row := machineRow{
		ID: uuid.NewString(), LinkID: linkID, ClaimID: uuid.NewString(),
		PublicKey: wire.EncodePublicKey(public), Fingerprint: wire.Fingerprint(public),
		Hostname: "build-01", OS: "linux", Arch: "arm64", LocalUser: "alice",
		ProjectDir: "/home/alice/app", HelperVersion: "test", Status: StatusPending,
		CreatedAt: env.clock.Now().UnixMilli(),
	}
	if err := env.store.withTx(context.Background(), func(tx *sqlx.Tx) error { return insertMachine(context.Background(), tx, row) }); err != nil {
		t.Fatal(err)
	}
	return row.ID
}

func machineState(t *testing.T, env testEnv, id string) string {
	t.Helper()
	overview, err := env.svc.List(adminCtx())
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range overview.Machines {
		if m.ID == id {
			return m.State
		}
	}
	return "missing"
}

// @covers AC-EXECUTORS-MACHINE-ENROLL-001.1 AC-EXECUTORS-MACHINE-ENROLL-001.2
func TestCreateLinkReturnsSecretOnce(t *testing.T) {
	env := newTestEnv(t, openSQLiteStore(t))
	req := validCreate()
	created, err := env.svc.CreateLink(adminCtx(), req)
	if err != nil {
		t.Fatal(err)
	}
	if created.Secret == "" || len(created.Link.Code) != 6 {
		t.Fatalf("missing secret or code: %+v", created)
	}
	want := "curl -fsS https://kandev.example.com/m/" + created.Link.Code + " | sh"
	if created.Command != want || strings.Contains(created.Command, created.Secret) {
		t.Fatalf("command = %q, want %q", created.Command, want)
	}
	if created.Link.PairingURL != "https://kandev.example.com" || created.Link.ControlURL != created.Link.PairingURL {
		t.Fatalf("unexpected addresses: %+v", created.Link)
	}
	retry, err := env.svc.CreateLink(adminCtx(), req)
	if err != nil {
		t.Fatal(err)
	}
	if retry.Link.ID != created.Link.ID || retry.Secret != "" {
		t.Fatalf("retry must return the same link without its secret: %+v", retry)
	}
	overview, err := env.svc.List(adminCtx())
	if err != nil {
		t.Fatal(err)
	}
	encoded, _ := json.Marshal(overview)
	if strings.Contains(string(encoded), created.Secret) || strings.Contains(string(encoded), secretDigest(created.Secret)) {
		t.Fatal("list response leaks the secret or its digest")
	}
}

func TestCreateLinkValidation(t *testing.T) {
	env := newTestEnv(t, openSQLiteStore(t))
	cases := map[string]func(*CreateLinkRequest){
		"short expiry":      func(r *CreateLinkRequest) { r.ExpiresInSeconds = 60 },
		"long expiry":       func(r *CreateLinkRequest) { r.ExpiresInSeconds = 8 * 24 * 3600 },
		"empty label":       func(r *CreateLinkRequest) { r.Label = "  " },
		"long label":        func(r *CreateLinkRequest) { r.Label = strings.Repeat("x", 81) },
		"public http":       func(r *CreateLinkRequest) { r.Address = "http://kandev.example.com" },
		"bad request id":    func(r *CreateLinkRequest) { r.RequestID = "nope" },
		"unknown workspace": func(r *CreateLinkRequest) { r.WorkspaceID = "missing" },
		"other org":         func(r *CreateLinkRequest) { r.WorkspaceID = "ws-other-org" },
	}
	for name, mutate := range cases {
		req := validCreate()
		mutate(&req)
		if _, err := env.svc.CreateLink(adminCtx(), req); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
}

// @covers AC-EXECUTORS-MACHINE-ENROLL-004.1
func TestServiceRequiresOrgConfigManage(t *testing.T) {
	env := newTestEnv(t, openSQLiteStore(t))
	if _, err := env.svc.CreateLink(memberCtx(), validCreate()); !errors.Is(err, ErrForbidden) {
		t.Fatalf("member create = %v, want ErrForbidden", err)
	}
	if _, err := env.svc.List(context.Background()); !errors.Is(err, ErrForbidden) {
		t.Fatalf("anonymous list = %v, want ErrForbidden", err)
	}
}

// @covers AC-EXECUTORS-MACHINE-ENROLL-001.6
func TestListLinksProjection(t *testing.T) {
	env := newTestEnv(t, openSQLiteStore(t))
	active := mustCreateLink(t, env)
	closed := mustCreateLink(t, env)
	seedMachine(t, env, active.Link.ID)
	seedMachine(t, env, active.Link.ID)
	if _, err := env.svc.CloseLink(adminCtx(), closed.Link.ID); err != nil {
		t.Fatal(err)
	}
	overview, err := env.svc.List(adminCtx())
	if err != nil {
		t.Fatal(err)
	}
	states := map[string]Link{}
	for _, l := range overview.Links {
		states[l.ID] = l
	}
	if got := states[active.Link.ID]; got.State != LinkActive || got.MachineCount != 2 || got.WorkspaceID != testWorkspace {
		t.Fatalf("active link projection = %+v", got)
	}
	if got := states[closed.Link.ID]; got.State != LinkClosed || got.ClosedAt == nil {
		t.Fatalf("closed link projection = %+v", got)
	}
	env.clock.Advance(2 * time.Hour)
	overview, _ = env.svc.List(adminCtx())
	for _, l := range overview.Links {
		if l.ID == active.Link.ID && l.State != LinkExpired {
			t.Fatalf("expired link state = %q", l.State)
		}
	}
}

// @covers AC-EXECUTORS-MACHINE-ENROLL-004.2
func TestDecisionsAffectOneMachine(t *testing.T) {
	env := newTestEnv(t, openSQLiteStore(t))
	link := mustCreateLink(t, env)
	first, second := seedMachine(t, env, link.Link.ID), seedMachine(t, env, link.Link.ID)
	if _, err := env.svc.Decide(adminCtx(), second, ActionApprove); err != nil {
		t.Fatal(err)
	}
	if got := machineState(t, env, first); got != StatusPending {
		t.Fatalf("first machine = %q, want pending", got)
	}
	if got := machineState(t, env, second); got != StateDisconnected {
		t.Fatalf("approved machine without a connection = %q, want disconnected", got)
	}
	if _, err := env.svc.Decide(adminCtx(), first, ActionDeny); err != nil {
		t.Fatal(err)
	}
	var conflict *StateConflict
	if _, err := env.svc.Decide(adminCtx(), first, ActionApprove); !errors.As(err, &conflict) || conflict.State != StatusDenied {
		t.Fatalf("approve denied = %v, want conflict(denied)", err)
	}
	if _, err := env.svc.Decide(adminCtx(), second, ActionRevoke); err != nil {
		t.Fatal(err)
	}
	if got := machineState(t, env, second); got != StatusRevoked {
		t.Fatalf("revoked machine = %q", got)
	}
}

// @covers AC-EXECUTORS-MACHINE-ENROLL-004.3 AC-EXECUTORS-MACHINE-ENROLL-004.4
func TestCloseLinkExpiresPendingOnly(t *testing.T) {
	env := newTestEnv(t, openSQLiteStore(t))
	link := mustCreateLink(t, env)
	pending, approved := seedMachine(t, env, link.Link.ID), seedMachine(t, env, link.Link.ID)
	if _, err := env.svc.Decide(adminCtx(), approved, ActionApprove); err != nil {
		t.Fatal(err)
	}
	if _, err := env.svc.CloseLink(adminCtx(), link.Link.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := env.svc.CloseLink(adminCtx(), link.Link.ID); err != nil {
		t.Fatalf("closing twice must be harmless: %v", err)
	}
	var conflict *StateConflict
	if _, err := env.svc.Decide(adminCtx(), pending, ActionApprove); !errors.As(err, &conflict) || conflict.State != StatusExpired {
		t.Fatalf("approve after close = %v, want conflict(expired)", err)
	}
	if got := machineState(t, env, approved); got != StateDisconnected {
		t.Fatalf("approved machine after close = %q", got)
	}
}

// @covers AC-EXECUTORS-MACHINE-ENROLL-004.3
func TestApproveAfterExpiryIsRejected(t *testing.T) {
	env := newTestEnv(t, openSQLiteStore(t))
	link := mustCreateLink(t, env)
	id := seedMachine(t, env, link.Link.ID)
	env.clock.Advance(time.Hour)
	if got := machineState(t, env, id); got != StatusExpired {
		t.Fatalf("pending machine on expired link = %q", got)
	}
	var conflict *StateConflict
	if _, err := env.svc.Decide(adminCtx(), id, ActionApprove); !errors.As(err, &conflict) || conflict.State != StatusExpired {
		t.Fatalf("approve after expiry = %v", err)
	}
}

// @covers AC-EXECUTORS-MACHINE-ENROLL-004.6
func TestDismissOnlyTerminalMachines(t *testing.T) {
	env := newTestEnv(t, openSQLiteStore(t))
	link := mustCreateLink(t, env)
	pending, denied := seedMachine(t, env, link.Link.ID), seedMachine(t, env, link.Link.ID)
	if _, err := env.svc.Decide(adminCtx(), denied, ActionDeny); err != nil {
		t.Fatal(err)
	}
	var conflict *StateConflict
	if err := env.svc.Dismiss(adminCtx(), pending); !errors.As(err, &conflict) {
		t.Fatalf("dismiss pending = %v, want conflict", err)
	}
	if err := env.svc.Dismiss(adminCtx(), denied); err != nil {
		t.Fatal(err)
	}
	if got := machineState(t, env, denied); got != "missing" {
		t.Fatalf("dismissed machine still listed as %q", got)
	}
}

func TestOrgIsolation(t *testing.T) {
	env := newTestEnv(t, openSQLiteStore(t))
	link := mustCreateLink(t, env)
	id := seedMachine(t, env, link.Link.ID)
	other := authn.WithIdentity(context.Background(), authn.Identity{UserID: "u-9", OrgID: "org-2", Role: authn.RoleAdmin})
	overview, err := env.svc.List(other)
	if err != nil {
		t.Fatal(err)
	}
	if len(overview.Links) != 0 || len(overview.Machines) != 0 {
		t.Fatalf("other org sees %+v", overview)
	}
	if _, err := env.svc.Decide(other, id, ActionApprove); !errors.Is(err, ErrNotFound) {
		t.Fatalf("other org approve = %v, want ErrNotFound", err)
	}
	if _, err := env.svc.CloseLink(other, link.Link.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("other org close = %v, want ErrNotFound", err)
	}
}

func TestDecisionsPublishChanges(t *testing.T) {
	env := newTestEnv(t, openSQLiteStore(t))
	link := mustCreateLink(t, env)
	id := seedMachine(t, env, link.Link.ID)
	before := env.pub.count()
	if _, err := env.svc.Decide(adminCtx(), id, ActionApprove); err != nil {
		t.Fatal(err)
	}
	if env.pub.count() <= before {
		t.Fatal("approval published no change")
	}
}
