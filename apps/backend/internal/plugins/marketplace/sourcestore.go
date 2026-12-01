package marketplace

import (
	"database/sql"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/db"
)

// officialSourceID is the stable primary key of the built-in kandev source,
// so EnsureBuiltin is idempotent across restarts and can keep the row's URL in
// sync with the OfficialSourceURL constant without ever duplicating it.
const officialSourceID = "official"

// ErrSourceNotFound is returned by Get/Update/Delete for an unknown id.
var ErrSourceNotFound = errors.New("marketplace source not found")

// ErrBuiltinImmutable is returned when an operator tries to delete the
// built-in official source (it may be disabled, but never removed).
var ErrBuiltinImmutable = errors.New("the built-in source cannot be deleted")

// ErrDuplicateSource is returned by Add when a source with the same URL is
// already configured (maps to 409, not a leaked raw SQL constraint error).
var ErrDuplicateSource = errors.New("a source with this url already exists")

// ErrSourceRevision means the source changed after it was reviewed.
var ErrSourceRevision = errors.New("marketplace source revision changed or was not confirmed")

// SourceStore persists configured marketplace sources in the
// plugin_marketplace_source table.
type SourceStore struct {
	db              *sqlx.DB
	ro              *sqlx.DB
	mutations       sync.RWMutex
	requireApproval bool
}

// NewSourceStore creates a SourceStore and initializes its schema.
func NewSourceStore(pool *db.Pool) (*SourceStore, error) {
	s := &SourceStore{db: pool.Writer(), ro: pool.Reader()}
	if err := s.initSchema(); err != nil {
		return nil, fmt.Errorf("marketplace source schema init: %w", err)
	}
	return s, nil
}

// RequireRevisionApproval must be called before the store is exposed. Source
// configuration and source admission are distinct in operator-only mode.
func (s *SourceStore) RequireRevisionApproval() {
	s.requireApproval = true
}

func (s *SourceStore) initSchema() error {
	_, err := s.db.Exec(`
		CREATE TABLE IF NOT EXISTS plugin_marketplace_source (
			id TEXT PRIMARY KEY,
			name TEXT NOT NULL,
			url TEXT NOT NULL UNIQUE,
			enabled INTEGER NOT NULL DEFAULT 1,
			builtin INTEGER NOT NULL DEFAULT 0,
			created_at TEXT NOT NULL,
			revision TEXT NOT NULL DEFAULT '',
			approved_revision TEXT NOT NULL DEFAULT ''
		);
	`)
	if err != nil {
		return err
	}
	for _, column := range []string{"revision", "approved_revision"} {
		if err := s.ensureRevisionColumn(column); err != nil {
			return err
		}
	}
	_, err = s.db.Exec(s.db.Rebind(`UPDATE plugin_marketplace_source SET revision = ? WHERE revision = ''`), uuid.NewString())
	return err
}

func (s *SourceStore) ensureRevisionColumn(column string) error {
	exists, err := db.ColumnExists(s.db, "plugin_marketplace_source", column)
	if err != nil || exists {
		return err
	}
	_, err = s.db.Exec(`ALTER TABLE plugin_marketplace_source ADD COLUMN ` + column + ` TEXT NOT NULL DEFAULT ''`)
	return err
}

// EnsureBuiltin upserts the official source row. It keeps name/url/builtin in
// sync with the passed values (so changing the constant re-points the builtin
// on next boot) but never touches `enabled`, so an operator who disabled the
// official source keeps it disabled across restarts.
func (s *SourceStore) EnsureBuiltin(name, url string) error {
	s.mutations.Lock()
	defer s.mutations.Unlock()
	now := time.Now().UTC().Format(time.RFC3339)
	_, err := s.db.Exec(s.db.Rebind(`
		INSERT INTO plugin_marketplace_source (id, name, url, enabled, builtin, created_at, revision)
		VALUES (?, ?, ?, 1, 1, ?, ?)
		ON CONFLICT(id) DO UPDATE SET name = excluded.name, url = excluded.url, builtin = 1,
			revision = CASE WHEN plugin_marketplace_source.url <> excluded.url THEN excluded.revision ELSE plugin_marketplace_source.revision END
	`), officialSourceID, name, url, now, uuid.NewString())
	return err
}

// List returns every configured source, built-in first, then by creation time.
func (s *SourceStore) List() ([]SourceRecord, error) {
	rows, err := s.ro.Query(`
		SELECT id, name, url, enabled, builtin, created_at, revision, approved_revision
		FROM plugin_marketplace_source
		ORDER BY builtin DESC, created_at ASC
	`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var out []SourceRecord
	for rows.Next() {
		rec, err := scanSource(rows)
		if err != nil {
			return nil, err
		}
		s.projectApproval(&rec)
		out = append(out, rec)
	}
	return out, rows.Err()
}

// Get returns one source by id, or ErrSourceNotFound.
func (s *SourceStore) Get(id string) (*SourceRecord, error) {
	rec, err := s.configuredSource(id)
	if err != nil {
		return nil, err
	}
	s.projectApproval(rec)
	return rec, nil
}

func (s *SourceStore) configuredSource(id string) (*SourceRecord, error) {
	row := s.ro.QueryRow(s.ro.Rebind(`
		SELECT id, name, url, enabled, builtin, created_at, revision, approved_revision
		FROM plugin_marketplace_source WHERE id = ?
	`), id)
	rec, err := scanSource(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrSourceNotFound
	}
	if err != nil {
		return nil, err
	}
	return &rec, nil
}

func (s *SourceStore) projectApproval(rec *SourceRecord) {
	if s.requireApproval && rec.approvedRevision != rec.Revision {
		rec.ApprovalRequired = true
		rec.Enabled = false
	}
}

// Add inserts a new operator-configured (non-builtin) source. url must be a
// non-empty http(s) URL; a duplicate url returns an error.
func (s *SourceStore) Add(name, url string) (*SourceRecord, error) {
	s.mutations.Lock()
	defer s.mutations.Unlock()
	name, url = strings.TrimSpace(name), strings.TrimSpace(url)
	if err := validateSourceURL(url); err != nil {
		return nil, err
	}
	if name == "" {
		name = url
	}
	if s.urlExists(url) {
		return nil, ErrDuplicateSource
	}
	id := uuid.New().String()
	revision := uuid.NewString()
	now := time.Now().UTC()
	var approved string
	if s.requireApproval {
		approved = revision
	}
	_, err := s.db.Exec(s.db.Rebind(`
		INSERT INTO plugin_marketplace_source (id, name, url, enabled, builtin, created_at, revision, approved_revision)
		VALUES (?, ?, ?, 1, 0, ?, ?, ?)
	`), id, name, url, now.Format(time.RFC3339), revision, approved)
	if err != nil {
		// A concurrent insert may have won the UNIQUE(url) race; report that as
		// a duplicate rather than leaking the raw driver constraint message.
		if s.urlExists(url) {
			return nil, ErrDuplicateSource
		}
		return nil, errors.New("failed to add marketplace source")
	}
	return &SourceRecord{ID: id, Name: name, URL: url, Enabled: true, CreatedAt: now, Revision: revision, approvedRevision: approved}, nil
}

// urlExists reports whether a source with the given URL is already stored.
func (s *SourceStore) urlExists(url string) bool {
	var one int
	err := s.ro.QueryRow(s.ro.Rebind(`
		SELECT 1 FROM plugin_marketplace_source WHERE url = ?
	`), url).Scan(&one)
	return err == nil
}

// Update changes a source's name and/or enabled flag. nil fields are left
// unchanged. The url and builtin flag are immutable.
func (s *SourceStore) Update(id string, name *string, enabled *bool, expectedRevision string) (*SourceRecord, error) {
	s.mutations.Lock()
	defer s.mutations.Unlock()
	rec, err := s.configuredSource(id)
	if err != nil {
		return nil, err
	}
	if s.requireApproval && enabled != nil && *enabled && expectedRevision != rec.Revision {
		return nil, ErrSourceRevision
	}
	if name != nil && strings.TrimSpace(*name) != "" {
		rec.Name = strings.TrimSpace(*name)
	}
	if enabled != nil {
		rec.Enabled = *enabled
		rec.Revision = uuid.NewString()
		rec.approvedRevision = ""
		if rec.Enabled && s.requireApproval {
			rec.approvedRevision = rec.Revision
		}
	}
	if _, err := s.db.Exec(s.db.Rebind(`
		UPDATE plugin_marketplace_source SET name = ?, enabled = ?, revision = ?, approved_revision = ? WHERE id = ?
	`), rec.Name, boolToInt(rec.Enabled), rec.Revision, rec.approvedRevision, id); err != nil {
		return nil, err
	}
	s.projectApproval(rec)
	return rec, nil
}

// Delete removes a non-builtin source. Deleting the built-in source returns
// ErrBuiltinImmutable.
func (s *SourceStore) Delete(id string) error {
	s.mutations.Lock()
	defer s.mutations.Unlock()
	rec, err := s.Get(id)
	if err != nil {
		return err
	}
	if rec.Builtin {
		return ErrBuiltinImmutable
	}
	_, err = s.db.Exec(s.db.Rebind(`DELETE FROM plugin_marketplace_source WHERE id = ?`), id)
	return err
}

func (s *SourceStore) lockActiveRevision(id, revision string) (func(), error) {
	s.mutations.RLock()
	rec, err := s.Get(id)
	if err != nil || revision == "" || !rec.Enabled || rec.Revision != revision {
		s.mutations.RUnlock()
		return nil, errors.New("marketplace source revision is no longer active")
	}
	return s.mutations.RUnlock, nil
}

// rowScanner is satisfied by both *sql.Row and *sql.Rows.
type rowScanner interface {
	Scan(dest ...any) error
}

func scanSource(sc rowScanner) (SourceRecord, error) {
	var (
		rec              SourceRecord
		enabled, builtin int
		createdAt        string
	)
	if err := sc.Scan(&rec.ID, &rec.Name, &rec.URL, &enabled, &builtin, &createdAt, &rec.Revision, &rec.approvedRevision); err != nil {
		return SourceRecord{}, err
	}
	rec.Enabled = enabled != 0
	rec.Builtin = builtin != 0
	if t, err := time.Parse(time.RFC3339, createdAt); err == nil {
		rec.CreatedAt = t
	}
	return rec, nil
}

func validateSourceURL(raw string) error {
	if raw == "" {
		return errors.New("source url is required")
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return errors.New("source url must be an http(s) URL")
	}
	// A remote plain-http source can be MITM'd to inject catalog entries
	// (including a package_url pointing at a trojanized tarball), so require
	// https for non-loopback hosts. Loopback http is allowed for local dev/e2e
	// fixtures.
	if u.Scheme == "http" && !isLoopbackHost(u.Hostname()) {
		return errors.New("remote source urls must use https")
	}
	return nil
}

func isLoopbackHost(host string) bool {
	if host == "localhost" {
		return true
	}
	if ip := net.ParseIP(host); ip != nil {
		return ip.IsLoopback()
	}
	return false
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
