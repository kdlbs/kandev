package backendapp

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/require"
)

type ssoCellValue struct {
	Kind  string `json:"kind"`
	Value string `json:"value"`
}

type ssoTableData struct {
	Columns      []string              `json:"columns"`
	ColumnSchema []ssoColumnSchema     `json:"column_schema"`
	Indexes      []ssoIndexSchema      `json:"indexes"`
	ForeignKeys  []ssoForeignKeySchema `json:"foreign_keys"`
	Rows         [][]ssoCellValue      `json:"rows"`
}

type ssoColumnSchema struct {
	Name            string `json:"name" db:"name"`
	Type            string `json:"type" db:"column_type"`
	Nullable        bool   `json:"nullable" db:"nullable"`
	Default         string `json:"default" db:"column_default"`
	HasDefault      bool   `json:"has_default" db:"has_default"`
	PrimaryKeyOrder int    `json:"primary_key_order" db:"primary_key_order"`
}

type ssoIndexSchema struct {
	Name       string `json:"name" db:"name"`
	Definition string `json:"definition" db:"definition"`
	Unique     bool   `json:"unique" db:"is_unique"`
	Partial    bool   `json:"partial" db:"is_partial"`
}

type ssoForeignKeySchema struct {
	Name              string   `json:"name" db:"name"`
	Columns           []string `json:"columns" db:"columns"`
	ReferencedTable   string   `json:"referenced_table" db:"referenced_table"`
	ReferencedColumns []string `json:"referenced_columns" db:"referenced_columns"`
	OnUpdate          string   `json:"on_update" db:"on_update"`
	OnDelete          string   `json:"on_delete" db:"on_delete"`
	Match             string   `json:"match" db:"match"`
}

type ssoSnapshot struct {
	Modes  map[string]os.FileMode  `json:"-"`
	Engine string                  `json:"engine"`
	Tables map[string]ssoTableData `json:"tables"`
	Files  map[string]string       `json:"-"`
	Data   map[string][]byte       `json:"-"`
}

func (target *ssoUpgradeTarget) snapshot(t *testing.T) *ssoSnapshot {
	t.Helper()
	raw := target.rawDB(t)
	snapshot, err := ssoDumpDatabase(t.Context(), raw, target.engine)
	require.NoError(t, err)
	files, err := ssoCaptureFiles(target.home)
	require.NoError(t, err)
	snapshot.Files = files
	require.NoError(t, snapshot.capturePayloads(target.home))
	return snapshot
}

func (target *ssoUpgradeTarget) assertSchemaVersion(t *testing.T, want string) {
	t.Helper()
	require.Equal(t, want, target.schemaVersion(t), "completed schema version")
}

func (target *ssoUpgradeTarget) waitForBackupRollover(t *testing.T, revision string) {
	t.Helper()
	if target.engine != "sqlite" {
		return
	}
	backupDir := filepath.Join(target.home, "data", "backups")
	entries, err := os.ReadDir(backupDir)
	require.NoError(t, err)
	prefix := "kandev-" + revision + "-"
	var latest time.Time
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasPrefix(name, prefix) || !strings.HasSuffix(name, ".db") {
			continue
		}
		stamp := strings.TrimSuffix(strings.TrimPrefix(name, prefix), ".db")
		created, err := time.ParseInLocation("20060102T150405Z", stamp, time.UTC)
		require.NoError(t, err, "parse backup timestamp %q", name)
		if created.After(latest) {
			latest = created
		}
	}
	require.False(t, latest.IsZero(), "expected a prior-version pre-migration backup")
	deadline := latest.Add(time.Second + 25*time.Millisecond)
	if wait := time.Until(deadline); wait > 0 {
		timer := time.NewTimer(wait)
		defer timer.Stop()
		select {
		case <-timer.C:
		case <-t.Context().Done():
			t.Fatalf("waiting for SQLite backup timestamp rollover: %v", t.Context().Err())
		}
	}
}

func (target *ssoUpgradeTarget) schemaVersion(t *testing.T) string {
	t.Helper()
	raw := target.rawDB(t)
	var count int
	require.NoError(t, raw.Get(&count, raw.Rebind(`SELECT COUNT(*) FROM kandev_meta WHERE key = ?`), "kandev_version"))
	require.Equal(t, 1, count, "schema version marker count")
	var got string
	require.NoError(t, raw.Get(&got, raw.Rebind(`SELECT value FROM kandev_meta WHERE key = ?`), "kandev_version"))
	return got
}

func (h *ssoUpgradeHarness) restoreSnapshot(t *testing.T, target *ssoUpgradeTarget, cell ssoUpgradeCell, snapshot *ssoSnapshot) {
	t.Helper()
	target.applyPriorSchema(t)
	target.seedPriorSchemaMarkers(t)
	h.runPriorAction(t, target, cell, "snapshot")
	target.restoreSnapshotData(t, snapshot)
}

func (target *ssoUpgradeTarget) restoreSnapshot(t *testing.T, snapshot *ssoSnapshot) {
	t.Helper()
	target.applyPriorSchema(t)
	target.restoreSnapshotData(t, snapshot)
}

func (target *ssoUpgradeTarget) restoreSnapshotData(t *testing.T, snapshot *ssoSnapshot) {
	t.Helper()
	raw := target.rawDB(t)
	tableNames, err := ssoApplicationTables(t.Context(), raw, target.engine)
	require.NoError(t, err)
	expectedTables := make([]string, 0, len(snapshot.Tables))
	for table := range snapshot.Tables {
		expectedTables = append(expectedTables, table)
	}
	sort.Strings(expectedTables)
	require.Equal(t, expectedTables, tableNames, "prior runtime schema must match the captured snapshot")
	if target.engine == "sqlite" {
		_, err = raw.Exec(`PRAGMA foreign_keys = OFF`)
		require.NoError(t, err)
	}
	tx, err := raw.BeginTxx(t.Context(), nil)
	require.NoError(t, err)
	defer func() { _ = tx.Rollback() }()
	var triggers []struct {
		Name string `db:"name"`
		SQL  string `db:"sql"`
	}
	if target.engine == "sqlite" {
		require.NoError(t, tx.Select(&triggers, `SELECT name, sql FROM sqlite_master WHERE type = 'trigger' AND sql IS NOT NULL ORDER BY name`))
		for _, trigger := range triggers {
			_, err := tx.Exec(`DROP TRIGGER ` + quoteSQLIdentifier(trigger.Name))
			require.NoError(t, err)
		}
	}
	if target.engine == "postgres" {
		_, err := tx.Exec(`SET LOCAL session_replication_role = replica`)
		require.NoError(t, err)
		tables := make([]string, len(tableNames))
		for i, table := range tableNames {
			tables[i] = quoteSQLIdentifier(table)
		}
		// Hold exclusive locks through reinsertion so a finishing startup write cannot race the restore.
		_, err = tx.Exec(`TRUNCATE TABLE ` + strings.Join(tables, ", "))
		require.NoError(t, err)
	} else {
		for _, table := range tableNames {
			_, err := tx.Exec(`DELETE FROM ` + quoteSQLIdentifier(table))
			require.NoError(t, err)
		}
	}
	require.NoError(t, ssoRestoreDatabase(t.Context(), tx, snapshot))
	for _, trigger := range triggers {
		_, err := tx.Exec(trigger.SQL)
		require.NoError(t, err)
	}
	require.NoError(t, tx.Commit())
	if target.engine == "sqlite" {
		_, err := raw.Exec(`PRAGMA foreign_keys = ON`)
		require.NoError(t, err)
	}
	require.NoError(t, ssoWriteRestoredFiles(target.home, snapshot))
}

func (target *ssoUpgradeTarget) seedPriorSchemaMarkers(t *testing.T) {
	t.Helper()
	_, err := target.rawDB(t).Exec(target.rawDB(t).Rebind(`
		INSERT INTO agent_delivery_retention_state (id, format_version, updated_at)
		VALUES (?, ?, ?)
		ON CONFLICT (id) DO NOTHING`), 1, 1, ssoSeedTime())
	require.NoError(t, err)
}

func ssoDumpDatabase(ctx context.Context, raw *sqlx.DB, engine string) (*ssoSnapshot, error) {
	tableNames, err := ssoApplicationTables(ctx, raw, engine)
	if err != nil {
		return nil, err
	}
	snapshot := &ssoSnapshot{Engine: engine, Tables: make(map[string]ssoTableData, len(tableNames))}
	for _, table := range tableNames {
		data := ssoTableData{}
		data.ColumnSchema, err = ssoColumnSchemas(ctx, raw, engine, table)
		if err != nil {
			return nil, fmt.Errorf("read schema for table %s: %w", table, err)
		}
		data.Indexes, err = ssoIndexSchemas(ctx, raw, engine, table)
		if err != nil {
			return nil, fmt.Errorf("read indexes for table %s: %w", table, err)
		}
		data.ForeignKeys, err = ssoForeignKeySchemas(ctx, raw, engine, table)
		if err != nil {
			return nil, fmt.Errorf("read foreign keys for table %s: %w", table, err)
		}
		snapshot.Tables[table] = data
	}
	tx, err := raw.BeginTxx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		tx, err = raw.BeginTxx(ctx, &sql.TxOptions{ReadOnly: true})
		if err != nil {
			return nil, err
		}
	}
	defer func() { _ = tx.Rollback() }()
	for _, table := range tableNames {
		rows, err := tx.QueryxContext(ctx, `SELECT * FROM `+quoteSQLIdentifier(table))
		if err != nil {
			return nil, fmt.Errorf("dump table %s: %w", table, err)
		}
		columns, err := rows.Columns()
		if err != nil {
			_ = rows.Close()
			return nil, err
		}
		data := snapshot.Tables[table]
		data.Columns = columns
		for rows.Next() {
			values := make([]any, len(columns))
			dest := make([]any, len(columns))
			for index := range values {
				dest[index] = &values[index]
			}
			if err := rows.Scan(dest...); err != nil {
				_ = rows.Close()
				return nil, fmt.Errorf("read table %s row: %w", table, err)
			}
			encoded := make([]ssoCellValue, len(values))
			for index, value := range values {
				encoded[index], err = ssoEncodeValue(value)
				if err != nil {
					_ = rows.Close()
					return nil, fmt.Errorf("encode table %s column %s: %w", table, columns[index], err)
				}
			}
			data.Rows = append(data.Rows, encoded)
		}
		if err := rows.Err(); err != nil {
			_ = rows.Close()
			return nil, fmt.Errorf("iterate table %s: %w", table, err)
		}
		_ = rows.Close()
		xor := make([]string, len(data.Columns))
		for i := range xor {
			xor[i] = strings.ToLower(data.Columns[i])
		}
		// Keep the snapshot row order deterministic across engines.
		sort.SliceStable(data.Rows, func(i, j int) bool {
			return ssoEncodedRowKey(data.Rows[i]) < ssoEncodedRowKey(data.Rows[j])
		})
		snapshot.Tables[table] = data
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return snapshot, nil
}

func ssoColumnSchemas(ctx context.Context, raw *sqlx.DB, engine, table string) ([]ssoColumnSchema, error) {
	var columns []ssoColumnSchema
	if engine == "sqlite" {
		var rows []struct {
			CID     int            `db:"cid"`
			Name    string         `db:"name"`
			Type    string         `db:"type"`
			NotNull int            `db:"notnull"`
			Default sql.NullString `db:"dflt_value"`
			PK      int            `db:"pk"`
		}
		if err := raw.SelectContext(ctx, &rows, `PRAGMA table_info(`+quoteSQLIdentifier(table)+`)`); err != nil {
			return nil, err
		}
		for _, row := range rows {
			columns = append(columns, ssoColumnSchema{
				Name: row.Name, Type: row.Type, Nullable: row.NotNull == 0,
				Default: row.Default.String, HasDefault: row.Default.Valid, PrimaryKeyOrder: row.PK,
			})
		}
		return columns, nil
	}
	query := `SELECT a.attname AS name, format_type(a.atttypid, a.atttypmod) AS column_type,
		NOT a.attnotnull AS nullable, COALESCE(pg_get_expr(d.adbin, d.adrelid), '') AS column_default,
		d.adbin IS NOT NULL AS has_default, COALESCE(pk.ordinality, 0)::int AS primary_key_order
		FROM pg_attribute a
		LEFT JOIN pg_attrdef d ON d.adrelid = a.attrelid AND d.adnum = a.attnum
		LEFT JOIN LATERAL (
			SELECT key.ordinality
			FROM pg_index i
			CROSS JOIN LATERAL unnest(i.indkey) WITH ORDINALITY AS key(attnum, ordinality)
			WHERE i.indrelid = a.attrelid AND i.indisprimary AND key.attnum = a.attnum
		) pk ON TRUE
		WHERE a.attrelid = to_regclass(?) AND a.attnum > 0 AND NOT a.attisdropped
		ORDER BY a.attnum`
	if err := raw.SelectContext(ctx, &columns, raw.Rebind(query), `public.`+quoteSQLIdentifier(table)); err != nil {
		return nil, err
	}
	return columns, nil
}

func ssoIndexSchemas(ctx context.Context, raw *sqlx.DB, engine, table string) ([]ssoIndexSchema, error) {
	var indexes []ssoIndexSchema
	if engine == "sqlite" {
		var rows []struct {
			Sequence int    `db:"seq"`
			Name     string `db:"name"`
			Unique   int    `db:"unique"`
			Origin   string `db:"origin"`
			Partial  int    `db:"partial"`
		}
		if err := raw.SelectContext(ctx, &rows, `PRAGMA index_list(`+quoteSQLIdentifier(table)+`)`); err != nil {
			return nil, err
		}
		for _, row := range rows {
			var definition sql.NullString
			if err := raw.GetContext(ctx, &definition, `SELECT sql FROM sqlite_master WHERE type = 'index' AND name = ?`, row.Name); err != nil {
				return nil, err
			}
			indexes = append(indexes, ssoIndexSchema{
				Name: row.Name, Definition: definition.String, Unique: row.Unique != 0, Partial: row.Partial != 0,
			})
		}
		return indexes, nil
	}
	query := `SELECT indexname AS name, indexdef AS definition,
		indexdef ILIKE 'CREATE UNIQUE INDEX%' AS is_unique,
		indexdef ILIKE '% WHERE %' AS is_partial
		FROM pg_indexes WHERE schemaname = 'public' AND tablename = ? ORDER BY indexname`
	if err := raw.SelectContext(ctx, &indexes, raw.Rebind(query), table); err != nil {
		return nil, err
	}
	return indexes, nil
}

func ssoForeignKeySchemas(ctx context.Context, raw *sqlx.DB, engine, table string) ([]ssoForeignKeySchema, error) {
	var keys []ssoForeignKeySchema
	if engine == "sqlite" {
		var rows []struct {
			ID       int    `db:"id"`
			Seq      int    `db:"seq"`
			Table    string `db:"table"`
			From     string `db:"from"`
			To       string `db:"to"`
			OnUpdate string `db:"on_update"`
			OnDelete string `db:"on_delete"`
			Match    string `db:"match"`
		}
		if err := raw.SelectContext(ctx, &rows, `PRAGMA foreign_key_list(`+quoteSQLIdentifier(table)+`)`); err != nil {
			return nil, err
		}
		byID := map[int]*ssoForeignKeySchema{}
		for _, row := range rows {
			key := byID[row.ID]
			if key == nil {
				key = &ssoForeignKeySchema{ReferencedTable: row.Table, OnUpdate: row.OnUpdate, OnDelete: row.OnDelete, Match: row.Match}
				byID[row.ID] = key
				keys = append(keys, *key)
			}
			key.Columns = append(key.Columns, row.From)
			key.ReferencedColumns = append(key.ReferencedColumns, row.To)
		}
		ids := make([]int, 0, len(byID))
		for id := range byID {
			ids = append(ids, id)
		}
		sort.Ints(ids)
		keys = keys[:0]
		for _, id := range ids {
			keys = append(keys, *byID[id])
		}
		return keys, nil
	}
	var rows []struct {
		Name              string `db:"name"`
		Columns           string `db:"columns"`
		ReferencedTable   string `db:"referenced_table"`
		ReferencedColumns string `db:"referenced_columns"`
		OnUpdate          string `db:"on_update"`
		OnDelete          string `db:"on_delete"`
		Match             string `db:"match"`
	}
	query := `SELECT c.conname AS name,
		json_agg(src.attname ORDER BY source_key.ordinality)::text AS columns,
		c.confrelid::regclass::text AS referenced_table,
		json_agg(ref.attname ORDER BY source_key.ordinality)::text AS referenced_columns,
		c.confupdtype::text AS on_update, c.confdeltype::text AS on_delete, '' AS match
		FROM pg_constraint c
		CROSS JOIN LATERAL unnest(c.conkey) WITH ORDINALITY AS source_key(attnum, ordinality)
		JOIN pg_attribute src ON src.attrelid = c.conrelid AND src.attnum = source_key.attnum
		JOIN LATERAL unnest(c.confkey) WITH ORDINALITY AS target_key(attnum, ordinality)
			ON target_key.ordinality = source_key.ordinality
		JOIN pg_attribute ref ON ref.attrelid = c.confrelid AND ref.attnum = target_key.attnum
		WHERE c.conrelid = to_regclass(?) AND c.contype = 'f'
		GROUP BY c.oid, c.conname, c.confrelid, c.confupdtype, c.confdeltype ORDER BY c.conname`
	if err := raw.SelectContext(ctx, &rows, raw.Rebind(query), `public.`+quoteSQLIdentifier(table)); err != nil {
		return nil, err
	}
	for _, row := range rows {
		var columns, referencedColumns []string
		if err := json.Unmarshal([]byte(row.Columns), &columns); err != nil {
			return nil, fmt.Errorf("decode foreign key %s columns: %w", row.Name, err)
		}
		if err := json.Unmarshal([]byte(row.ReferencedColumns), &referencedColumns); err != nil {
			return nil, fmt.Errorf("decode foreign key %s referenced columns: %w", row.Name, err)
		}
		keys = append(keys, ssoForeignKeySchema{
			Name: row.Name, Columns: columns, ReferencedTable: row.ReferencedTable,
			ReferencedColumns: referencedColumns, OnUpdate: row.OnUpdate, OnDelete: row.OnDelete, Match: row.Match,
		})
	}
	return keys, nil
}

func ssoApplicationTables(ctx context.Context, raw *sqlx.DB, engine string) ([]string, error) {
	var names []string
	var err error
	if engine == "sqlite" {
		err = raw.SelectContext(ctx, &names,
			`SELECT name FROM sqlite_master WHERE type = 'table' AND name NOT LIKE 'sqlite_%' ORDER BY name`)
		if err != nil {
			return nil, err
		}
		filtered := names[:0]
		for _, name := range names {
			if strings.HasPrefix(name, "task_conversation_fts") || strings.HasPrefix(name, "tasks_fts") {
				continue
			}
			filtered = append(filtered, name)
		}
		names = filtered
	} else {
		err = raw.SelectContext(ctx, &names,
			`SELECT table_name FROM information_schema.tables WHERE table_schema = 'public' AND table_type = 'BASE TABLE' ORDER BY table_name`)
		if err != nil {
			return nil, err
		}
	}
	return names, nil
}

func quoteSQLIdentifier(name string) string {
	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
}

func ssoEncodeValue(value any) (ssoCellValue, error) {
	switch typed := value.(type) {
	case nil:
		return ssoCellValue{Kind: "nil"}, nil
	case string:
		return ssoCellValue{Kind: "string", Value: typed}, nil
	case []byte:
		if typed == nil {
			return ssoCellValue{Kind: "nil"}, nil
		}
		return ssoCellValue{Kind: "bytes", Value: base64.StdEncoding.EncodeToString(typed)}, nil
	case bool:
		return ssoCellValue{Kind: "bool", Value: strconv.FormatBool(typed)}, nil
	case int64:
		return ssoCellValue{Kind: "int", Value: strconv.FormatInt(typed, 10)}, nil
	case int32:
		return ssoCellValue{Kind: "int", Value: strconv.FormatInt(int64(typed), 10)}, nil
	case int:
		return ssoCellValue{Kind: "int", Value: strconv.Itoa(typed)}, nil
	case float64:
		return ssoCellValue{Kind: "float", Value: strconv.FormatFloat(typed, 'g', -1, 64)}, nil
	case time.Time:
		return ssoCellValue{Kind: "time", Value: typed.UTC().Format(time.RFC3339Nano)}, nil
	default:
		return ssoCellValue{}, fmt.Errorf("unsupported database value %T", value)
	}
}

func ssoDecodeValue(value ssoCellValue) (any, error) {
	switch value.Kind {
	case "nil":
		return nil, nil
	case "string":
		return value.Value, nil
	case "bytes":
		return base64.StdEncoding.DecodeString(value.Value)
	case "bool":
		return strconv.ParseBool(value.Value)
	case "int":
		return strconv.ParseInt(value.Value, 10, 64)
	case "float":
		return strconv.ParseFloat(value.Value, 64)
	case "time":
		return time.Parse(time.RFC3339Nano, value.Value)
	default:
		return nil, fmt.Errorf("unknown snapshot value kind %q", value.Kind)
	}
}

func ssoEncodedRowKey(row []ssoCellValue) string {
	encoded, _ := json.Marshal(row)
	return string(encoded)
}

func ssoRestoreDatabase(ctx context.Context, tx *sqlx.Tx, snapshot *ssoSnapshot) error {
	tables := make([]string, 0, len(snapshot.Tables))
	for table := range snapshot.Tables {
		tables = append(tables, table)
	}
	sort.Strings(tables)
	for _, table := range tables {
		data := snapshot.Tables[table]
		if len(data.Rows) == 0 {
			continue
		}
		columns := make([]string, len(data.Columns))
		placeholders := make([]string, len(data.Columns))
		for index, column := range data.Columns {
			columns[index] = quoteSQLIdentifier(column)
			placeholders[index] = "?"
		}
		query := tx.Rebind(`INSERT INTO ` + quoteSQLIdentifier(table) + ` (` + strings.Join(columns, ", ") +
			`) VALUES (` + strings.Join(placeholders, ", ") + `)`)
		for _, row := range data.Rows {
			values := make([]any, len(row))
			for index, cell := range row {
				decoded, err := ssoDecodeValue(cell)
				if err != nil {
					return fmt.Errorf("restore %s row: %w", table, err)
				}
				values[index] = decoded
			}
			if _, err := tx.ExecContext(ctx, query, values...); err != nil {
				return fmt.Errorf("restore %s row: %w", table, err)
			}
		}
	}
	return nil
}

func ssoTableDigests(snapshot *ssoSnapshot) map[string]string {
	digests := make(map[string]string, len(snapshot.Tables))
	for table, data := range snapshot.Tables {
		included := make([]int, 0, len(data.Columns))
		headers := make([]string, 0, len(data.Columns))
		for index, column := range data.Columns {
			included = append(included, index)
			headers = append(headers, column)
		}
		rows := make([]string, len(data.Rows))
		rowCount := 0
		for _, row := range data.Rows {
			if ssoIsSchemaVersionRow(table, data.Columns, row) {
				continue
			}
			projected := make([]ssoCellValue, len(included))
			for i, columnIndex := range included {
				projected[i] = row[columnIndex]
			}
			rows[rowCount] = ssoEncodedRowKey(projected)
			rowCount++
		}
		rows = rows[:rowCount]
		sort.Strings(rows)
		hash := sha256.New()
		_, _ = fmt.Fprintf(hash, "%s\x00%s\x00", table, strings.Join(headers, ","))
		for _, row := range rows {
			_, _ = fmt.Fprintf(hash, "%s\x00", row)
		}
		digests[table] = hex.EncodeToString(hash.Sum(nil))
	}
	return digests
}

func ssoIsSchemaVersionRow(table string, columns []string, row []ssoCellValue) bool {
	switch table {
	case "kandev_meta":
		for index, column := range columns {
			if column == "key" && row[index].Kind == "string" && row[index].Value == "kandev_version" {
				return true
			}
		}
		return false
	case "auth_sso_schema_version", "sso_unit_grant_schema_version":
		return len(row) == len(columns)
	default:
		return false
	}
}

func ssoOverallDigest(values map[string]string) string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	hash := sha256.New()
	for _, key := range keys {
		_, _ = fmt.Fprintf(hash, "%s=%s\n", key, values[key])
	}
	return hex.EncodeToString(hash.Sum(nil))
}

func ssoProbeDigest(report *ssoCellProbes) string {
	encoded, _ := json.Marshal(report)
	sum := sha256.Sum256(encoded)
	return hex.EncodeToString(sum[:])
}

func ssoCaptureFiles(home string) (map[string]string, error) {
	digests := make(map[string]string)
	err := filepath.WalkDir(home, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			if entry.Name() == "logs" || entry.Name() == "backups" {
				return filepath.SkipDir
			}
			return nil
		}
		rel, err := filepath.Rel(home, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if strings.HasPrefix(rel, "data/kandev.db") || strings.HasPrefix(rel, "data/kandev.db-") {
			return nil
		}
		if entry.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("unexpected symlink in upgrade home %s", rel)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		sum := sha256.Sum256(data)
		info, err := entry.Info()
		if err != nil {
			return err
		}
		digests[rel] = fmt.Sprintf("%o:%x", info.Mode().Perm(), sum)
		return nil
	})
	return digests, err
}

func (snapshot *ssoSnapshot) capturePayloads(sourceHome string) error {
	snapshot.Modes = make(map[string]os.FileMode, len(snapshot.Files))
	snapshot.Data = make(map[string][]byte, len(snapshot.Files))
	for rel := range snapshot.Files {
		data, err := os.ReadFile(filepath.Join(sourceHome, filepath.FromSlash(rel)))
		if err != nil {
			return err
		}
		info, err := os.Stat(filepath.Join(sourceHome, filepath.FromSlash(rel)))
		if err != nil {
			return err
		}
		snapshot.Modes[rel] = info.Mode().Perm()
		snapshot.Data[rel] = data
	}
	return nil
}

func ssoWriteRestoredFiles(home string, snapshot *ssoSnapshot) error {
	for rel, data := range snapshot.Data {
		path := filepath.Join(home, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			return err
		}
		if err := os.WriteFile(path, data, 0o600); err != nil {
			return err
		}
		if err := os.Chmod(path, snapshot.Modes[rel]); err != nil {
			return err
		}
	}
	return nil
}
