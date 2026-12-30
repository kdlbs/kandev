package reconcile

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	dbutil "github.com/kandev/kandev/internal/db"
	"github.com/kandev/kandev/internal/task/models"
)

func TestCorrectionStepStamps(t *testing.T) {
	ctx := context.Background()
	f := newReconcileFixture(t)
	if err := f.taskRepo.CreateTurn(ctx, &models.Turn{ID: "turn-1", TaskID: "t1", TaskSessionID: "s1",
		Metadata: map[string]interface{}{
			models.TurnMetaKeyWorkflowStepIDAtStart:           "step-b",
			models.TurnMetaKeyWorkflowStepTransitionIDAtStart: 7,
		}}); err != nil {
		t.Fatalf("create turn: %v", err)
	}
	options := Options{
		DBPath: f.dbPath, WorkspaceID: "demo", TaskID: "t1",
		EvidencePath: f.evidencePath, Limit: 100, MaxBytes: 1 << 20, DryRun: true,
	}
	dry, err := RunAudit(ctx, options, false)
	if err != nil {
		t.Fatalf("dry run: %v", err)
	}
	backup := filepath.Join(t.TempDir(), "backup.db")
	if err := dbutil.BackupSQLite(ctx, f.db.DB, backup); err != nil {
		t.Fatalf("backup: %v", err)
	}
	options.DryRun, options.ApplyDigest, options.BackupPath = false, dry.Digest, backup
	applied, err := RunRepair(ctx, options)
	if err != nil {
		t.Fatalf("apply: %v", err)
	}
	if applied.Digest != dry.Digest || applied.InverseDigest != dry.InverseDigest {
		t.Fatal("step stamps changed the reviewed digests")
	}
	var payload, stamps string
	if err := f.db.QueryRowx(`SELECT payload, step_stamps FROM task_usage_corrections`).Scan(&payload, &stamps); err != nil {
		t.Fatalf("read receipt: %v", err)
	}
	if !strings.Contains(stamps, `{"step_id":"step-b","transition_id":7}`) || strings.Contains(payload, "step-b") {
		t.Fatalf("stamps = %s, payload must not carry them", stamps)
	}
}
