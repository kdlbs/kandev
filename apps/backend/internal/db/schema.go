package db

import (
	"context"
	"database/sql"
	"encoding/json"
	"slices"
	"sort"
	"strings"
)

// SchemaQuerier is the subset of sqlx database and transaction methods used
// by the portable schema probes.
type SchemaQuerier interface {
	DriverName() string
	Query(string, ...any) (*sql.Rows, error)
	QueryRow(string, ...any) *sql.Row
	Rebind(string) string
}

// ContextSchemaQuerier is the context-aware subset used by probes that must
// stop when their caller's deadline expires.
type ContextSchemaQuerier interface {
	SchemaQuerier
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

// TableExists reports whether table exists in the active database schema.
// Missing tables are reported as false without an error.
func TableExists(conn SchemaQuerier, table string) (bool, error) {
	return scanTableExists(tableExistsQuery(conn), table, func(query string, args ...any) *sql.Row {
		return conn.QueryRow(query, args...)
	}, conn.Rebind)
}

// TableExistsContext is the deadline-aware form of TableExists.
func TableExistsContext(ctx context.Context, conn ContextSchemaQuerier, table string) (bool, error) {
	return scanTableExists(tableExistsQuery(conn), table, func(query string, args ...any) *sql.Row {
		return conn.QueryRowContext(ctx, query, args...)
	}, conn.Rebind)
}

func tableExistsQuery(conn SchemaQuerier) string {
	if isPostgresSchema(conn) {
		return `SELECT EXISTS (
			SELECT 1 FROM information_schema.tables
			WHERE table_schema = current_schema() AND table_name = ?
		)`
	}
	return `SELECT EXISTS (
		SELECT 1 FROM sqlite_master
		WHERE type = 'table' AND name = ?
	)`
}

func scanTableExists(query, table string, queryRow func(string, ...any) *sql.Row, rebind func(string) string) (bool, error) {
	var exists bool
	if err := queryRow(rebind(query), table).Scan(&exists); err != nil {
		return false, err
	}
	return exists, nil
}

// TableColumns returns the column names declared by table. An absent table is
// reported as an empty map without an error.
func TableColumns(conn SchemaQuerier, table string) (map[string]bool, error) {
	query := `SELECT column_name
		FROM information_schema.columns
		WHERE table_schema = current_schema() AND table_name = ?
		ORDER BY ordinal_position`
	if !isPostgresSchema(conn) {
		query = `SELECT name FROM pragma_table_info(?) ORDER BY cid`
	}

	rows, err := conn.Query(conn.Rebind(query), table)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	columns := make(map[string]bool)
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		columns[name] = true
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return columns, nil
}

// ColumnExists reports whether table declares column. Missing tables and
// columns are reported as false without an error.
func ColumnExists(conn SchemaQuerier, table, column string) (bool, error) {
	columns, err := TableColumns(conn, table)
	if err != nil {
		return false, err
	}
	return columns[column], nil
}

// ColumnExistsContext is the cancellation-aware form of ColumnExists. It uses
// a point-existence query instead of loading every column name, which keeps
// startup schema probes bounded even on a wide catalog.
func ColumnExistsContext(ctx context.Context, conn ContextSchemaQuerier, table, column string) (bool, error) {
	query := `SELECT EXISTS (
		SELECT 1 FROM information_schema.columns
		WHERE table_schema = current_schema() AND table_name = ? AND column_name = ?
	)`
	if !isPostgresSchema(conn) {
		query = `SELECT EXISTS (
			SELECT 1 FROM pragma_table_info(?) WHERE name = ?
		)`
	}
	var exists bool
	if err := conn.QueryRowContext(ctx, conn.Rebind(query), table, column).Scan(&exists); err != nil {
		return false, err
	}
	return exists, nil
}

// IndexExistsContext reports whether index exists in the active database
// schema. Missing indexes are reported as false without an error.
func IndexExistsContext(ctx context.Context, conn ContextSchemaQuerier, index string) (bool, error) {
	query := `SELECT EXISTS (
		SELECT 1 FROM pg_indexes
		WHERE schemaname = current_schema() AND indexname = ?
	)`
	if !isPostgresSchema(conn) {
		query = `SELECT EXISTS (
			SELECT 1 FROM sqlite_master
			WHERE type = 'index' AND name = ?
		)`
	}
	var exists bool
	if err := conn.QueryRowContext(ctx, conn.Rebind(query), index).Scan(&exists); err != nil {
		return false, err
	}
	return exists, nil
}

// IndexDefinitionContext returns the index DDL in the active database schema.
// A missing index returns an empty definition.
func IndexDefinitionContext(ctx context.Context, conn ContextSchemaQuerier, index string) (string, error) {
	query := `SELECT indexdef FROM pg_indexes WHERE schemaname = current_schema() AND indexname = ?`
	if !isPostgresSchema(conn) {
		query = `SELECT sql FROM sqlite_master WHERE type = 'index' AND name = ?`
	}
	var definition string
	err := conn.QueryRowContext(ctx, conn.Rebind(query), index).Scan(&definition)
	if err == sql.ErrNoRows {
		return "", nil
	}
	return definition, err
}

// PlainIndexMatchesContext checks an entire, usable index on the specified
// table. Expressions, partial indexes and included columns cannot substitute
// for the ordered key columns.
func PlainIndexMatchesContext(ctx context.Context, conn ContextSchemaQuerier, table, index string, unique bool, columns ...string) (bool, error) {
	query := `SELECT json_agg(a.attname ORDER BY k.ord)
		FROM pg_index i
		JOIN pg_class t ON t.oid = i.indrelid
		JOIN pg_namespace n ON n.oid = t.relnamespace
		JOIN pg_class x ON x.oid = i.indexrelid
		JOIN pg_am m ON m.oid = x.relam
		CROSS JOIN LATERAL unnest(i.indkey) WITH ORDINALITY AS k(num, ord)
		JOIN pg_attribute a ON a.attrelid = t.oid AND a.attnum = k.num
		WHERE n.nspname = current_schema() AND t.relname = ? AND x.relname = ?
		AND i.indisunique = ? AND i.indisvalid AND i.indisready AND i.indimmediate
		AND i.indpred IS NULL AND i.indexprs IS NULL AND i.indnatts = i.indnkeyatts
		AND m.amname = 'btree' AND 0 = ALL(i.indoption)
		GROUP BY i.indexrelid`
	if !isPostgresSchema(conn) {
		query = `SELECT json_group_array(name) FROM (
		SELECT CASE WHEN k.desc = 0 AND k.coll = 'BINARY' THEN k.name END AS name
		FROM pragma_index_list(?, 'main') AS i JOIN pragma_index_xinfo(i.name, 'main') AS k
		WHERE i.name = ? AND i."unique" = ? AND i.partial = 0 AND k.key = 1
		ORDER BY k.seqno)`
	}
	var raw []byte
	err := conn.QueryRowContext(ctx, conn.Rebind(query), table, index, unique).Scan(&raw)
	if err == sql.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	var actual []string
	if err := json.Unmarshal(raw, &actual); err != nil {
		return false, err
	}
	return slices.Equal(actual, columns), nil
}

func isPostgresSchema(conn SchemaQuerier) bool {
	return conn.DriverName() == "pgx"
}

// ColumnSchema describes one declared table column for schema validation.
type ColumnSchema struct {
	Name            string
	Type            string
	Nullable        bool
	Default         string
	PrimaryKeyOrder int
}

// TableSchemaContext returns the declared columns and primary key order for a
// table. Missing tables return an empty slice without an error.
func TableSchemaContext(ctx context.Context, conn ContextSchemaQuerier, table string) ([]ColumnSchema, error) {
	if isPostgresSchema(conn) {
		return postgresTableSchema(ctx, conn, table)
	}
	rows, err := conn.Query(`PRAGMA table_info("` + strings.ReplaceAll(table, `"`, `""`) + `")`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []ColumnSchema
	for rows.Next() {
		var cid int
		var name, columnType string
		var notNull, pk int
		var defaultValue sql.NullString
		if err := rows.Scan(&cid, &name, &columnType, &notNull, &defaultValue, &pk); err != nil {
			return nil, err
		}
		out = append(out, ColumnSchema{
			Name: name, Type: columnType, Nullable: notNull == 0,
			Default: defaultValue.String, PrimaryKeyOrder: pk,
		})
	}
	return out, rows.Err()
}

func postgresTableSchema(ctx context.Context, conn ContextSchemaQuerier, table string) ([]ColumnSchema, error) {
	rows, err := conn.Query(conn.Rebind(`SELECT column_name, data_type, is_nullable, column_default
		FROM information_schema.columns
		WHERE table_schema = current_schema() AND table_name = ?
		ORDER BY ordinal_position`), table)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []ColumnSchema
	for rows.Next() {
		var name, dataType, nullable string
		var defaultValue sql.NullString
		if err := rows.Scan(&name, &dataType, &nullable, &defaultValue); err != nil {
			return nil, err
		}
		out = append(out, ColumnSchema{Name: name, Type: dataType, Nullable: nullable == "YES", Default: defaultValue.String})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	pkRows, err := conn.Query(conn.Rebind(`SELECT kcu.column_name, kcu.ordinal_position
		FROM information_schema.table_constraints tc
		JOIN information_schema.key_column_usage kcu
		  ON kcu.constraint_schema = tc.constraint_schema
		 AND kcu.constraint_name = tc.constraint_name
		 AND kcu.table_schema = tc.table_schema
		 AND kcu.table_name = tc.table_name
		WHERE tc.table_schema = current_schema() AND tc.table_name = ?
		  AND tc.constraint_type = 'PRIMARY KEY'
		ORDER BY kcu.ordinal_position`), table)
	if err != nil {
		return nil, err
	}
	defer func() { _ = pkRows.Close() }()
	positions := map[string]int{}
	for pkRows.Next() {
		var name string
		var order int
		if err := pkRows.Scan(&name, &order); err != nil {
			return nil, err
		}
		positions[name] = order
	}
	if err := pkRows.Err(); err != nil {
		return nil, err
	}
	for index := range out {
		out[index].PrimaryKeyOrder = positions[out[index].Name]
	}
	return out, nil
}

// ForeignKeySchema describes one declared foreign key constraint.
type ForeignKeySchema struct {
	Columns           []string
	ReferencedTable   string
	ReferencedColumns []string
	OnDelete          string
}

// ForeignKeysContext returns foreign keys declared on table, normalized to
// the SQLite/PostgreSQL common shape.
func ForeignKeysContext(ctx context.Context, conn ContextSchemaQuerier, table string) ([]ForeignKeySchema, error) {
	if isPostgresSchema(conn) {
		return postgresForeignKeys(ctx, conn, table)
	}
	rows, err := conn.Query(`PRAGMA foreign_key_list("` + strings.ReplaceAll(table, `"`, `""`) + `")`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	type keyRow struct {
		seq   int
		table string
		from  string
		to    string
		onDel string
	}
	grouped := map[int][]keyRow{}
	var ids []int
	for rows.Next() {
		var id, seq int
		var refTable, from, to, onUpdate, onDelete, match string
		if err := rows.Scan(&id, &seq, &refTable, &from, &to, &onUpdate, &onDelete, &match); err != nil {
			return nil, err
		}
		if _, ok := grouped[id]; !ok {
			ids = append(ids, id)
		}
		grouped[id] = append(grouped[id], keyRow{seq: seq, table: refTable, from: from, to: to, onDel: onDelete})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := make([]ForeignKeySchema, 0, len(ids))
	for _, id := range ids {
		parts := grouped[id]
		sort.Slice(parts, func(i, j int) bool { return parts[i].seq < parts[j].seq })
		key := ForeignKeySchema{ReferencedTable: parts[0].table, OnDelete: strings.ToUpper(parts[0].onDel)}
		for _, part := range parts {
			key.Columns = append(key.Columns, part.from)
			key.ReferencedColumns = append(key.ReferencedColumns, part.to)
		}
		out = append(out, key)
	}
	return out, nil
}

func postgresForeignKeys(ctx context.Context, conn ContextSchemaQuerier, table string) ([]ForeignKeySchema, error) {
	rows, err := conn.Query(conn.Rebind(`SELECT c.conname::text, src.attname::text, ref_rel.relname::text,
		ref_att.attname::text,
		CASE c.confdeltype
			WHEN 'a' THEN 'NO ACTION'
			WHEN 'r' THEN 'RESTRICT'
			WHEN 'c' THEN 'CASCADE'
			WHEN 'n' THEN 'SET NULL'
			WHEN 'd' THEN 'SET DEFAULT'
			ELSE c.confdeltype::text
		END
		FROM pg_constraint c
		JOIN pg_class src_rel ON src_rel.oid = c.conrelid
		JOIN pg_namespace src_ns ON src_ns.oid = src_rel.relnamespace
		JOIN LATERAL unnest(c.conkey) WITH ORDINALITY AS src_key(attnum, ord) ON TRUE
		JOIN pg_attribute src ON src.attrelid = c.conrelid AND src.attnum = src_key.attnum
		JOIN pg_class ref_rel ON ref_rel.oid = c.confrelid
		JOIN LATERAL unnest(c.confkey) WITH ORDINALITY AS ref_key(attnum, ord) ON ref_key.ord = src_key.ord
		JOIN pg_attribute ref_att ON ref_att.attrelid = c.confrelid AND ref_att.attnum = ref_key.attnum
		WHERE src_ns.nspname = current_schema() AND src_rel.relname::text = ? AND c.contype = 'f'
		ORDER BY c.conname, src_key.ord`), table)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	byName := map[string]*ForeignKeySchema{}
	var names []string
	for rows.Next() {
		var constraint, column, refTable, refColumn, deleteRule string
		if err := rows.Scan(&constraint, &column, &refTable, &refColumn, &deleteRule); err != nil {
			return nil, err
		}
		key, ok := byName[constraint]
		if !ok {
			key = &ForeignKeySchema{ReferencedTable: refTable, OnDelete: strings.ToUpper(strings.TrimSpace(deleteRule))}
			byName[constraint] = key
			names = append(names, constraint)
		}
		key.Columns = append(key.Columns, column)
		key.ReferencedColumns = append(key.ReferencedColumns, refColumn)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := make([]ForeignKeySchema, 0, len(names))
	for _, name := range names {
		out = append(out, *byName[name])
	}
	return out, nil
}
