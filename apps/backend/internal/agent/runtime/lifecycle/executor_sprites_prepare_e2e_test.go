//go:build sprites_e2e

package lifecycle

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/common/instructionrefs"
)

func TestSpritesE2ELongPrepareScript(t *testing.T) {
	token := strings.TrimSpace(os.Getenv("SPRITES_API_TOKEN"))
	if token == "" {
		t.Skip("SPRITES_API_TOKEN not set, skipping Sprite 2 long-prepare check")
	}
	require.NoError(t, validateRemoteContinuitySpritesCredential(token, os.Getenv(remoteContinuitySpritesDisposableOrgEnv)))

	executor := newTestSpritesExecutor(nil)
	name := spritesNamePrefix + "prepare-" + randomSuffix()
	client := executor.newSpritesClient(token)
	cleanup := func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if err := client.DeleteSprite(ctx, name); err != nil && !isSpritesNotFound(err) {
			t.Errorf("delete temporary Sprite %s: %v", name, safeSpriteProviderError(err))
		}
		_ = client.Close()
	}
	t.Cleanup(cleanup)

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Minute)
	defer cancel()
	sprite, err := executor.createSprite(ctx, client, token, name, nil)
	require.NoError(t, err)
	backend, err := executor.readSpriteBackend(ctx, token, name)
	require.NoError(t, err)
	require.Equal(t, spriteBackendV2, backend, "the disposable org token must create a Sprite 2")

	marker := "quoted 'value'\nsecond line"
	for _, test := range []struct {
		name   string
		fail   bool
		failed bool
	}{
		{name: "pass"},
		{name: "fail and confirm", fail: true, failed: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			req := &ExecutorCreateRequest{
				Metadata: map[string]interface{}{MetadataKeySetupScript: longSpritesE2EScript(test.fail)},
				Env:      map[string]string{"SPRITE_MARKER": marker},
			}
			result, err := executor.runPrepareScriptWithResult(ctx, sprite, req, backend, token, nil)
			require.NoError(t, err)
			require.Equal(t, test.failed, result.failed)
			require.Contains(t, result.output, marker)
			if test.failed {
				require.NotNil(t, result.exitCode)
				require.Equal(t, 7, *result.exitCode)
			}
		})
	}

	leftovers, err := executor.runSpriteCommandCombined(ctx, token, sprite, backend, "sh", "-c",
		"find /tmp -maxdepth 1 -type f -name 'kandev-launcher-*.sh' -print")
	require.NoError(t, err)
	require.Empty(t, strings.TrimSpace(string(leftovers)), fmt.Sprintf("temporary launcher files remain on %s", name))
}

func TestSpritesE2EManagedUploads(t *testing.T) {
	token := strings.TrimSpace(os.Getenv("SPRITES_API_TOKEN"))
	if token == "" {
		t.Skip("SPRITES_API_TOKEN not set, skipping Sprite 2 managed-upload check")
	}
	require.NoError(t, validateRemoteContinuitySpritesCredential(token, os.Getenv(remoteContinuitySpritesDisposableOrgEnv)))

	executor := newTestSpritesExecutor(nil)
	executor.agentctlResolver = NewAgentctlResolver(newTestLogger())
	name := spritesNamePrefix + "managed-uploads-" + randomSuffix()
	client := executor.newSpritesClient(token)
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if err := client.DeleteSprite(ctx, name); err != nil && !isSpritesNotFound(err) {
			t.Errorf("delete temporary Sprite %s: %v", name, safeSpriteProviderError(err))
		}
		_ = client.Close()
	})

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Minute)
	defer cancel()
	sprite, err := executor.createSprite(ctx, client, token, name, nil)
	require.NoError(t, err)
	backend, err := executor.readSpriteBackend(ctx, token, name)
	require.NoError(t, err)
	require.Equal(t, spriteBackendV2, backend, "the disposable org token must create a Sprite 2")

	require.NoError(t, executor.uploadAgentctl(ctx, ctx, sprite, backend, token, nil))
	const instructionContents = "Sprite managed upload instruction fixture"
	req := &ExecutorCreateRequest{Metadata: map[string]interface{}{
		MetadataKeySkillManifestJSON: `{"WorkspaceSlug":"e2e","AgentID":"managed-uploads","Instructions":[{"Filename":"AGENTS.md","Content":"Sprite managed upload instruction fixture"}]}`,
	}}
	require.NoError(t, executor.uploadSkillFiles(ctx, sprite, req, backend, token))

	instructionPath := instructionrefs.SpritesRuntimeBase + "/e2e/instructions/managed-uploads/AGENTS.md"
	instruction, err := executor.runSpriteCommandOutput(ctx, token, sprite, backend, "cat", instructionPath)
	require.NoError(t, err)
	require.Equal(t, instructionContents, string(instruction))

	controllerHelp, err := executor.runSpriteCommandCombined(ctx, token, sprite, backend, "/usr/local/bin/agentctl", "--help")
	require.NoError(t, err)
	require.Contains(t, string(controllerHelp), "-port")
}

func longSpritesE2EScript(fail bool) string {
	script := "printf '%s' \"$SPRITE_MARKER\"\n" + strings.Repeat("#", 20*1024) + "\n"
	if fail {
		script += "exit 7\n"
	}
	return script
}
