package handlers

import (
	"testing"

	repoerrors "github.com/kandev/kandev/internal/task/repository/repoerrors"
)

func TestHTTPTransferConflictCodeAllowlistsRelationsBusy(t *testing.T) {
	if got := httpTaskTransferConflictCode(repoerrors.TaskTransferRelationsBusy); got != "relations_busy" {
		t.Fatalf("relations_busy must reach the wire as its own code, got %q", got)
	}
}

// @covers AC-TASKS-CROSS-WORKSPACE-TRANSFER-005.2
func TestHTTPTransferConflictCodeDistinguishesRepositoryReasons(t *testing.T) {
	for _, reason := range []repoerrors.TaskTransferConflictReason{
		repoerrors.TaskTransferRepositoryMappingRequired,
		repoerrors.TaskTransferRepositoryRuntimeBusy,
		repoerrors.TaskTransferRepositoryRecordsRetained,
		repoerrors.TaskTransferRepositoryUnsupported,
	} {
		if got := httpTaskTransferConflictCode(reason); got != string(reason) {
			t.Errorf("%s reached the wire as %q", reason, got)
		}
	}
}
