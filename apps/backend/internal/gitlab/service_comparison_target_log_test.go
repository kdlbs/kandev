package gitlab

import (
	"context"
	"errors"
	"testing"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"

	"github.com/kandev/kandev/internal/common/logger"
	taskmodels "github.com/kandev/kandev/internal/task/models"
)

type comparisonTargetObserverStub struct {
	status taskmodels.ComparisonTargetReconciliationStatus
	err    error
}

func (s comparisonTargetObserverStub) ReconcileComparisonTarget(
	context.Context, string, taskmodels.ComparisonTargetCandidate,
) (*taskmodels.ComparisonTargetReconciliation, error) {
	return s.result()
}

func (s comparisonTargetObserverStub) ReconcileComparisonTargetFromSync(
	context.Context, string, taskmodels.ComparisonTargetCandidate,
) (*taskmodels.ComparisonTargetReconciliation, error) {
	return s.result()
}

func (s comparisonTargetObserverStub) RemoveComparisonTargetForChange(
	context.Context, string, string, string, string, int,
) error {
	return s.err
}

func (comparisonTargetObserverStub) ReserveTaskPlacement(ctx context.Context, _, _ string) (context.Context, func(), error) {
	return ctx, func() {}, nil
}

func (s comparisonTargetObserverStub) result() (*taskmodels.ComparisonTargetReconciliation, error) {
	if s.err != nil {
		return nil, s.err
	}
	return &taskmodels.ComparisonTargetReconciliation{Status: s.status}, nil
}

func reconciliationMR() *MR {
	return &MR{
		IID:               23,
		HeadBranch:        "feature/fork",
		BaseBranch:        "main",
		SourceProjectID:   42,
		SourceProjectPath: "contributor/widget-fork",
		TargetProjectID:   99,
		TargetProjectPath: "upstream/widget",
	}
}

func TestGitLabComparisonTargetReconciliationLogLevel(t *testing.T) {
	tests := []struct {
		name      string
		status    taskmodels.ComparisonTargetReconciliationStatus
		err       error
		wantLevel zapcore.Level
	}{
		{name: "same repository is debug", status: taskmodels.ComparisonTargetSameRepository, wantLevel: zapcore.DebugLevel},
		{name: "no match is debug", status: taskmodels.ComparisonTargetNoMatch, wantLevel: zapcore.DebugLevel},
		{name: "matched is info", status: taskmodels.ComparisonTargetMatched, wantLevel: zapcore.InfoLevel},
		{name: "ambiguous is info", status: taskmodels.ComparisonTargetAmbiguous, wantLevel: zapcore.InfoLevel},
		{name: "failure is warn", err: errors.New("boom"), wantLevel: zapcore.WarnLevel},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			core, logs := observer.New(zapcore.DebugLevel)
			log, err := logger.NewFromZap(zap.New(core))
			if err != nil {
				t.Fatalf("NewFromZap: %v", err)
			}
			service := &Service{
				logger:                   log,
				comparisonTargetObserver: comparisonTargetObserverStub{status: tt.status, err: tt.err},
			}

			service.reconcileComparisonTarget(context.Background(), "task-1", "https://gitlab.example.com", reconciliationMR())

			entries := logs.All()
			if len(entries) != 1 {
				t.Fatalf("expected 1 log entry, got %d: %+v", len(entries), entries)
			}
			if entries[0].Level != tt.wantLevel {
				t.Fatalf("level = %v, want %v", entries[0].Level, tt.wantLevel)
			}
		})
	}
}
