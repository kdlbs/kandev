package process

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// @covers AC-UI-IGNORED-FILES-VISIBILITY-003.3
func TestIgnoredFilesSearchStopsDirectoryWalkWhenCancelled(t *testing.T) {
	root := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(root, "out", "a", "b"), 0o755))
	walk := &ignoredSearchWalk{}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	err := walk.walkDir(ctx, ignoreScope{tracker: &WorkspaceTracker{workDir: root}}, "out")

	assert.ErrorIs(t, err, errIgnoredSearchBound)
	assert.True(t, walk.truncated)
}

// @covers AC-UI-IGNORED-FILES-VISIBILITY-003.3
func TestIgnoredFilesSearchSharesOneBudgetAcrossRepositories(t *testing.T) {
	walk := &ignoredSearchWalk{}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	// A tracker without a checkout fails loudly if Git is started for it.
	walk.searchScopes(ctx, []ignoreScope{{dir: "one"}, {dir: "two"}})

	assert.True(t, walk.truncated)
	assert.Empty(t, walk.candidates)
}

// @covers AC-UI-IGNORED-FILES-VISIBILITY-003.3
func TestIgnoredFilesSearchStartsNoScopeAfterTheFileCap(t *testing.T) {
	previous := maxIgnoredSearchFiles
	maxIgnoredSearchFiles = 1
	t.Cleanup(func() { maxIgnoredSearchFiles = previous })
	walk := &ignoredSearchWalk{candidates: []fileSearchCandidate{{path: "one/a.log"}}}

	// A tracker without a checkout fails loudly if Git is started for it.
	walk.searchScopes(context.Background(), []ignoreScope{{dir: "two"}})

	assert.True(t, walk.truncated)
	assert.Len(t, walk.candidates, 1)
}
