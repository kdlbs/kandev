package lifecycle

import (
	"context"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/agent/agents"
	"github.com/kandev/kandev/internal/agent/executor"
	"github.com/kandev/kandev/internal/agent/mcpconfig"
	"github.com/stretchr/testify/require"
)

func TestCursorMCPDiscoveryOverlap(t *testing.T) {
	m, execution, profile := newCursorMCPRecoveryFixture(t)
	writeCursorMCPRecoveryPlugin(t, filepath.Join(os.Getenv("HOME"), ".cursor"))
	inventoryStarted, releaseInventory := make(chan struct{}), make(chan struct{})
	var inventoryCalls atomic.Int32
	m.cursorInventoryLoader = func(ctx context.Context) (mcpconfig.CursorNativeInventory, error) {
		if inventoryCalls.Add(1) == 1 {
			close(inventoryStarted)
			select {
			case <-releaseInventory:
			case <-ctx.Done():
				return mcpconfig.CursorNativeInventory{}, ctx.Err()
			}
		}
		return mcpconfig.CursorNativeInventory{}, nil
	}
	releaseCommand := make(chan struct{})
	runner := &cursorMCPRecoveryCommandBarrierRunner{blockedCommand: "list-tools", commandStarted: make(chan struct{}, 2), releaseCommand: releaseCommand}
	m.SetCursorNativeMCPCommandRunner(runner)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	defer close(releaseCommand)
	prepare := func() <-chan error {
		done := make(chan error, 1)
		recorder := m.newPreparationAttemptRecorder(execution.TaskID, execution.SessionID)
		go func() {
			done <- m.reconcileAndMaterializeCursorProjectMCPWithPreparation(ctx, execution, agents.NewCursorACP(), profile, string(executor.NameLocal), agents.NewCursorACP().Runtime().ProjectMCPStrategy, recorder)
		}()
		return done
	}
	stale := prepare()
	select {
	case <-inventoryStarted:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	current := prepare()
	select {
	case <-runner.commandStarted:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	close(releaseInventory)
	select {
	case err := <-stale:
		require.NoError(t, err)
	case <-ctx.Done():
		t.Fatal("superseded discovery waited for the current tool command")
	}
	require.Equal(t, []string{"mcp enable plugin-harness-figma", "mcp list-tools plugin-harness-figma"}, runner.commands())
	releaseCommand <- struct{}{}
	require.NoError(t, <-current)
}
