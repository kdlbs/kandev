package orgunit

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// unitGrantCheck is a CHECK constraint the grant schema must carry: a
// constraint over Column whose literal values are exactly Values, in order.
type unitGrantCheck struct {
	Column string
	Values []string
}

var unitGrantChecks = map[string][]unitGrantCheck{
	"sso_unit_grant_schema_version": {
		{Column: "id", Values: []string{"1"}},
	},
	"sso_unit_grants": {
		{Column: "scope_kind", Values: []string{"instance", "organization"}},
		{Column: "role", Values: []string{"viewer", "collaborator", "maintainer"}},
	},
}

var (
	checkQuotedLiteral = regexp.MustCompile(`'([^']*)'`)
	checkNumberLiteral = regexp.MustCompile(`\b\d+\b`)
)

func validateUnitGrantChecks(ctx context.Context, conn unitGrantSchemaQuerier, table string, want []unitGrantCheck) error {
	if len(want) == 0 {
		return nil
	}
	got, err := unitGrantCheckDefinitions(ctx, conn, table)
	if err != nil {
		return fmt.Errorf("read SSO unit grant check constraints %s: %w", table, err)
	}
	for _, check := range want {
		if !slices.ContainsFunc(got, func(definition string) bool { return unitGrantCheckMatches(definition, check) }) {
			return fmt.Errorf("SSO unit grant table %s is missing the CHECK constraint on %s", table, check.Column)
		}
	}
	return nil
}

// unitGrantCheckDefinitions returns each CHECK expression declared on a table.
func unitGrantCheckDefinitions(ctx context.Context, conn unitGrantSchemaQuerier, table string) ([]string, error) {
	if conn.DriverName() == "pgx" {
		return postgresCheckDefinitions(ctx, conn, table)
	}
	var tableSQL string
	if err := conn.GetContext(ctx, &tableSQL, conn.Rebind(
		`SELECT sql FROM sqlite_master WHERE type = 'table' AND name = ?`), table); err != nil {
		return nil, err
	}
	return sqliteCheckClauses(tableSQL), nil
}

func postgresCheckDefinitions(ctx context.Context, conn unitGrantSchemaQuerier, table string) ([]string, error) {
	var definitions []string
	rows, err := conn.Query(conn.Rebind(`SELECT pg_get_constraintdef(c.oid)
		FROM pg_constraint c
		JOIN pg_class r ON r.oid = c.conrelid
		JOIN pg_namespace n ON n.oid = r.relnamespace
		WHERE n.nspname = current_schema() AND r.relname::text = ? AND c.contype = 'c'`), table)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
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

func unitGrantCheckMatches(definition string, check unitGrantCheck) bool {
	lower := strings.ToLower(definition)
	if !regexp.MustCompile(`\b` + regexp.QuoteMeta(check.Column) + `\b`).MatchString(lower) {
		return false
	}
	var values []string
	if quoted := checkQuotedLiteral.FindAllStringSubmatch(lower, -1); len(quoted) > 0 {
		for _, match := range quoted {
			values = append(values, match[1])
		}
	} else {
		values = checkNumberLiteral.FindAllString(lower, -1)
	}
	return slices.Equal(values, check.Values)
}
