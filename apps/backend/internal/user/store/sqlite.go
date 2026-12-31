package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"

	commonlogger "github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/db"
	"github.com/kandev/kandev/internal/db/dialect"
	"github.com/kandev/kandev/internal/user/models"
)

const (
	DefaultUserID        = "default-user"
	DefaultUserEmail     = "default@kandev.local"
	DefaultSidebarViewID = "view-all-tasks"

	defaultChangesPanelLayout = "tree"
	jsonNull                  = "null"
	sqliteSettingsJSONBase    = "CASE WHEN settings IS NULL OR settings = 'null' OR settings = '' THEN '{}' ELSE settings END"
	postgresSettingsJSONBase  = "(CASE WHEN settings IS NULL OR settings = 'null' OR settings = '' THEN '{}'::jsonb ELSE settings::jsonb END)"
)

type sqliteRepository struct {
	db              *sqlx.DB // writer
	ro              *sqlx.DB // reader
	ownsDB          bool
	recentUseLogger *commonlogger.Logger
}

var _ Repository = (*sqliteRepository)(nil)

// newSQLiteRepositoryWithDB builds a repository over caller-owned database
// handles (the writer/reader pair is not closed by the repository).
func newSQLiteRepositoryWithDB(writer, reader *sqlx.DB) (*sqliteRepository, error) {
	return newSQLiteRepository(writer, reader, false)
}

// newSQLiteRepository builds a repository, initializing the schema and the
// default user; when ownsDB is set the writer connection is closed on schema
// failure.
func newSQLiteRepository(writer, reader *sqlx.DB, ownsDB bool) (*sqliteRepository, error) {
	repo := &sqliteRepository{db: writer, ro: reader, ownsDB: ownsDB}
	if err := repo.initSchema(); err != nil {
		if ownsDB {
			if closeErr := writer.Close(); closeErr != nil {
				return nil, fmt.Errorf("failed to close database after schema error: %w", closeErr)
			}
		}
		return nil, fmt.Errorf("failed to initialize schema: %w", err)
	}
	return repo, nil
}

// initSchema creates the users table, applies idempotent migrations, and
// seeds the default user.
func (r *sqliteRepository) initSchema() error {
	schema := `
	CREATE TABLE IF NOT EXISTS users (
		id TEXT PRIMARY KEY,
		email TEXT NOT NULL,
		display_name TEXT NOT NULL DEFAULT '',
		role TEXT NOT NULL DEFAULT 'admin',
		org_id TEXT NOT NULL DEFAULT '',
		is_operator INTEGER NOT NULL DEFAULT 0,
		status TEXT NOT NULL DEFAULT 'active',
		settings TEXT NOT NULL DEFAULT '{}',
		settings_revision BIGINT NOT NULL DEFAULT 0,
		created_at TIMESTAMP NOT NULL,
		updated_at TIMESTAMP NOT NULL
	);
	CREATE TABLE IF NOT EXISTS user_agent_profile_recent_use (
		user_id TEXT NOT NULL,
		context TEXT NOT NULL,
		profile_ids TEXT NOT NULL DEFAULT '[]',
		revision BIGINT NOT NULL DEFAULT 0,
		updated_at TIMESTAMP NOT NULL,
		PRIMARY KEY (user_id, context),
		FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
	);
	CREATE TABLE IF NOT EXISTS user_repository_recent_use (
		user_id TEXT NOT NULL,
		workspace_id TEXT NOT NULL,
		repository_ids TEXT NOT NULL DEFAULT '[]',
		revision BIGINT NOT NULL DEFAULT 0,
		updated_at TIMESTAMP NOT NULL,
		PRIMARY KEY (user_id, workspace_id),
		FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
	);
	`
	if _, err := r.db.Exec(schema); err != nil {
		return err
	}
	if err := r.runMigrations(); err != nil {
		return err
	}

	return r.ensureDefaultUser()
}

// runMigrations evolves existing databases. CREATE TABLE IF NOT EXISTS is a
// no-op on a table that already exists, so every added column must also appear
// here as an idempotent ADD COLUMN (see apps/backend/CLAUDE.md, ADR 0027).
func (r *sqliteRepository) runMigrations() error {
	m := db.NewRequiredMigrateLogger(r.db, nil)
	m.Apply("users.display_name", "ALTER TABLE users ADD COLUMN display_name TEXT NOT NULL DEFAULT ''")
	// Default 'admin': the pre-auth singleton default-user becomes the admin
	// when authentication is enabled. Explicit CreateUser calls always set role.
	m.Apply("users.role", "ALTER TABLE users ADD COLUMN role TEXT NOT NULL DEFAULT 'admin'")
	m.Apply("users.status", "ALTER TABLE users ADD COLUMN status TEXT NOT NULL DEFAULT 'active'")
	m.Apply("users.settings_revision", "ALTER TABLE users ADD COLUMN settings_revision BIGINT NOT NULL DEFAULT 0")
	// Organizations. Empty means "not yet assigned"; the tenancy migration
	// puts every existing account into the default org on first boot with the
	// feature on. Email stays unique instance-wide rather than per-org, so an
	// address identifies one person and the login form needs no org picker.
	m.Apply("users.org_id", "ALTER TABLE users ADD COLUMN org_id TEXT NOT NULL DEFAULT ''")
	m.Apply("users.org_idx", "CREATE INDEX IF NOT EXISTS idx_users_org ON users(org_id)")
	// The instance operator tier. Granted to the first admin by the tenancy
	// migration so an upgraded instance is never left with nobody able to
	// manage organizations.
	m.Apply("users.is_operator", "ALTER TABLE users ADD COLUMN is_operator INTEGER NOT NULL DEFAULT 0")
	// Safe pre-auth: the table only ever held the single default-user row.
	m.Apply("users.email_unique", "CREATE UNIQUE INDEX IF NOT EXISTS idx_users_email ON users(email)")
	if err := m.Err(); err != nil {
		return fmt.Errorf("required user migration: %w", err)
	}
	if err := r.migrateSidebarPresentation(); err != nil {
		return err
	}
	return r.migrateTurnChangedFilesPreference()
}

// ensureDefaultUser inserts the pre-auth default user row when it does not
// exist yet.
func (r *sqliteRepository) ensureDefaultUser() error {
	ctx := context.Background()
	var count int
	if err := r.db.QueryRowContext(ctx, r.db.Rebind("SELECT COUNT(1) FROM users WHERE id = ?"), DefaultUserID).Scan(&count); err != nil {
		return err
	}
	if count == 0 {
		now := time.Now().UTC()
		_, err := r.db.ExecContext(ctx, r.db.Rebind(`
			INSERT INTO users (id, email, display_name, role, status, settings, created_at, updated_at)
			VALUES (?, ?, '', ?, ?, ?, ?, ?)
		`), DefaultUserID, DefaultUserEmail, models.RoleAdmin, models.StatusActive, newSidebarPresentationJSON, now, now)
		if err != nil {
			return err
		}
	}
	return nil
}

// Close releases the writer connection when the repository owns it.
func (r *sqliteRepository) Close() error {
	if !r.ownsDB {
		return nil
	}
	return r.db.Close()
}

// SetAgentProfileRecentUseLogger wires diagnostics for malformed persisted
// profile-history rows. The user service installs its scoped logger during
// construction; the repository remains usable without one in low-level tests.
func (r *sqliteRepository) SetAgentProfileRecentUseLogger(log *commonlogger.Logger) {
	r.recentUseLogger = log
}

const userColumns = "id, email, display_name, role, status, org_id, is_operator, created_at, updated_at"

// GetUser returns the user row for the given id.
func (r *sqliteRepository) GetUser(ctx context.Context, id string) (*models.User, error) {
	row := db.QueryerFor(ctx, r.ro).QueryRowContext(ctx, r.ro.Rebind(`
		SELECT `+userColumns+`
		FROM users WHERE id = ?
	`), id)
	return scanUser(row)
}

// GetDefaultUser returns the pre-auth default user row.
func (r *sqliteRepository) GetDefaultUser(ctx context.Context) (*models.User, error) {
	return r.GetUser(ctx, DefaultUserID)
}

// GetUserByEmail returns the user row matching the email.
func (r *sqliteRepository) GetUserByEmail(ctx context.Context, email string) (*models.User, error) {
	row := r.ro.QueryRowContext(ctx, r.ro.Rebind(`
		SELECT `+userColumns+`
		FROM users WHERE email = ?
	`), email)
	return scanUser(row)
}

// ListUsers returns all users ordered by creation time.
func (r *sqliteRepository) ListUsers(ctx context.Context) ([]*models.User, error) {
	rows, err := r.ro.QueryContext(ctx, `
		SELECT `+userColumns+`
		FROM users ORDER BY created_at ASC, id ASC
	`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	users := []*models.User{}
	for rows.Next() {
		user, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		users = append(users, user)
	}
	return users, rows.Err()
}

// DeleteUser removes the user row with the given id.
func (r *sqliteRepository) DeleteUser(ctx context.Context, id string) error {
	_, err := r.db.ExecContext(ctx, r.db.Rebind(`DELETE FROM users WHERE id = ?`), id)
	return err
}

// CreateUser inserts a new account with default preferences and timestamps.
func (r *sqliteRepository) CreateUser(ctx context.Context, user *models.User) error {
	now := time.Now().UTC()
	user.CreatedAt = now
	user.UpdatedAt = now
	_, err := r.db.ExecContext(ctx, r.db.Rebind(`
		INSERT INTO users (id, email, display_name, role, status, org_id, is_operator, settings, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`), user.ID, user.Email, user.DisplayName, user.Role, user.Status, user.OrgID, dialect.BoolToInt(user.IsOperator), newSidebarPresentationJSON,
		user.CreatedAt, user.UpdatedAt)
	return err
}

// UpdateUserProfile sets identity-facing fields. Used by the setup wizard to
// promote the pre-auth default-user row into the admin account (preserving the
// row keeps all existing user settings intact) and by profile edits.
func (r *sqliteRepository) UpdateUserProfile(ctx context.Context, id, email, displayName, role string) (*models.User, error) {
	result, err := r.db.ExecContext(ctx, r.db.Rebind(`
		UPDATE users SET email = ?, display_name = ?, role = ?, updated_at = ?
		WHERE id = ?
	`), email, displayName, role, time.Now().UTC(), id)
	if err != nil {
		return nil, err
	}
	if err := checkUserRowsAffected(result, id); err != nil {
		return nil, err
	}
	return r.getUserFromWriter(ctx, id)
}

// UpdateUserRoleStatus updates a user's role and status, returning the
// refreshed row.
func (r *sqliteRepository) UpdateUserRoleStatus(ctx context.Context, id, role, status string) (*models.User, error) {
	result, err := r.db.ExecContext(ctx, r.db.Rebind(`
		UPDATE users SET role = ?, status = ?, updated_at = ?
		WHERE id = ?
	`), role, status, time.Now().UTC(), id)
	if err != nil {
		return nil, err
	}
	if err := checkUserRowsAffected(result, id); err != nil {
		return nil, err
	}
	return r.getUserFromWriter(ctx, id)
}

// getUserFromWriter reads through the writer connection so callers observe
// their own just-committed mutation (the reader pool may lag under WAL).
func (r *sqliteRepository) getUserFromWriter(ctx context.Context, id string) (*models.User, error) {
	row := r.db.QueryRowContext(ctx, r.db.Rebind(`
		SELECT `+userColumns+`
		FROM users WHERE id = ?
	`), id)
	return scanUser(row)
}

// checkUserRowsAffected fails when a user mutation affected no rows, i.e.
// the target user does not exist.
func checkUserRowsAffected(result sqlResult, userID string) error {
	rows, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("failed to check rows affected: %w", err)
	}
	if rows == 0 {
		return fmt.Errorf("user not found: %s", userID)
	}
	return nil
}

type sqlResult interface {
	RowsAffected() (int64, error)
}

// GetUserSettings reads the user's settings through the reader connection.
func (r *sqliteRepository) GetUserSettings(ctx context.Context, userID string) (*models.UserSettings, error) {
	return r.getUserSettings(ctx, r.ro, userID)
}

// getUserSettings reads settings through an explicit connection.
func (r *sqliteRepository) getUserSettings(ctx context.Context, conn *sqlx.DB, userID string) (*models.UserSettings, error) {
	row := conn.QueryRowContext(ctx, conn.Rebind(`
		SELECT settings, updated_at, settings_revision
		FROM users WHERE id = ?
	`), userID)
	settings, err := scanUserSettings(row, userID)
	if err != nil {
		return nil, err
	}
	return settings, nil
}

// UpsertUserSettingsPreservingTaskCreateLastUsed writes the settings blob,
// merging the task_create_last_used patch into the stored JSON rather than
// replacing it, and returns the persisted settings.
func (r *sqliteRepository) UpsertUserSettingsPreservingTaskCreateLastUsed(
	ctx context.Context,
	settings *models.UserSettings,
	patch *models.TaskCreateLastUsed,
	expectedRevision int64,
) (*models.UserSettings, error) {
	settings.UpdatedAt = time.Now().UTC()
	if settings.CreatedAt.IsZero() {
		settings.CreatedAt = settings.UpdatedAt
	}
	settingsPayload, err := marshalUserSettingsPayload(settings)
	if err != nil {
		return nil, err
	}
	if dialect.IsPostgres(r.db.DriverName()) {
		return r.upsertUserSettingsPreservingTaskCreateLastUsedPostgres(ctx, settings, settingsPayload, patch, expectedRevision)
	}
	settingsExpr := fmt.Sprintf(`json_set(
		json(?),
		'$.task_create_last_used',
		json(COALESCE(json_extract(
			%s,
			'$.task_create_last_used'
		), '{}'))
	)`, sqliteSettingsJSONBase)
	args := []any{string(settingsPayload)}
	if patch != nil {
		patchSQL, patchArgs := makeTaskCreateLastUsedJSONSetSQL(*patch)
		if patchSQL != "" {
			settingsExpr = fmt.Sprintf("json_set(%s, %s)", settingsExpr, patchSQL)
			args = append(args, patchArgs...)
		}
	}
	settingsExpr = fmt.Sprintf(`json_set(
		%s,
		'$.quick_chat_last_used_by_workspace',
		json(COALESCE(json_extract(
			%s,
			'$.quick_chat_last_used_by_workspace'
		), '{}'))
	)`, settingsExpr, sqliteSettingsJSONBase)
	query := fmt.Sprintf(`
		UPDATE users
		SET settings = %s, updated_at = ?, settings_revision = settings_revision + 1
		WHERE id = ? AND settings_revision = ?
		RETURNING settings, updated_at, settings_revision
	`, settingsExpr)
	args = append(args, settings.UpdatedAt, settings.UserID, expectedRevision)
	return r.scanConditionalSettingsUpdate(
		ctx,
		r.db.QueryRowContext(ctx, r.db.Rebind(query), args...),
		settings.UserID,
	)
}

func (r *sqliteRepository) UpdateQuickChatLastUsedByWorkspace(
	ctx context.Context,
	userID, workspaceID string,
	value models.QuickChatLastUsed,
) (*models.UserSettings, bool, error) {
	if !isSafeTaskCreateWorkspacePathKey(workspaceID) {
		return nil, false, fmt.Errorf("invalid workspace id for Quick Chat last-used settings")
	}
	if value.WorkspaceSources == nil {
		value.WorkspaceSources = []models.TaskCreateLastUsedSource{}
	}
	encoded, err := json.Marshal(value)
	if err != nil {
		return nil, false, err
	}
	var query string
	var args []any
	if dialect.IsPostgres(r.db.DriverName()) {
		base := postgresSettingsJSONBase
		path := "ARRAY['quick_chat_last_used_by_workspace', ?::text]"
		// jsonb_set cannot create a nested key under a missing parent object,
		// so create the parent first; otherwise the first write is silently dropped.
		withParent := fmt.Sprintf(
			"jsonb_set(%s, '{quick_chat_last_used_by_workspace}', CASE WHEN jsonb_typeof(%s->'quick_chat_last_used_by_workspace') = 'object' THEN %s->'quick_chat_last_used_by_workspace' ELSE '{}'::jsonb END, true)",
			base, base, base,
		)
		query = fmt.Sprintf(`
			UPDATE users
			SET settings = jsonb_set(%s, %s, ?::jsonb, true)::text,
				updated_at = ?, settings_revision = settings_revision + 1
			WHERE id = ? AND COALESCE(%s #> %s, '{}'::jsonb) IS DISTINCT FROM ?::jsonb
			RETURNING settings, updated_at, settings_revision
		`, withParent, path, base, path)
		args = []any{workspaceID, string(encoded), time.Now().UTC(), userID, workspaceID, string(encoded)}
	} else {
		base := sqliteSettingsJSONBase
		jsonPath := "$.quick_chat_last_used_by_workspace." + workspaceID
		query = fmt.Sprintf(`
			UPDATE users
			SET settings = json_set(%s, ?, json(?)),
				updated_at = ?, settings_revision = settings_revision + 1
			WHERE id = ? AND json(COALESCE(json_extract(%s, ?), '{}')) IS NOT json(?)
			RETURNING settings, updated_at, settings_revision
		`, base, base)
		args = []any{jsonPath, string(encoded), time.Now().UTC(), userID, jsonPath, string(encoded)}
	}
	settings, err := scanUserSettings(r.db.QueryRowContext(ctx, r.db.Rebind(query), args...), userID)
	if err == nil {
		return settings, true, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return nil, false, err
	}
	current, getErr := r.getUserSettings(ctx, r.db, userID)
	if getErr != nil {
		if errors.Is(getErr, sql.ErrNoRows) {
			return nil, false, fmt.Errorf("user not found: %s", userID)
		}
		return nil, false, getErr
	}
	return current, false, nil
}

// upsertUserSettingsPreservingTaskCreateLastUsedPostgres writes the settings via a Postgres jsonb_set UPDATE that merges the task_create_last_used patch.
func (r *sqliteRepository) upsertUserSettingsPreservingTaskCreateLastUsedPostgres(
	ctx context.Context,
	settings *models.UserSettings,
	settingsPayload []byte,
	patch *models.TaskCreateLastUsed,
	expectedRevision int64,
) (*models.UserSettings, error) {
	query, patchArgs := buildPostgresUserSettingsPreservingTaskCreateLastUsedUpdate(patch)
	args := append([]any{string(settingsPayload)}, patchArgs...)
	args = append(args, settings.UpdatedAt, settings.UserID, expectedRevision)
	return r.scanConditionalSettingsUpdate(
		ctx,
		r.db.QueryRowContext(ctx, r.db.Rebind(query), args...),
		settings.UserID,
	)
}

// UpdateTaskCreateLastUsed merges the last task-creation choices into the
// stored settings JSON, bumps the revision only when a supplied choice differs
// from the stored value, and reports whether the row changed. An equal patch
// leaves the settings, timestamp, and revision untouched.
func (r *sqliteRepository) UpdateTaskCreateLastUsed(ctx context.Context, userID string, patch models.TaskCreateLastUsed) (*models.UserSettings, bool, error) {
	query, setArgs, diffArgs, hasPatch := buildTaskCreateLastUsedUpdate(r.db.DriverName(), patch)
	if !hasPatch {
		settings, err := r.getUserSettings(ctx, r.db, userID)
		return settings, false, err
	}
	args := append([]any{}, setArgs...)
	args = append(args, time.Now().UTC(), userID)
	args = append(args, diffArgs...)
	settings, err := scanUserSettings(
		r.db.QueryRowContext(ctx, r.db.Rebind(query), args...),
		userID,
	)
	if err == nil {
		return settings, true, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return nil, false, err
	}
	current, getErr := r.getUserSettings(ctx, r.db, userID)
	if getErr != nil {
		if errors.Is(getErr, sql.ErrNoRows) {
			return nil, false, fmt.Errorf("user not found: %s", userID)
		}
		return nil, false, getErr
	}
	return current, false, nil
}

// buildTaskCreateLastUsedUpdate builds a conditional update that only writes
// when at least one supplied choice differs from the stored JSON. The
// comparison runs in the same statement so a reader precheck cannot miss a
// concurrent color or choice write.
func buildTaskCreateLastUsedUpdate(driver string, patch models.TaskCreateLastUsed) (string, []any, []any, bool) {
	if dialect.IsPostgres(driver) {
		return buildPostgresTaskCreateLastUsedUpdate(patch)
	}
	return buildSQLiteTaskCreateLastUsedUpdate(patch)
}

func buildSQLiteTaskCreateLastUsedUpdate(patch models.TaskCreateLastUsed) (string, []any, []any, bool) {
	patchSQL, patchArgs := makeTaskCreateLastUsedJSONSetSQL(patch)
	if patchSQL == "" {
		return "", nil, nil, false
	}
	base := sqliteSettingsJSONBase
	settingsExpr := fmt.Sprintf(
		"json_set(%s, '$.task_create_last_used', json(COALESCE(json_extract(%s, '$.task_create_last_used'), '{}')))",
		base,
		base,
	)
	settingsExpr = fmt.Sprintf("json_set(%s, %s)", settingsExpr, patchSQL)
	diffExpr, diffArgs := makeTaskCreateLastUsedDifferenceSQLite(patch)
	query := fmt.Sprintf(`
		UPDATE users
		SET settings = %s, updated_at = ?, settings_revision = settings_revision + 1
		WHERE id = ? AND (%s)
		RETURNING settings, updated_at, settings_revision
	`, settingsExpr, diffExpr)
	return query, patchArgs, diffArgs, true
}

// makeTaskCreateLastUsedDifferenceSQLite compares every supplied field against
// the current stored value. COALESCE treats an absent field and an empty string
// as the same choice.
func makeTaskCreateLastUsedDifferenceSQLite(patch models.TaskCreateLastUsed) (string, []any) {
	base := sqliteSettingsJSONBase
	pairs := makeTaskCreateLastUsedJSONSetPairs(patch)
	clauses := make([]string, 0, len(pairs))
	args := make([]any, 0, len(pairs)*2)
	for _, pair := range pairs {
		clauses = append(clauses, fmt.Sprintf("COALESCE(json_extract(%s, ?), '') IS NOT ?", base))
		args = append(args, pair.path, pair.value)
	}
	return strings.Join(clauses, " OR "), args
}

type taskCreateLastUsedJSONSetPair struct {
	path    string
	value   any
	rawJSON bool
}

// makeTaskCreateLastUsedJSONSetPairs converts the patch into JSON1 path/value
// pairs, skipping empty fields and unsafe workspace path keys.
func makeTaskCreateLastUsedJSONSetPairs(patch models.TaskCreateLastUsed) []taskCreateLastUsedJSONSetPair {
	pairs := []taskCreateLastUsedJSONSetPair{}
	appendPair := func(path string, value any) {
		pairs = append(pairs, taskCreateLastUsedJSONSetPair{path: path, value: value})
	}
	if patch.RepositoryID != "" {
		appendPair("$.task_create_last_used.repository_id", patch.RepositoryID)
	}
	if patch.Branch != "" || patch.RepositoryID != "" {
		appendPair("$.task_create_last_used.branch", patch.Branch)
	}
	if patch.AgentProfileID != "" {
		appendPair("$.task_create_last_used.agent_profile_id", patch.AgentProfileID)
	}
	if patch.ExecutorProfileID != "" {
		appendPair("$.task_create_last_used.executor_profile_id", patch.ExecutorProfileID)
	}
	workflowIDs := make([]string, 0, len(patch.WorkflowIDsByWorkspace))
	for workspaceID := range patch.WorkflowIDsByWorkspace {
		workflowIDs = append(workflowIDs, workspaceID)
	}
	sort.Strings(workflowIDs)
	for _, workspaceID := range workflowIDs {
		workflowID := patch.WorkflowIDsByWorkspace[workspaceID]
		if !isSafeTaskCreateWorkspacePathKey(workspaceID) || workflowID == "" {
			continue
		}
		// Workspace IDs are generated UUIDs. SQLite JSON1 does not support
		// PostgreSQL-style parameterized path segments, so reject punctuation
		// rather than interpolating a key that could change the JSON path.
		appendPair("$.task_create_last_used.workflow_ids_by_workspace."+workspaceID, workflowID)
	}
	for _, pair := range taskCreateLastUsedSourcePairs(patch) {
		pairs = append(pairs, taskCreateLastUsedJSONSetPair{
			path:    "$.task_create_last_used.workspace_sources_by_workspace." + pair.workspaceID,
			value:   pair.json,
			rawJSON: true,
		})
	}
	return pairs
}

// makeTaskCreateLastUsedJSONSetArgs flattens the patch into JSON1 json_set
// path/value arguments. It remains useful to test path filtering independently
// from the SQL expression that marks source arrays as raw JSON.
func makeTaskCreateLastUsedJSONSetArgs(patch models.TaskCreateLastUsed) []any {
	pairs := makeTaskCreateLastUsedJSONSetPairs(patch)
	args := make([]any, 0, len(pairs)*2)
	for _, pair := range pairs {
		args = append(args, pair.path, pair.value)
	}
	return args
}

// makeTaskCreateLastUsedJSONSetSQL builds the JSON1 argument list. Values
// containing a serialized source array must pass through json(?) so SQLite
// stores an array/object instead of a quoted string.
func makeTaskCreateLastUsedJSONSetSQL(patch models.TaskCreateLastUsed) (string, []any) {
	pairs := makeTaskCreateLastUsedJSONSetPairs(patch)
	if len(pairs) == 0 {
		return "", nil
	}
	placeholders := make([]string, 0, len(pairs))
	args := make([]any, 0, len(pairs)*2)
	for _, pair := range pairs {
		valuePlaceholder := "?"
		if pair.rawJSON {
			valuePlaceholder = "json(?)"
		}
		placeholders = append(placeholders, "?, "+valuePlaceholder)
		args = append(args, pair.path, pair.value)
	}
	return strings.Join(placeholders, ", "), args
}

// isSafeTaskCreateWorkspacePathKey reports whether a workspace id can be
// embedded in a JSON path segment without punctuation that would change the
// path.
func isSafeTaskCreateWorkspacePathKey(value string) bool {
	if value == "" {
		return false
	}
	for _, char := range value {
		if (char >= 'a' && char <= 'z') ||
			(char >= 'A' && char <= 'Z') ||
			(char >= '0' && char <= '9') ||
			char == '-' || char == '_' {
			continue
		}
		return false
	}
	return true
}

// buildPostgresTaskCreateLastUsedUpdate builds the conditional jsonb_set
// UPDATE statement and its arguments for a task_create_last_used patch.
func buildPostgresTaskCreateLastUsedUpdate(patch models.TaskCreateLastUsed) (string, []any, []any, bool) {
	base := postgresSettingsJSONBase
	expr := fmt.Sprintf(
		"jsonb_set(%s, '{task_create_last_used}', %s, true)",
		base,
		normalizePostgresTaskCreateLastUsedExpr(base),
	)
	args := []any{}
	expr, args = applyPostgresTaskCreateLastUsedPatch(expr, patch, args)
	if len(args) == 0 {
		return "", nil, nil, false
	}
	diffExpr, diffArgs := makeTaskCreateLastUsedDifferencePostgres(patch)
	query := fmt.Sprintf(`
		UPDATE users
		SET settings = %s::text, updated_at = ?, settings_revision = settings_revision + 1
		WHERE id = ? AND (%s)
		RETURNING settings, updated_at, settings_revision
	`, expr, diffExpr)
	return query, args, diffArgs, true
}

// makeTaskCreateLastUsedDifferencePostgres mirrors the SQLite predicate with
// JSONB operators. A missing key and an empty string compare as equal.
func makeTaskCreateLastUsedDifferencePostgres(patch models.TaskCreateLastUsed) (string, []any) {
	base := postgresSettingsJSONBase
	clauses := []string{}
	args := []any{}
	add := func(path, value string) {
		clauses = append(clauses, fmt.Sprintf("COALESCE(%s #>> '%s', '') IS DISTINCT FROM ?", base, path))
		args = append(args, value)
	}
	addWorkspace := func(workspaceID, value string) {
		clauses = append(clauses, fmt.Sprintf(
			"COALESCE(%s #>> ARRAY['task_create_last_used','workflow_ids_by_workspace',?]::text[], '') IS DISTINCT FROM ?",
			base,
		))
		args = append(args, workspaceID, value)
	}
	if patch.RepositoryID != "" {
		add("{task_create_last_used,repository_id}", patch.RepositoryID)
	}
	if patch.Branch != "" || patch.RepositoryID != "" {
		add("{task_create_last_used,branch}", patch.Branch)
	}
	if patch.AgentProfileID != "" {
		add("{task_create_last_used,agent_profile_id}", patch.AgentProfileID)
	}
	if patch.ExecutorProfileID != "" {
		add("{task_create_last_used,executor_profile_id}", patch.ExecutorProfileID)
	}
	for _, workspaceID := range safeTaskCreateWorkspaceKeys(patch) {
		addWorkspace(workspaceID, patch.WorkflowIDsByWorkspace[workspaceID])
	}
	for _, pair := range taskCreateLastUsedSourcePairs(patch) {
		clauses = append(clauses, fmt.Sprintf(
			"%s #> ARRAY['task_create_last_used','workspace_sources_by_workspace',?]::text[] IS DISTINCT FROM ?::jsonb",
			base,
		))
		args = append(args, pair.workspaceID, pair.json)
	}
	return strings.Join(clauses, " OR "), args
}

// safeTaskCreateWorkspaceKeys returns the sorted workspace IDs eligible for a
// workflow history update.
func safeTaskCreateWorkspaceKeys(patch models.TaskCreateLastUsed) []string {
	keys := make([]string, 0, len(patch.WorkflowIDsByWorkspace))
	for workspaceID, workflowID := range patch.WorkflowIDsByWorkspace {
		if !isSafeTaskCreateWorkspacePathKey(workspaceID) || workflowID == "" {
			continue
		}
		keys = append(keys, workspaceID)
	}
	sort.Strings(keys)
	return keys
}

// buildPostgresUserSettingsPreservingTaskCreateLastUsedUpdate builds the
// jsonb_set UPDATE for a full settings write that merges the patch.
func buildPostgresUserSettingsPreservingTaskCreateLastUsedUpdate(patch *models.TaskCreateLastUsed) (string, []any) {
	base := postgresSettingsJSONBase
	expr := fmt.Sprintf(
		"jsonb_set(jsonb_set(?::jsonb, '{task_create_last_used}', %s, true), '{quick_chat_last_used_by_workspace}', CASE WHEN jsonb_typeof(%s->'quick_chat_last_used_by_workspace') = 'object' THEN %s->'quick_chat_last_used_by_workspace' ELSE '{}'::jsonb END, true)",
		normalizePostgresTaskCreateLastUsedExpr(base),
		base,
		base,
	)
	args := []any{}
	if patch != nil {
		expr, args = applyPostgresTaskCreateLastUsedPatch(expr, *patch, args)
	}
	query := fmt.Sprintf(`
		UPDATE users
		SET settings = %s::text, updated_at = ?, settings_revision = settings_revision + 1
		WHERE id = ? AND settings_revision = ?
		RETURNING settings, updated_at, settings_revision
	`, expr)
	return query, args
}

// normalizePostgresTaskCreateLastUsedExpr builds the jsonb expression that
// reads (or defaults) the task_create_last_used object and its workspace maps.
func normalizePostgresTaskCreateLastUsedExpr(base string) string {
	taskCreate := fmt.Sprintf("COALESCE(%s->'task_create_last_used', '{}'::jsonb)", base)
	workflowMap := fmt.Sprintf(
		"CASE WHEN jsonb_typeof(%s->'workflow_ids_by_workspace') = 'object' THEN %s->'workflow_ids_by_workspace' ELSE '{}'::jsonb END",
		taskCreate,
		taskCreate,
	)
	sourcesMap := fmt.Sprintf(
		"CASE WHEN jsonb_typeof(%s->'workspace_sources_by_workspace') = 'object' THEN %s->'workspace_sources_by_workspace' ELSE '{}'::jsonb END",
		taskCreate,
		taskCreate,
	)
	workflowNormalized := fmt.Sprintf(
		"jsonb_set(%s, '{workflow_ids_by_workspace}', %s, true)",
		taskCreate,
		workflowMap,
	)
	return fmt.Sprintf(
		"jsonb_set(%s, '{workspace_sources_by_workspace}', %s, true)",
		workflowNormalized,
		sourcesMap,
	)
}

// applyPostgresTaskCreateLastUsedPatch appends jsonb_set calls for each
// non-empty patch field and the corresponding arguments.
func applyPostgresTaskCreateLastUsedPatch(expr string, patch models.TaskCreateLastUsed, args []any) (string, []any) {
	if patch.RepositoryID != "" {
		expr = fmt.Sprintf("jsonb_set(%s, '{task_create_last_used,repository_id}', to_jsonb(?::text), true)", expr)
		args = append(args, patch.RepositoryID)
	}
	if patch.Branch != "" || patch.RepositoryID != "" {
		expr = fmt.Sprintf("jsonb_set(%s, '{task_create_last_used,branch}', to_jsonb(?::text), true)", expr)
		args = append(args, patch.Branch)
	}
	if patch.AgentProfileID != "" {
		expr = fmt.Sprintf("jsonb_set(%s, '{task_create_last_used,agent_profile_id}', to_jsonb(?::text), true)", expr)
		args = append(args, patch.AgentProfileID)
	}
	if patch.ExecutorProfileID != "" {
		expr = fmt.Sprintf("jsonb_set(%s, '{task_create_last_used,executor_profile_id}', to_jsonb(?::text), true)", expr)
		args = append(args, patch.ExecutorProfileID)
	}
	workflowIDs := make([]string, 0, len(patch.WorkflowIDsByWorkspace))
	for workspaceID := range patch.WorkflowIDsByWorkspace {
		workflowIDs = append(workflowIDs, workspaceID)
	}
	sort.Strings(workflowIDs)
	for _, workspaceID := range workflowIDs {
		workflowID := patch.WorkflowIDsByWorkspace[workspaceID]
		if !isSafeTaskCreateWorkspacePathKey(workspaceID) || workflowID == "" {
			continue
		}
		expr = fmt.Sprintf(
			"jsonb_set(%s, ARRAY['task_create_last_used','workflow_ids_by_workspace',?::text], to_jsonb(?::text), true)",
			expr,
		)
		args = append(args, workspaceID, workflowID)
	}
	for _, pair := range taskCreateLastUsedSourcePairs(patch) {
		expr = fmt.Sprintf(
			"jsonb_set(%s, ARRAY['task_create_last_used','workspace_sources_by_workspace',?::text], ?::jsonb, true)",
			expr,
		)
		args = append(args, pair.workspaceID, pair.json)
	}
	return expr, args
}

type taskCreateLastUsedSourcePair struct {
	workspaceID string
	json        string
}

func taskCreateLastUsedSourcePairs(patch models.TaskCreateLastUsed) []taskCreateLastUsedSourcePair {
	ids := make([]string, 0, len(patch.WorkspaceSourcesByWorkspace))
	for workspaceID := range patch.WorkspaceSourcesByWorkspace {
		if isSafeTaskCreateWorkspacePathKey(workspaceID) {
			ids = append(ids, workspaceID)
		}
	}
	sort.Strings(ids)
	pairs := make([]taskCreateLastUsedSourcePair, 0, len(ids))
	for _, workspaceID := range ids {
		sources := patch.WorkspaceSourcesByWorkspace[workspaceID]
		if sources == nil {
			sources = []models.TaskCreateLastUsedSource{}
		}
		encoded, err := json.Marshal(sources)
		if err == nil {
			pairs = append(pairs, taskCreateLastUsedSourcePair{workspaceID: workspaceID, json: string(encoded)})
		}
	}
	return pairs
}

// marshalUserSettingsPayload serializes the settings model to the stored JSON
// blob, normalizing enums and defaulting nil slices/maps.
func marshalUserSettingsPayload(settings *models.UserSettings) ([]byte, error) {
	lspAutoStart := settings.LspAutoStartLanguages
	if lspAutoStart == nil {
		lspAutoStart = []string{}
	}
	lspAutoInstall := settings.LspAutoInstallLanguages
	if lspAutoInstall == nil {
		lspAutoInstall = []string{}
	}
	lspServerConfigs := settings.LspServerConfigs
	if lspServerConfigs == nil {
		lspServerConfigs = map[string]map[string]interface{}{}
	}
	savedLayouts := settings.SavedLayouts
	if savedLayouts == nil {
		savedLayouts = []models.SavedLayout{}
	}
	sidebarViews := settings.SidebarViews
	if sidebarViews == nil {
		sidebarViews = []models.SidebarView{}
	}
	threadViews := settings.ThreadViews
	if threadViews == nil {
		threadViews = []models.ThreadView{}
	}
	sidebarTaskPrefs := normalizeSidebarTaskPrefs(settings.SidebarTaskPrefs)
	sidebarTaskColorAutomation := settings.SidebarTaskColorAutomation
	if sidebarTaskColorAutomation.Rules == nil {
		sidebarTaskColorAutomation.Rules = []models.SidebarTaskColorRule{}
	}
	sidebarTaskColors := models.CloneSidebarTaskColors(settings.SidebarTaskColors)
	keyboardShortcuts := settings.KeyboardShortcuts
	if keyboardShortcuts == nil {
		keyboardShortcuts = map[string]interface{}{}
	}
	quickChatTabOrderByWorkspace := CloneStringSliceMap(settings.QuickChatTabOrderByWorkspace)
	quickChatLastUsedByWorkspace := settings.QuickChatLastUsedByWorkspace
	if quickChatLastUsedByWorkspace == nil {
		quickChatLastUsedByWorkspace = map[string]models.QuickChatLastUsed{}
	}
	return json.Marshal(map[string]interface{}{
		"workspace_id":                             settings.WorkspaceID,
		"kanban_view_mode":                         settings.KanbanViewMode,
		"startup_page":                             models.NormalizeStartupPage(settings.StartupPage),
		"workflow_filter_id":                       settings.WorkflowFilterID,
		"workflow_filter_ids":                      settings.WorkflowFilterIDs,
		"repository_ids":                           settings.RepositoryIDs,
		"tasks_list_sort":                          models.NormalizeTasksListSort(settings.TasksListSort),
		"tasks_list_group":                         models.NormalizeTasksListGroup(settings.TasksListGroup),
		"tasks_list_show_details":                  settings.TasksListShowDetails,
		"initial_setup_complete":                   settings.InitialSetupComplete,
		"preferred_shell":                          settings.PreferredShell,
		"default_editor_id":                        settings.DefaultEditorID,
		"enable_preview_on_click":                  settings.EnablePreviewOnClick,
		"escape_cancels_agent":                     settings.EscapeCancelsAgent,
		"chat_submit_key":                          settings.ChatSubmitKey,
		"review_auto_mark_on_scroll":               settings.ReviewAutoMarkOnScroll,
		"changes_panel_show_ignored":               settings.ChangesPanelShowIgnored,
		"files_panel_show_ignored":                 settings.FilesPanelShowIgnored,
		"confirm_task_archive":                     settings.ConfirmTaskArchive,
		"prevent_auto_start_agent_on_open":         settings.PreventAutoStartAgentOnOpen,
		"unread_divider":                           settings.UnreadDivider,
		"unread_task_dot":                          settings.UnreadTaskDot,
		"show_medium_priority_icon":                settings.ShowMediumPriorityIcon,
		"unread_task_dot_hide_delay_seconds":       settings.UnreadTaskDotHideDelaySeconds,
		"agent_generated_task_titles":              settings.AgentGeneratedTaskTitles,
		"prompt_suggestions":                       settings.PromptSuggestions,
		"auto_focus_new_tasks":                     settings.AutoFocusNewTasks,
		"mcp_task_agent_profile_default":           models.NormalizeMCPTaskAgentProfileDefault(settings.MCPTaskAgentProfileDefault),
		"show_anchored_prompt_bar":                 settings.ShowAnchoredPromptBar,
		"show_scroll_to_last_prompt":               settings.ShowScrollToLastPrompt,
		"show_scroll_to_start":                     settings.ShowScrollToStart,
		"show_transcript_auto_scroll_control":      settings.ShowTranscriptAutoScrollControl,
		"show_todo_list_panel":                     settings.ShowTodoListPanel,
		"show_todo_list_panel_only_when_not_empty": settings.ShowTodoListPanelOnlyWhenNotEmpty,
		"show_turn_changed_files":                  settings.ShowTurnChangedFiles,
		"show_release_notification":                settings.ShowReleaseNotification,
		"release_notes_last_seen_version":          settings.ReleaseNotesLastSeenVersion,
		"lsp_auto_start_languages":                 lspAutoStart,
		"lsp_auto_install_languages":               lspAutoInstall,
		"lsp_server_configs":                       lspServerConfigs,
		"markdown_preview_by_default":              settings.MarkdownPreviewByDefault,
		"markdown_preview_width":                   models.NormalizeMarkdownPreviewWidth(settings.MarkdownPreviewWidth),
		"lsp_status_location":                      models.NormalizeLspStatusLocation(settings.LspStatusLocation),
		"saved_layouts":                            savedLayouts,
		"sidebar_views":                            sidebarViews,
		"sidebar_views_by_workspace":               settings.SidebarViewsByWorkspace,
		"sidebar_layouts_by_workspace":             settings.SidebarLayoutsByWorkspace,
		"office_task_filters_by_workspace":         settings.OfficeTaskFiltersByWorkspace,
		"sidebar_workspace_version":                settings.SidebarWorkspaceVersion,
		"sidebar_active_view_id":                   settings.SidebarActiveViewID,
		"sidebar_draft":                            settings.SidebarDraft,
		"thread_views":                             threadViews,
		"thread_active_view_id":                    settings.ThreadActiveViewID,
		"thread_view_draft":                        settings.ThreadViewDraft,
		"sidebar_task_prefs":                       sidebarTaskPrefs,
		"sidebar_task_color_automation":            sidebarTaskColorAutomation,
		"sidebar_task_colors":                      sidebarTaskColors,
		"task_create_last_used":                    settings.TaskCreateLastUsed,
		"quick_chat_last_used_by_workspace":        quickChatLastUsedByWorkspace,
		"jira_saved_views":                         settings.JiraSavedViews,
		"jira_default_view_id":                     settings.JiraDefaultViewID,
		"jira_task_presets":                        settings.JiraTaskPresets,
		"github_saved_presets":                     settings.GitHubSavedPresets,
		"github_default_query_presets":             settings.GitHubDefaultQueryPresets,
		"gitlab_saved_presets":                     settings.GitLabSavedPresets,
		"default_utility_agent_id":                 settings.DefaultUtilityAgentID,
		"default_utility_model":                    settings.DefaultUtilityModel,
		"default_utility_agent_profile_id":         settings.DefaultUtilityAgentProfileID,
		"keyboard_shortcuts":                       keyboardShortcuts,
		"terminal_link_behavior":                   settings.TerminalLinkBehavior,
		"terminal_font_family":                     settings.TerminalFontFamily,
		"terminal_font_size":                       settings.TerminalFontSize,
		"changes_panel_layout":                     settings.ChangesPanelLayout,
		"last_seen_display":                        models.NormalizeLastSeenDisplay(settings.LastSeenDisplay),
		"message_time_display":                     models.NormalizeMessageTimeDisplay(settings.MessageTimeDisplay),
		"agent_tab_close_behavior":                 models.NormalizeAgentTabCloseBehavior(settings.AgentTabCloseBehavior),
		"system_metrics_display":                   settings.SystemMetricsDisplay,
		"app_status_bar_enabled":                   settings.AppStatusBarEnabled,
		"sidebar_fast_actions_enabled":             settings.SidebarFastActionsEnabled,
		"sidebar_new_task_style":                   settings.SidebarNewTaskStyle,
		"sidebar_hover_enabled":                    settings.SidebarHoverEnabled,
		"sidebar_hover_delay_ms":                   settings.SidebarHoverDelayMs,
		"resolve_session_hostnames":                settings.ResolveSessionHostnames,
		"app_status_bar_order":                     normalizeAppStatusBarOrder(settings.AppStatusBarOrder),
		"quick_chat_tab_order_by_workspace":        quickChatTabOrderByWorkspace,
		"kanban_hidden_step_ids":                   settings.KanbanHiddenStepIDs,
		"workflow_ids_with_auto_hide_empty_steps":  settings.WorkflowIDsWithAutoHideEmptySteps,
		"repository_picker_sort":                   models.NormalizeRepositoryPickerSort(settings.RepositoryPickerSort),
		"kanban_sort":                              models.NormalizeKanbanSort(settings.KanbanSort),
		"kanban_priority_filter_tokens":            settings.KanbanPriorityFilterTokens,
	})
}

// scanConditionalSettingsUpdate scans a revision-conditional settings UPDATE,
// mapping a zero-row result to either a missing user (user-not-found) or a
// stale revision (ErrUserSettingsRevisionConflict).
func (r *sqliteRepository) scanConditionalSettingsUpdate(ctx context.Context, scanner interface{ Scan(dest ...any) error }, userID string) (*models.UserSettings, error) {
	settings, err := scanUserSettings(scanner, userID)
	if err == nil {
		return settings, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	if _, uerr := r.getUserFromWriter(ctx, userID); uerr != nil {
		if errors.Is(uerr, sql.ErrNoRows) {
			return nil, fmt.Errorf("user not found: %s", userID)
		}
		return nil, uerr
	}
	return nil, ErrUserSettingsRevisionConflict
}

// scanUser scans a single user row into a models.User.
func scanUser(scanner interface{ Scan(dest ...any) error }) (*models.User, error) {
	user := &models.User{}
	if err := scanner.Scan(&user.ID, &user.Email, &user.DisplayName, &user.Role, &user.Status, &user.OrgID, &user.IsOperator, &user.CreatedAt, &user.UpdatedAt); err != nil {
		return nil, err
	}
	return user, nil
}

// defaultUserSettings returns the baseline settings for a user with no saved
// preferences.
func defaultUserSettings(userID string) *models.UserSettings {
	return &models.UserSettings{
		UserID:                            userID,
		StartupPage:                       models.StartupPageTaskOverview,
		RepositoryIDs:                     []string{},
		TasksListSort:                     models.TasksListSortDefault,
		TasksListGroup:                    models.TasksListGroupDefault,
		ReviewAutoMarkOnScroll:            true,
		FilesPanelShowIgnored:             true,
		ConfirmTaskArchive:                true,
		UnreadDivider:                     false,
		UnreadTaskDot:                     false,
		UnreadTaskDotHideDelaySeconds:     models.UnreadTaskDotHideDelayDefaultSeconds,
		AgentGeneratedTaskTitles:          true,
		AutoFocusNewTasks:                 true,
		MCPTaskAgentProfileDefault:        models.MCPTaskAgentProfileDefaultCurrentTask,
		ShowAnchoredPromptBar:             false,
		ShowScrollToLastPrompt:            true,
		ShowScrollToStart:                 false,
		ShowTranscriptAutoScrollControl:   false,
		ShowTodoListPanel:                 false,
		ShowTodoListPanelOnlyWhenNotEmpty: false,
		ShowTurnChangedFiles:              true,
		ShowReleaseNotification:           true,
		LspAutoStartLanguages:             []string{},
		LspAutoInstallLanguages:           []string{},
		LspServerConfigs:                  map[string]map[string]interface{}{},
		MarkdownPreviewByDefault:          true,
		MarkdownPreviewWidth:              models.MarkdownPreviewWidthCompact,
		LspStatusLocation:                 models.LspStatusLocationToolbar,
		SavedLayouts:                      []models.SavedLayout{},
		SidebarLayoutsByWorkspace:         map[string]models.SidebarLayout{},
		OfficeTaskFiltersByWorkspace:      map[string]models.OfficeTaskFilters{},
		ChatSubmitKey:                     "cmd_enter",
		KeyboardShortcuts:                 map[string]interface{}{},
		TerminalLinkBehavior:              "new_tab",
		ChangesPanelLayout:                defaultChangesPanelLayout,
		LastSeenDisplay:                   models.LastSeenDisplayAbsolute,
		MessageTimeDisplay:                models.MessageTimeDisplayRelative,
		AgentTabCloseBehavior:             models.AgentTabCloseBehaviorDeleteSession,
		SidebarViews:                      DefaultSidebarViews(),
		SidebarActiveViewID:               DefaultSidebarViewID,
		ThreadViews:                       DefaultThreadViews(),
		ThreadActiveViewID:                DefaultThreadViewID,
		SidebarTaskPrefs:                  normalizeSidebarTaskPrefs(models.SidebarTaskPrefs{}),
		SidebarTaskColorAutomation:        models.DefaultSidebarTaskColorAutomation(),
		SidebarTaskColors:                 map[string]*string{},
		QuickChatLastUsedByWorkspace:      map[string]models.QuickChatLastUsed{},
		AppStatusBarEnabled:               false,
		SidebarNewTaskStyle:               "simple",
		SidebarHoverEnabled:               true,
		SidebarHoverDelayMs:               500,
		ResolveSessionHostnames:           false,
		AppStatusBarOrder:                 normalizeAppStatusBarOrder(models.AppStatusBarOrder{}),
		QuickChatTabOrderByWorkspace:      map[string][]string{},
		KanbanHiddenStepIDs:               map[string][]string{},
		WorkflowIDsWithAutoHideEmptySteps: []string{},
		RepositoryPickerSort:              models.RepositoryPickerSortDefault,
		KanbanSort:                        models.KanbanSortDefault,
		KanbanPriorityFilterTokens:        []string{},
	}
}

// DefaultSidebarViews returns the default single "All tasks" sidebar view.
func DefaultSidebarViews() []models.SidebarView {
	groupIndent := true
	return []models.SidebarView{{
		ID:              DefaultSidebarViewID,
		Name:            "All tasks",
		Filters:         []models.SidebarViewClause{},
		Sort:            models.SidebarViewSort{Key: "state", Direction: "asc"},
		Group:           "repository",
		GroupIndent:     &groupIndent,
		CollapsedGroups: []string{},
		TaskRow:         models.DefaultSidebarTaskRowPresentation(),
	}}
}

// scanUserSettings scans and decodes the settings row, starting from defaults
// and merging every field present in the stored JSON blob.
func scanUserSettings(scanner interface{ Scan(dest ...any) error }, userID string) (*models.UserSettings, error) {
	settings := defaultUserSettings(userID)
	var settingsRaw string
	if err := scanner.Scan(&settingsRaw, &settings.UpdatedAt, &settings.Revision); err != nil {
		return nil, err
	}
	if settingsRaw == "" || settingsRaw == "{}" {
		return settings, nil
	}
	var payload struct {
		WorkspaceID                       string                                  `json:"workspace_id"`
		KanbanViewMode                    string                                  `json:"kanban_view_mode"`
		StartupPage                       string                                  `json:"startup_page"`
		WorkflowFilterID                  string                                  `json:"workflow_filter_id"`
		WorkflowFilterIDs                 []string                                `json:"workflow_filter_ids"`
		RepositoryIDs                     []string                                `json:"repository_ids"`
		TasksListSort                     string                                  `json:"tasks_list_sort"`
		TasksListGroup                    string                                  `json:"tasks_list_group"`
		TasksListShowDetails              bool                                    `json:"tasks_list_show_details"`
		InitialSetupComplete              bool                                    `json:"initial_setup_complete"`
		PreferredShell                    string                                  `json:"preferred_shell"`
		DefaultEditorID                   string                                  `json:"default_editor_id"`
		EnablePreviewOnClick              bool                                    `json:"enable_preview_on_click"`
		EscapeCancelsAgent                bool                                    `json:"escape_cancels_agent"`
		ChatSubmitKey                     string                                  `json:"chat_submit_key"`
		ReviewAutoMarkOnScroll            *bool                                   `json:"review_auto_mark_on_scroll"`
		ChangesPanelShowIgnored           bool                                    `json:"changes_panel_show_ignored"`
		FilesPanelShowIgnored             *bool                                   `json:"files_panel_show_ignored"`
		ConfirmTaskArchive                *bool                                   `json:"confirm_task_archive"`
		PreventAutoStartAgentOnOpen       *bool                                   `json:"prevent_auto_start_agent_on_open"`
		UnreadDivider                     *bool                                   `json:"unread_divider"`
		UnreadTaskDot                     *bool                                   `json:"unread_task_dot"`
		ShowMediumPriorityIcon            bool                                    `json:"show_medium_priority_icon"`
		UnreadTaskDotHideDelaySeconds     json.RawMessage                         `json:"unread_task_dot_hide_delay_seconds"`
		AgentGeneratedTaskTitles          *bool                                   `json:"agent_generated_task_titles"`
		PromptSuggestions                 *bool                                   `json:"prompt_suggestions"`
		AutoFocusNewTasks                 *bool                                   `json:"auto_focus_new_tasks"`
		MCPTaskAgentProfileDefault        string                                  `json:"mcp_task_agent_profile_default"`
		ShowAnchoredPromptBar             *bool                                   `json:"show_anchored_prompt_bar"`
		ShowScrollToLastPrompt            *bool                                   `json:"show_scroll_to_last_prompt"`
		ShowScrollToStart                 *bool                                   `json:"show_scroll_to_start"`
		ShowTranscriptAutoScrollControl   *bool                                   `json:"show_transcript_auto_scroll_control"`
		ShowTodoListPanel                 *bool                                   `json:"show_todo_list_panel"`
		ShowTodoListPanelOnlyWhenNotEmpty *bool                                   `json:"show_todo_list_panel_only_when_not_empty"`
		ShowTurnChangedFiles              *bool                                   `json:"show_turn_changed_files"`
		ShowReleaseNotification           *bool                                   `json:"show_release_notification"`
		ReleaseNotesLastSeenVersion       string                                  `json:"release_notes_last_seen_version"`
		LspAutoStartLanguages             []string                                `json:"lsp_auto_start_languages"`
		LspAutoInstallLanguages           []string                                `json:"lsp_auto_install_languages"`
		LspServerConfigs                  map[string]map[string]interface{}       `json:"lsp_server_configs"`
		MarkdownPreviewByDefault          *bool                                   `json:"markdown_preview_by_default"`
		MarkdownPreviewWidth              string                                  `json:"markdown_preview_width"`
		LspStatusLocation                 string                                  `json:"lsp_status_location"`
		SavedLayouts                      []models.SavedLayout                    `json:"saved_layouts"`
		SidebarViewsByWorkspace           map[string]models.SidebarWorkspaceState `json:"sidebar_views_by_workspace"`
		SidebarLayoutsByWorkspace         map[string]models.SidebarLayout         `json:"sidebar_layouts_by_workspace"`
		OfficeTaskFiltersByWorkspace      map[string]models.OfficeTaskFilters     `json:"office_task_filters_by_workspace"`
		SidebarWorkspaceVersion           int                                     `json:"sidebar_workspace_version"`
		SidebarViews                      json.RawMessage                         `json:"sidebar_views"`
		SidebarActiveViewID               json.RawMessage                         `json:"sidebar_active_view_id"`
		SidebarDraft                      *models.SidebarViewDraft                `json:"sidebar_draft"`
		ThreadViews                       json.RawMessage                         `json:"thread_views"`
		ThreadActiveViewID                json.RawMessage                         `json:"thread_active_view_id"`
		ThreadViewDraft                   json.RawMessage                         `json:"thread_view_draft"`
		SidebarTaskPrefs                  models.SidebarTaskPrefs                 `json:"sidebar_task_prefs"`
		SidebarTaskColorAutomation        json.RawMessage                         `json:"sidebar_task_color_automation"`
		SidebarTaskColors                 json.RawMessage                         `json:"sidebar_task_colors"`
		TaskCreateLastUsed                models.TaskCreateLastUsed               `json:"task_create_last_used"`
		QuickChatLastUsedByWorkspace      map[string]models.QuickChatLastUsed     `json:"quick_chat_last_used_by_workspace"`
		JiraSavedViews                    json.RawMessage                         `json:"jira_saved_views"`
		JiraDefaultViewID                 string                                  `json:"jira_default_view_id"`
		JiraTaskPresets                   json.RawMessage                         `json:"jira_task_presets"`
		GitHubSavedPresets                json.RawMessage                         `json:"github_saved_presets"`
		GitHubDefaultQueryPresets         json.RawMessage                         `json:"github_default_query_presets"`
		GitLabSavedPresets                json.RawMessage                         `json:"gitlab_saved_presets"`
		DefaultUtilityAgentID             string                                  `json:"default_utility_agent_id"`
		DefaultUtilityModel               string                                  `json:"default_utility_model"`
		DefaultUtilityAgentProfileID      string                                  `json:"default_utility_agent_profile_id"`
		KeyboardShortcuts                 map[string]interface{}                  `json:"keyboard_shortcuts"`
		TerminalLinkBehavior              string                                  `json:"terminal_link_behavior"`
		TerminalFontFamily                string                                  `json:"terminal_font_family"`
		TerminalFontSize                  int                                     `json:"terminal_font_size"`
		ChangesPanelLayout                string                                  `json:"changes_panel_layout"`
		LastSeenDisplay                   json.RawMessage                         `json:"last_seen_display"`
		MessageTimeDisplay                json.RawMessage                         `json:"message_time_display"`
		AgentTabCloseBehavior             json.RawMessage                         `json:"agent_tab_close_behavior"`
		SystemMetricsDisplay              models.SystemMetricsDisplaySettings     `json:"system_metrics_display"`
		AppStatusBarEnabled               *bool                                   `json:"app_status_bar_enabled"`
		SidebarFastActionsEnabled         *bool                                   `json:"sidebar_fast_actions_enabled"`
		SidebarNewTaskStyle               string                                  `json:"sidebar_new_task_style"`
		SidebarHoverEnabled               *bool                                   `json:"sidebar_hover_enabled"`
		SidebarHoverDelayMs               json.RawMessage                         `json:"sidebar_hover_delay_ms"`
		ResolveSessionHostnames           *bool                                   `json:"resolve_session_hostnames"`
		AppStatusBarOrder                 models.AppStatusBarOrder                `json:"app_status_bar_order"`
		QuickChatTabOrderByWorkspace      map[string][]string                     `json:"quick_chat_tab_order_by_workspace"`
		KanbanHiddenStepIDs               json.RawMessage                         `json:"kanban_hidden_step_ids"`
		WorkflowIDsWithAutoHideEmptySteps json.RawMessage                         `json:"workflow_ids_with_auto_hide_empty_steps"`
		RepositoryPickerSort              string                                  `json:"repository_picker_sort"`
		KanbanSort                        string                                  `json:"kanban_sort"`
		KanbanPriorityFilterTokens        json.RawMessage                         `json:"kanban_priority_filter_tokens"`
	}
	if err := json.Unmarshal([]byte(settingsRaw), &payload); err != nil {
		return nil, err
	}
	settings.WorkspaceID = payload.WorkspaceID
	settings.KanbanViewMode = payload.KanbanViewMode
	settings.StartupPage = models.NormalizeStartupPage(payload.StartupPage)
	settings.WorkflowFilterID = payload.WorkflowFilterID
	settings.WorkflowFilterIDs = payload.WorkflowFilterIDs
	if len(settings.WorkflowFilterIDs) == 0 {
		settings.WorkflowFilterIDs = []string{}
		if payload.WorkflowFilterID != "" {
			settings.WorkflowFilterIDs = []string{payload.WorkflowFilterID}
		}
	}
	settings.RepositoryIDs = payload.RepositoryIDs
	if settings.RepositoryIDs == nil {
		settings.RepositoryIDs = []string{}
	}
	settings.TasksListSort = models.NormalizeTasksListSort(payload.TasksListSort)
	settings.TasksListGroup = models.NormalizeTasksListGroup(payload.TasksListGroup)
	settings.TasksListShowDetails = payload.TasksListShowDetails
	settings.InitialSetupComplete = payload.InitialSetupComplete
	settings.PreferredShell = payload.PreferredShell
	settings.DefaultEditorID = payload.DefaultEditorID
	settings.EnablePreviewOnClick = payload.EnablePreviewOnClick
	settings.EscapeCancelsAgent = payload.EscapeCancelsAgent
	if payload.ChatSubmitKey != "" {
		settings.ChatSubmitKey = payload.ChatSubmitKey
	}
	if payload.ReviewAutoMarkOnScroll != nil {
		settings.ReviewAutoMarkOnScroll = *payload.ReviewAutoMarkOnScroll
	}
	settings.ChangesPanelShowIgnored = payload.ChangesPanelShowIgnored
	if payload.FilesPanelShowIgnored != nil {
		settings.FilesPanelShowIgnored = *payload.FilesPanelShowIgnored
	}
	if payload.ConfirmTaskArchive != nil {
		settings.ConfirmTaskArchive = *payload.ConfirmTaskArchive
	}
	if payload.PreventAutoStartAgentOnOpen != nil {
		settings.PreventAutoStartAgentOnOpen = *payload.PreventAutoStartAgentOnOpen
	}
	if payload.UnreadDivider != nil {
		settings.UnreadDivider = *payload.UnreadDivider
	}
	if payload.UnreadTaskDot != nil {
		settings.UnreadTaskDot = *payload.UnreadTaskDot
	}
	settings.ShowMediumPriorityIcon = payload.ShowMediumPriorityIcon
	var dotHideDelay *int
	if json.Unmarshal(payload.UnreadTaskDotHideDelaySeconds, &dotHideDelay) == nil && dotHideDelay != nil &&
		models.ValidUnreadTaskDotHideDelaySeconds(*dotHideDelay) {
		settings.UnreadTaskDotHideDelaySeconds = *dotHideDelay
	}
	if payload.AgentGeneratedTaskTitles != nil {
		settings.AgentGeneratedTaskTitles = *payload.AgentGeneratedTaskTitles
	}
	if payload.PromptSuggestions != nil {
		settings.PromptSuggestions = *payload.PromptSuggestions
	}
	if payload.AutoFocusNewTasks != nil {
		settings.AutoFocusNewTasks = *payload.AutoFocusNewTasks
	}
	settings.MCPTaskAgentProfileDefault = models.NormalizeMCPTaskAgentProfileDefault(payload.MCPTaskAgentProfileDefault)
	if payload.ShowAnchoredPromptBar != nil {
		settings.ShowAnchoredPromptBar = *payload.ShowAnchoredPromptBar
	}
	if payload.ShowScrollToLastPrompt != nil {
		settings.ShowScrollToLastPrompt = *payload.ShowScrollToLastPrompt
	}
	if payload.ShowScrollToStart != nil {
		settings.ShowScrollToStart = *payload.ShowScrollToStart
	}
	if payload.ShowTranscriptAutoScrollControl != nil {
		settings.ShowTranscriptAutoScrollControl = *payload.ShowTranscriptAutoScrollControl
	}
	if payload.ShowTodoListPanel != nil {
		settings.ShowTodoListPanel = *payload.ShowTodoListPanel
	}
	if payload.ShowTodoListPanelOnlyWhenNotEmpty != nil {
		settings.ShowTodoListPanelOnlyWhenNotEmpty = *payload.ShowTodoListPanelOnlyWhenNotEmpty
	}
	if payload.ShowTurnChangedFiles != nil {
		settings.ShowTurnChangedFiles = *payload.ShowTurnChangedFiles
	}
	if payload.ShowReleaseNotification != nil {
		settings.ShowReleaseNotification = *payload.ShowReleaseNotification
	}
	settings.ReleaseNotesLastSeenVersion = payload.ReleaseNotesLastSeenVersion
	settings.LspAutoStartLanguages = payload.LspAutoStartLanguages
	if settings.LspAutoStartLanguages == nil {
		settings.LspAutoStartLanguages = []string{}
	}
	settings.LspAutoInstallLanguages = payload.LspAutoInstallLanguages
	if settings.LspAutoInstallLanguages == nil {
		settings.LspAutoInstallLanguages = []string{}
	}
	settings.LspServerConfigs = payload.LspServerConfigs
	if settings.LspServerConfigs == nil {
		settings.LspServerConfigs = map[string]map[string]interface{}{}
	}
	settings.MarkdownPreviewWidth = models.NormalizeMarkdownPreviewWidth(payload.MarkdownPreviewWidth)
	if payload.MarkdownPreviewByDefault != nil {
		settings.MarkdownPreviewByDefault = *payload.MarkdownPreviewByDefault
	}
	settings.LspStatusLocation = models.NormalizeLspStatusLocation(payload.LspStatusLocation)
	settings.SavedLayouts = payload.SavedLayouts
	if settings.SavedLayouts == nil {
		settings.SavedLayouts = []models.SavedLayout{}
	}
	if len(payload.SidebarViews) > 0 {
		if err := json.Unmarshal(payload.SidebarViews, &settings.SidebarViews); err != nil {
			return nil, err
		}
		if settings.SidebarViews == nil {
			settings.SidebarViews = []models.SidebarView{}
		}
	}
	if len(payload.SidebarActiveViewID) > 0 {
		var activeViewID *string
		if err := json.Unmarshal(payload.SidebarActiveViewID, &activeViewID); err != nil {
			return nil, err
		}
		if activeViewID == nil {
			settings.SidebarActiveViewID = ""
		} else {
			settings.SidebarActiveViewID = *activeViewID
		}
	}
	settings.SidebarViewsByWorkspace = payload.SidebarViewsByWorkspace
	settings.SidebarLayoutsByWorkspace = payload.SidebarLayoutsByWorkspace
	if payload.OfficeTaskFiltersByWorkspace != nil {
		settings.OfficeTaskFiltersByWorkspace = payload.OfficeTaskFiltersByWorkspace
	}
	if settings.SidebarLayoutsByWorkspace == nil {
		settings.SidebarLayoutsByWorkspace = map[string]models.SidebarLayout{}
	}
	settings.SidebarWorkspaceVersion = payload.SidebarWorkspaceVersion
	settings.SidebarDraft = payload.SidebarDraft
	if len(payload.ThreadViews) > 0 {
		threadViews, err := decodeStoredThreadViews(payload.ThreadViews)
		if err != nil {
			return nil, err
		}
		if len(threadViews) > 0 {
			settings.ThreadViews = threadViews
		} else {
			settings.ThreadViews = DefaultThreadViews()
		}
	}
	if len(payload.ThreadActiveViewID) > 0 {
		var activeViewID *string
		if err := json.Unmarshal(payload.ThreadActiveViewID, &activeViewID); err != nil {
			return nil, err
		}
		if activeViewID != nil {
			settings.ThreadActiveViewID = *activeViewID
		}
	}
	if !threadViewIDExists(settings.ThreadViews, settings.ThreadActiveViewID) {
		if len(settings.ThreadViews) == 0 {
			settings.ThreadViews = DefaultThreadViews()
		}
		settings.ThreadActiveViewID = settings.ThreadViews[0].ID
	}
	threadDraft, err := decodeStoredThreadDraft(payload.ThreadViewDraft)
	if err != nil {
		return nil, err
	}
	settings.ThreadViewDraft = threadDraft
	settings.SidebarTaskPrefs = normalizeSidebarTaskPrefs(payload.SidebarTaskPrefs)
	settings.SidebarTaskColorAutomation = decodeSidebarTaskColorAutomation(payload.SidebarTaskColorAutomation)
	settings.SidebarTaskColors = decodeSidebarTaskColors(payload.SidebarTaskColors)
	settings.TaskCreateLastUsed = payload.TaskCreateLastUsed
	settings.QuickChatLastUsedByWorkspace = payload.QuickChatLastUsedByWorkspace
	if settings.QuickChatLastUsedByWorkspace == nil {
		settings.QuickChatLastUsedByWorkspace = map[string]models.QuickChatLastUsed{}
	}
	settings.JiraSavedViews = payload.JiraSavedViews
	settings.JiraDefaultViewID = payload.JiraDefaultViewID
	settings.JiraTaskPresets = payload.JiraTaskPresets
	settings.GitHubSavedPresets = payload.GitHubSavedPresets
	settings.GitHubDefaultQueryPresets = payload.GitHubDefaultQueryPresets
	settings.GitLabSavedPresets = payload.GitLabSavedPresets
	settings.DefaultUtilityAgentID = payload.DefaultUtilityAgentID
	settings.DefaultUtilityModel = payload.DefaultUtilityModel
	settings.DefaultUtilityAgentProfileID = payload.DefaultUtilityAgentProfileID
	settings.KeyboardShortcuts = payload.KeyboardShortcuts
	if settings.KeyboardShortcuts == nil {
		settings.KeyboardShortcuts = map[string]interface{}{}
	}
	if payload.TerminalLinkBehavior != "" {
		settings.TerminalLinkBehavior = payload.TerminalLinkBehavior
	} else {
		settings.TerminalLinkBehavior = "new_tab"
	}
	settings.TerminalFontFamily = payload.TerminalFontFamily
	settings.TerminalFontSize = payload.TerminalFontSize
	settings.SystemMetricsDisplay = payload.SystemMetricsDisplay
	if payload.SidebarFastActionsEnabled != nil {
		settings.SidebarFastActionsEnabled = *payload.SidebarFastActionsEnabled
	}
	if payload.SidebarNewTaskStyle == sidebarNewTaskStyleCompact {
		settings.SidebarNewTaskStyle = sidebarNewTaskStyleCompact
	}
	if payload.SidebarHoverEnabled != nil {
		settings.SidebarHoverEnabled = *payload.SidebarHoverEnabled
	}
	var hoverDelay *int
	if json.Unmarshal(payload.SidebarHoverDelayMs, &hoverDelay) == nil && hoverDelay != nil && *hoverDelay >= 0 && *hoverDelay <= 5000 {
		settings.SidebarHoverDelayMs = *hoverDelay
	}
	if payload.AppStatusBarEnabled != nil {
		settings.AppStatusBarEnabled = *payload.AppStatusBarEnabled
	}
	if payload.ResolveSessionHostnames != nil {
		settings.ResolveSessionHostnames = *payload.ResolveSessionHostnames
	}
	settings.AppStatusBarOrder = normalizeAppStatusBarOrder(payload.AppStatusBarOrder)
	settings.QuickChatTabOrderByWorkspace = payload.QuickChatTabOrderByWorkspace
	if settings.QuickChatTabOrderByWorkspace == nil {
		settings.QuickChatTabOrderByWorkspace = map[string][]string{}
	}
	if payload.ChangesPanelLayout == "flat" {
		settings.ChangesPanelLayout = "flat"
	} else {
		settings.ChangesPanelLayout = defaultChangesPanelLayout
	}
	settings.LastSeenDisplay = normalizeLastSeenDisplayStored(payload.LastSeenDisplay)
	settings.MessageTimeDisplay = normalizeMessageTimeDisplayStored(payload.MessageTimeDisplay)
	settings.AgentTabCloseBehavior = normalizeAgentTabCloseBehaviorStored(payload.AgentTabCloseBehavior)
	settings.KanbanHiddenStepIDs = decodeKanbanHiddenStepIDs(payload.KanbanHiddenStepIDs)
	settings.WorkflowIDsWithAutoHideEmptySteps = decodeStringIDs(payload.WorkflowIDsWithAutoHideEmptySteps)
	settings.RepositoryPickerSort = models.NormalizeRepositoryPickerSort(payload.RepositoryPickerSort)
	settings.KanbanSort = models.NormalizeKanbanSort(payload.KanbanSort)
	settings.KanbanPriorityFilterTokens = decodeKanbanPriorityFilterTokens(payload.KanbanPriorityFilterTokens)
	return settings, nil
}

// decodeSidebarTaskColorAutomation keeps one corrupt personal rule set from
// preventing the rest of user settings from loading.
func decodeSidebarTaskColorAutomation(raw json.RawMessage) models.SidebarTaskColorAutomation {
	if len(raw) == 0 || string(raw) == jsonNull {
		return models.DefaultSidebarTaskColorAutomation()
	}
	var value models.SidebarTaskColorAutomation
	if err := json.Unmarshal(raw, &value); err != nil {
		return models.DefaultSidebarTaskColorAutomation()
	}
	if err := models.ValidateSidebarTaskColorAutomation(value); err != nil {
		return models.DefaultSidebarTaskColorAutomation()
	}
	if value.Rules == nil {
		value.Rules = []models.SidebarTaskColorRule{}
	}
	return value
}

func decodeStringIDs(raw json.RawMessage) []string {
	if len(raw) == 0 || string(raw) == jsonNull {
		return []string{}
	}
	var ids []string
	if err := json.Unmarshal(raw, &ids); err != nil || ids == nil {
		return []string{}
	}
	return ids
}

// normalizeLastSeenDisplayStored maps a stored JSON value to the canonical
// display mode: only a string exactly equal to "relative" is accepted. Every
// other JSON type (number, object, boolean, null) and every other string
// coerces to "absolute", so a hand-edited blob can never fail the settings
// read or produce a broken column.
func normalizeLastSeenDisplayStored(raw json.RawMessage) string {
	if len(raw) == 0 {
		return models.LastSeenDisplayAbsolute
	}
	var value string
	if err := json.Unmarshal(raw, &value); err != nil {
		return models.LastSeenDisplayAbsolute
	}
	return models.NormalizeLastSeenDisplay(value)
}
func normalizeMessageTimeDisplayStored(raw json.RawMessage) string {
	if len(raw) == 0 {
		return models.MessageTimeDisplayRelative
	}
	var value string
	if err := json.Unmarshal(raw, &value); err != nil {
		return models.MessageTimeDisplayRelative
	}
	return models.NormalizeMessageTimeDisplay(value)
}

func normalizeAgentTabCloseBehaviorStored(raw json.RawMessage) string {
	if len(raw) == 0 {
		return models.AgentTabCloseBehaviorDeleteSession
	}
	var value string
	if err := json.Unmarshal(raw, &value); err != nil {
		return models.AgentTabCloseBehaviorDeleteSession
	}
	return models.NormalizeAgentTabCloseBehavior(value)
}

// decodeKanbanHiddenStepIDs parses the persisted per-workflow hidden-step-id
// map, defaulting to an empty map on a missing or malformed value instead of
// failing the whole settings read. Unlike most structured settings fields,
// this one is decoded as json.RawMessage in the payload struct specifically
// so a corrupt value here can't block every other setting from loading — the
// spec requires this field to fall back to "nothing hidden" on corruption,
// not to take the rest of the user's settings down with it.
func decodeKanbanHiddenStepIDs(raw json.RawMessage) map[string][]string {
	if len(raw) == 0 {
		return map[string][]string{}
	}
	var decoded map[string][]string
	if err := json.Unmarshal(raw, &decoded); err != nil || decoded == nil {
		return map[string][]string{}
	}
	return decoded
}

// decodeKanbanPriorityFilterTokens parses the persisted priority filter
// selection, resolving to the empty selection rather than failing the read
// when the stored value is not a list at all (missing, null, a bare string)
// or when it was written before this capability normalized on write. A
// member outside the four priority tokens is dropped rather than retained,
// covering a row written directly or before write-side validation existed.
// Each element is decoded independently so one non-string member (also only
// reachable via a row written directly) discards just that member instead of
// the whole list.
func decodeKanbanPriorityFilterTokens(raw json.RawMessage) []string {
	if len(raw) == 0 || string(raw) == "null" {
		return []string{}
	}
	var rawTokens []json.RawMessage
	if err := json.Unmarshal(raw, &rawTokens); err != nil || rawTokens == nil {
		return []string{}
	}
	valid := make([]string, 0, len(rawTokens))
	for _, rawToken := range rawTokens {
		var token string
		if err := json.Unmarshal(rawToken, &token); err != nil {
			continue
		}
		trimmed := strings.TrimSpace(token)
		if models.IsValidKanbanPriorityFilterToken(trimmed) {
			valid = append(valid, trimmed)
		}
	}
	return valid
}

// normalizeSidebarTaskPrefs defaults nil sidebar task pref collections so the
// stored JSON never carries null.
func normalizeSidebarTaskPrefs(prefs models.SidebarTaskPrefs) models.SidebarTaskPrefs {
	if prefs.PinnedTaskIDs == nil {
		prefs.PinnedTaskIDs = []string{}
	}
	if prefs.OrderedTaskIDs == nil {
		prefs.OrderedTaskIDs = []string{}
	}
	if prefs.SubtaskOrderByParentID == nil {
		prefs.SubtaskOrderByParentID = map[string][]string{}
	}
	return prefs
}

// CloneStringSliceMap copies a per-workspace string-list map before it is
// encoded or assigned so callers cannot mutate the settings model through the
// payload.
func CloneStringSliceMap(source map[string][]string) map[string][]string {
	if source == nil {
		return map[string][]string{}
	}
	clone := make(map[string][]string, len(source))
	for key, values := range source {
		clone[key] = append([]string{}, values...)
	}
	return clone
}

// normalizeAppStatusBarOrder defaults nil status bar item lists so the stored
// JSON never carries null.
func normalizeAppStatusBarOrder(order models.AppStatusBarOrder) models.AppStatusBarOrder {
	if order.LeftItemIDs == nil {
		order.LeftItemIDs = []string{}
	}
	if order.RightItemIDs == nil {
		order.RightItemIDs = []string{}
	}
	return order
}
