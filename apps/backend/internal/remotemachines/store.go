package remotemachines

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/jmoiron/sqlx"
)

// Store owns the remote machine tables. Times are Unix milliseconds and zero
// means unset, which keeps the schema identical on SQLite and PostgreSQL.
type Store struct{ db *sqlx.DB }

// RequiredTables lists the tables the required-store descriptor checks.
var RequiredTables = []string{"remote_machine_links", "remote_machines"}

// NewStore creates the schema on the shared database. The backend owns the pool.
func NewStore(db *sqlx.DB) (*Store, error) {
	schema := []string{
		`CREATE TABLE IF NOT EXISTS remote_machine_links (
			id TEXT PRIMARY KEY,
			org_id TEXT NOT NULL,
			code TEXT NOT NULL UNIQUE,
			workspace_id TEXT NOT NULL,
			label TEXT NOT NULL,
			secret_sha256 TEXT NOT NULL,
			pairing_url TEXT NOT NULL,
			control_url TEXT NOT NULL,
			expires_at BIGINT NOT NULL,
			closed_at BIGINT NOT NULL DEFAULT 0,
			revision BIGINT NOT NULL DEFAULT 0,
			created_by TEXT NOT NULL,
			request_id TEXT NOT NULL,
			created_at BIGINT NOT NULL,
			UNIQUE (created_by, request_id))`,
		`CREATE TABLE IF NOT EXISTS remote_machines (
			id TEXT PRIMARY KEY,
			link_id TEXT NOT NULL,
			claim_id TEXT NOT NULL UNIQUE,
			public_key TEXT NOT NULL UNIQUE,
			fingerprint TEXT NOT NULL,
			hostname TEXT NOT NULL,
			os TEXT NOT NULL,
			arch TEXT NOT NULL,
			local_user TEXT NOT NULL,
			project_dir TEXT NOT NULL,
			helper_version TEXT NOT NULL,
			status TEXT NOT NULL,
			connected INTEGER NOT NULL DEFAULT 0,
			last_seen_at BIGINT NOT NULL DEFAULT 0,
			decided_by TEXT NOT NULL DEFAULT '',
			decided_at BIGINT NOT NULL DEFAULT 0,
			revoked_at BIGINT NOT NULL DEFAULT 0,
			ended_at BIGINT NOT NULL DEFAULT 0,
			dismissed_at BIGINT NOT NULL DEFAULT 0,
			session_id TEXT NOT NULL DEFAULT '',
			created_at BIGINT NOT NULL)`,
		`CREATE INDEX IF NOT EXISTS idx_remote_machines_link ON remote_machines(link_id)`,
	}
	for _, q := range schema {
		if _, err := db.Exec(q); err != nil {
			return nil, err
		}
	}
	return &Store{db: db}, nil
}

func (s *Store) withTx(ctx context.Context, fn func(*sqlx.Tx) error) error {
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err = fn(tx); err != nil {
		return err
	}
	return tx.Commit()
}

type linkRow struct {
	ID           string `db:"id"`
	OrgID        string `db:"org_id"`
	Code         string `db:"code"`
	WorkspaceID  string `db:"workspace_id"`
	Label        string `db:"label"`
	SecretSHA256 string `db:"secret_sha256"`
	PairingURL   string `db:"pairing_url"`
	ControlURL   string `db:"control_url"`
	ExpiresAt    int64  `db:"expires_at"`
	ClosedAt     int64  `db:"closed_at"`
	CreatedBy    string `db:"created_by"`
	RequestID    string `db:"request_id"`
	CreatedAt    int64  `db:"created_at"`
}

const linkColumns = `id, org_id, code, workspace_id, label, secret_sha256, pairing_url, control_url, expires_at, closed_at, created_by, request_id, created_at`

func (r linkRow) active(now time.Time) bool {
	return r.ClosedAt == 0 && now.UnixMilli() < r.ExpiresAt
}

func (r linkRow) project(now time.Time, machines int) Link {
	expires := fromMillis(r.ExpiresAt)
	closed := optionalMillis(r.ClosedAt)
	return Link{
		ID: r.ID, Code: r.Code, WorkspaceID: r.WorkspaceID, Label: r.Label,
		PairingURL: r.PairingURL, ControlURL: r.ControlURL, ExpiresAt: expires, ClosedAt: closed,
		State: linkState(expires, closed, now), MachineCount: machines, CreatedAt: fromMillis(r.CreatedAt),
	}
}

type machineRow struct {
	ID            string `db:"id"`
	LinkID        string `db:"link_id"`
	ClaimID       string `db:"claim_id"`
	PublicKey     string `db:"public_key"`
	Fingerprint   string `db:"fingerprint"`
	Hostname      string `db:"hostname"`
	OS            string `db:"os"`
	Arch          string `db:"arch"`
	LocalUser     string `db:"local_user"`
	ProjectDir    string `db:"project_dir"`
	HelperVersion string `db:"helper_version"`
	Status        string `db:"status"`
	Connected     int    `db:"connected"`
	LastSeenAt    int64  `db:"last_seen_at"`
	DecidedAt     int64  `db:"decided_at"`
	DismissedAt   int64  `db:"dismissed_at"`
	CreatedAt     int64  `db:"created_at"`
}

const machineColumns = `m.id, m.link_id, m.claim_id, m.public_key, m.fingerprint, m.hostname, m.os, m.arch, m.local_user, m.project_dir, m.helper_version, m.status, m.connected, m.last_seen_at, m.decided_at, m.dismissed_at, m.created_at`

// machineWithLink joins the link facts a machine projection needs.
type machineWithLink struct {
	machineRow
	LinkLabel     string `db:"link_label"`
	WorkspaceID   string `db:"workspace_id"`
	LinkExpiresAt int64  `db:"link_expires_at"`
	LinkClosedAt  int64  `db:"link_closed_at"`
	OrgID         string `db:"org_id"`
}

const machineSelect = `SELECT ` + machineColumns + `, l.label AS link_label, l.workspace_id, l.expires_at AS link_expires_at, l.closed_at AS link_closed_at, l.org_id
	FROM remote_machines m JOIN remote_machine_links l ON l.id = m.link_id`

func (r machineWithLink) linkActive(now time.Time) bool {
	return r.LinkClosedAt == 0 && now.UnixMilli() < r.LinkExpiresAt
}

func (r machineWithLink) state(now time.Time) string {
	return projectState(r.Status, r.linkActive(now), r.Connected == 1, optionalMillis(r.LastSeenAt), now)
}

func (r machineWithLink) project(now time.Time) Machine {
	return Machine{
		ID: r.ID, LinkID: r.LinkID, LinkLabel: r.LinkLabel, WorkspaceID: r.WorkspaceID,
		Fingerprint: r.Fingerprint, Hostname: r.Hostname, OS: r.OS, Arch: r.Arch,
		LocalUser: r.LocalUser, ProjectDir: r.ProjectDir, State: r.state(now),
		CreatedAt: fromMillis(r.CreatedAt), DecidedAt: optionalMillis(r.DecidedAt), LastSeenAt: optionalMillis(r.LastSeenAt),
	}
}

// insertLinkIfAbsent reports false when the creator already used the request
// ID, including a racing retry that committed first.
func insertLinkIfAbsent(ctx context.Context, tx *sqlx.Tx, r linkRow) (bool, error) {
	res, err := tx.NamedExecContext(ctx, `INSERT INTO remote_machine_links (`+linkColumns+`)
		VALUES (:id, :org_id, :code, :workspace_id, :label, :secret_sha256, :pairing_url, :control_url, :expires_at, :closed_at, :created_by, :request_id, :created_at)
		ON CONFLICT (created_by, request_id) DO NOTHING`, r)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n == 1, err
}

func linkByRequest(ctx context.Context, tx *sqlx.Tx, createdBy, requestID string) (linkRow, bool, error) {
	var r linkRow
	err := tx.GetContext(ctx, &r, tx.Rebind(`SELECT `+linkColumns+` FROM remote_machine_links WHERE created_by=? AND request_id=?`), createdBy, requestID)
	return r, err == nil, ignoreNoRows(err)
}

func linkByID(ctx context.Context, tx *sqlx.Tx, orgID, id string) (linkRow, error) {
	var r linkRow
	err := tx.GetContext(ctx, &r, tx.Rebind(`SELECT `+linkColumns+` FROM remote_machine_links WHERE id=? AND org_id=?`), id, orgID)
	if errors.Is(err, sql.ErrNoRows) {
		return r, ErrNotFound
	}
	return r, err
}

func countMachines(ctx context.Context, tx *sqlx.Tx, linkID string) (int, error) {
	var n int
	err := tx.GetContext(ctx, &n, tx.Rebind(`SELECT COUNT(*) FROM remote_machines WHERE link_id=? AND dismissed_at=0`), linkID)
	return n, err
}

// lockActiveLink takes the link row lock that serializes claims, decisions,
// and closure, and only then reads the clock. It returns that time and
// whether the link is still open and unexpired at it.
func lockActiveLink(ctx context.Context, tx *sqlx.Tx, linkID string, clock func() time.Time) (time.Time, bool, error) {
	if err := lockLink(ctx, tx, linkID); err != nil {
		return time.Time{}, false, err
	}
	var link struct {
		ClosedAt  int64 `db:"closed_at"`
		ExpiresAt int64 `db:"expires_at"`
	}
	if err := tx.GetContext(ctx, &link, tx.Rebind(`SELECT closed_at, expires_at FROM remote_machine_links WHERE id=?`), linkID); err != nil {
		return time.Time{}, false, err
	}
	now := clock()
	return now, link.ClosedAt == 0 && now.UnixMilli() < link.ExpiresAt, nil
}

func lockLink(ctx context.Context, tx *sqlx.Tx, linkID string) error {
	_, err := tx.ExecContext(ctx, tx.Rebind(`UPDATE remote_machine_links SET revision=revision+1 WHERE id=?`), linkID)
	return err
}

func insertMachine(ctx context.Context, tx *sqlx.Tx, r machineRow) error {
	_, err := tx.NamedExecContext(ctx, `INSERT INTO remote_machines
		(id, link_id, claim_id, public_key, fingerprint, hostname, os, arch, local_user, project_dir, helper_version, status, created_at)
		VALUES (:id, :link_id, :claim_id, :public_key, :fingerprint, :hostname, :os, :arch, :local_user, :project_dir, :helper_version, :status, :created_at)`, r)
	return err
}

// queryer is satisfied by both *sqlx.DB and *sqlx.Tx.
type queryer interface {
	sqlx.QueryerContext
	Rebind(string) string
}

func machineByID(ctx context.Context, tx queryer, id string) (machineWithLink, error) {
	var r machineWithLink
	err := sqlx.GetContext(ctx, tx, &r, tx.Rebind(machineSelect+` WHERE m.id=?`), id)
	if errors.Is(err, sql.ErrNoRows) {
		return r, ErrNotFound
	}
	return r, err
}

// transition moves one machine between persisted statuses and reports whether
// the row was in the expected status.
func transition(ctx context.Context, tx *sqlx.Tx, id, from, to, column string, at int64, actor string) (bool, error) {
	q := `UPDATE remote_machines SET status=?, ` + column + `=?, decided_by=CASE WHEN ?<>'' THEN ? ELSE decided_by END WHERE id=? AND status=?`
	res, err := tx.ExecContext(ctx, tx.Rebind(q), to, at, actor, actor, id, from)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n == 1, err
}

func ignoreNoRows(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	return err
}

func fromMillis(ms int64) time.Time { return time.UnixMilli(ms).UTC() }

func optionalMillis(ms int64) *time.Time {
	if ms == 0 {
		return nil
	}
	t := fromMillis(ms)
	return &t
}
