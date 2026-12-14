package sqlite_test

import (
	"context"
	"errors"
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/office/shared"
)

func TestEditableOfficeTaskExcludesHiddenCards(t *testing.T) {
	r := newSearchTestRepo(t)
	ctx := context.Background()
	_, err := r.ExecRaw(ctx, `INSERT INTO tasks (id,workspace_id,project_id,archived_at,is_ephemeral,origin,title,created_at,updated_at) VALUES
 ('visible','ws','one',NULL,0,'manual','card',CURRENT_TIMESTAMP,CURRENT_TIMESTAMP),
 ('archived','ws','one',CURRENT_TIMESTAMP,0,'manual','card',CURRENT_TIMESTAMP,CURRENT_TIMESTAMP),
 ('chat','ws','one',NULL,1,'manual','card',CURRENT_TIMESTAMP,CURRENT_TIMESTAMP),
 ('system-run','ws','one',NULL,0,'automation_run','card',CURRENT_TIMESTAMP,CURRENT_TIMESTAMP),
 ('other','foreign','one',NULL,0,'manual','card',CURRENT_TIMESTAMP,CURRENT_TIMESTAMP)`)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := r.EditableTaskProject(ctx, "ws", "visible"); got != "one" || err != nil {
		t.Fatalf("visible: %q, %v", got, err)
	}
	if _, err := r.ExecRaw(ctx, `INSERT INTO workflows (id,workspace_id,name,workflow_template_id,created_at,updated_at)
		VALUES ('hidden','ws','Routine','routine',CURRENT_TIMESTAMP,CURRENT_TIMESTAMP)`); err != nil {
		t.Fatal(err)
	}
	if _, err := r.ExecRaw(ctx, `UPDATE tasks SET workflow_id='hidden' WHERE id='visible'`); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"archived", "chat", "system-run", "other", "missing", "visible"} {
		if _, err := r.EditableTaskProject(ctx, "ws", id); !errors.Is(err, shared.ErrForbidden) {
			t.Errorf("%s: %v", id, err)
		}
	}
}
