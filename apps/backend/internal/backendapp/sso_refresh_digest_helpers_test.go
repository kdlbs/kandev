package backendapp

import (
	"fmt"
	"testing"
)

func (f *refreshFixture) manualRowDigest() string {
	f.t.Helper()
	var rows []string
	if err := f.db.SelectContext(f.ctx, &rows, `SELECT unit_id || '|' || user_id || '|' || role || '|' || added_by FROM unit_members ORDER BY unit_id, user_id`); err != nil {
		f.t.Fatalf("read unit members: %v", err)
	}
	return fmt.Sprint(rows)
}

func (f *refreshFixture) directRowDigest() string {
	f.t.Helper()
	var rows []string
	if err := f.db.SelectContext(f.ctx, &rows, `SELECT workspace_id || '|' || user_id || '|' || role || '|' || added_by FROM workspace_members ORDER BY workspace_id, user_id`); err != nil {
		f.t.Fatalf("read workspace members: %v", err)
	}
	return fmt.Sprint(rows)
}

func (f *refreshFixture) assertManualAndDirectUnchanged(t *testing.T, manual, direct string) {
	t.Helper()
	if got := f.manualRowDigest(); got != manual {
		t.Fatalf("manual rows changed: before=%s after=%s", manual, got)
	}
	if got := f.directRowDigest(); got != direct {
		t.Fatalf("direct rows changed: before=%s after=%s", direct, got)
	}
}
