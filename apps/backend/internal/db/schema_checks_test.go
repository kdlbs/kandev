package db

import "testing"

func TestSQLiteCheckClauses(t *testing.T) {
	got := sqliteCheckClauses(`CREATE TABLE t (a TEXT CHECK (a IN ('x', '(y)')), b INT CHECK(b > 0), c TEXT)`)
	if len(got) != 2 || got[1] != "b > 0" {
		t.Fatalf("clauses = %q", got)
	}
}
