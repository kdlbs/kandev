package db

import (
	"context"
	"strings"
)

// TableCheckDefinitionsContext returns the expression of every CHECK
// constraint declared on a table in the active database schema. PostgreSQL
// reports the normalized definition of each constraint. SQLite reports the
// parenthesized body of each CHECK clause in the stored CREATE TABLE text.
func TableCheckDefinitionsContext(ctx context.Context, conn ContextSchemaQuerier, table string) ([]string, error) {
	if isPostgresSchema(conn) {
		return postgresCheckDefinitions(conn, table)
	}
	var tableSQL string
	if err := conn.QueryRowContext(ctx, conn.Rebind(
		`SELECT sql FROM sqlite_master WHERE type = 'table' AND name = ?`), table).Scan(&tableSQL); err != nil {
		return nil, err
	}
	return sqliteCheckClauses(tableSQL), nil
}

func postgresCheckDefinitions(conn ContextSchemaQuerier, table string) ([]string, error) {
	rows, err := conn.Query(conn.Rebind(`SELECT pg_get_constraintdef(c.oid)
		FROM pg_constraint c
		JOIN pg_class r ON r.oid = c.conrelid
		JOIN pg_namespace n ON n.oid = r.relnamespace
		WHERE n.nspname = current_schema() AND r.relname::text = ? AND c.contype = 'c'`), table)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var definitions []string
	for rows.Next() {
		var definition string
		if err := rows.Scan(&definition); err != nil {
			return nil, err
		}
		definitions = append(definitions, definition)
	}
	return definitions, rows.Err()
}

// sqliteCheckClauses extracts the parenthesized body of every CHECK clause in
// a CREATE TABLE statement.
func sqliteCheckClauses(tableSQL string) []string {
	lower := strings.ToLower(tableSQL)
	var out []string
	for from := 0; ; {
		at := strings.Index(lower[from:], "check")
		if at < 0 {
			return out
		}
		start := from + at + len("check")
		from = start
		open := strings.IndexFunc(lower[start:], func(r rune) bool { return r != ' ' && r != '\n' && r != '\t' })
		if open < 0 || lower[start+open] != '(' {
			continue
		}
		depth := 0
		for i := start + open; i < len(tableSQL); i++ {
			switch tableSQL[i] {
			case '(':
				depth++
			case ')':
				depth--
			}
			if depth == 0 {
				out = append(out, tableSQL[start+open+1:i])
				from = i
				break
			}
		}
	}
}

// MatchesColumnCheck recognizes the complete SQLite expression or PostgreSQL
// catalog rendering of a numeric comparison or an ordered list of text values.
func MatchesColumnCheck(definition, column, operator string, values []string) bool {
	if len(values) == 0 {
		return false
	}
	var sqlite, postgres string
	if operator == "IN" {
		sqlite = column + " IN ('" + strings.Join(values, "', '") + "')"
		postgres = column + " = ANY (ARRAY['" + strings.Join(values, "'::text, '") + "'::text])"
	} else {
		sqlite = column + " " + operator + " " + values[0]
		postgres = sqlite
	}
	return definition == sqlite || definition == "CHECK (("+postgres+"))"
}
