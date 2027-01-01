//go:build sprites_e2e

package lifecycle

import (
	"context"
	"fmt"
	"net/http"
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
	executor.agentctlPort = 8765
	executor.agentctlResolver = NewAgentctlResolver(newTestLogger())
	name := spritesNamePrefix + "prepare-" + randomSuffix()
	client := executor.newSpritesClient(token)
	cleanup := func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if err := client.DeleteSprite(ctx, name); err != nil && !isSpritesNotFound(err) {
			t.Errorf("delete temporary Sprite %s: %v", name, safeSpriteProviderError(err))
		}
		_ = client.Close()
		http.DefaultClient.CloseIdleConnections()
	}
	t.Cleanup(cleanup)

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Minute)
	defer cancel()
	sprite, err := executor.createSprite(ctx, client, token, name, nil)
	require.NoError(t, err)
	backend, err := executor.readSpriteBackend(ctx, token, name)
	require.NoError(t, err)
	require.Equal(t, spriteBackendV2, backend, "the disposable org token must create a Sprite 2")
	launchReq := &ExecutorCreateRequest{Metadata: map[string]interface{}{}, Env: map[string]string{spriteAccountTokenEnv: token}}
	_, err = executor.preflightSpritesNewLaunch(ctx, token, sprite, backend, launchReq)
	require.NoError(t, err)
	require.NoError(t, executor.uploadAgentctl(ctx, ctx, sprite, backend, token, nil))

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
				Env: map[string]string{
					"SPRITE_MARKER":        "1",
					"SPRITE_QUOTED_MARKER": marker,
					spriteAccountTokenEnv:  token,
				},
			}
			result, err := executor.runPrepareScriptWithResult(ctx, sprite, req, backend, token, nil)
			require.NoError(t, err)
			require.Equal(t, test.failed, result.failed)
			require.Contains(t, result.output, marker)
			if test.failed {
				require.NotNil(t, result.exitCode)
				require.Equal(t, 7, *result.exitCode)
				return
			}

			controllerReq := &ExecutorCreateRequest{
				Metadata: map[string]interface{}{
					MetadataKeySetupScript: DefaultPrepareScript("sprites"),
					MetadataKeySpriteName:  name,
				},
				Env: req.Env,
			}
			require.NoError(t, executor.recoverSpriteController(ctx, token, sprite, backend, controllerReq))
			processEnvOutput, err := executor.runSpriteCommandCombined(ctx, token, sprite, backend, "sh", "-c", spritesE2EProcessEnvironmentScan)
			require.NoError(t, err, "controller environment scan output: %s", processEnvOutput)
			require.Regexp(t, `marker-process-count=[1-9][0-9]*`, string(processEnvOutput))
			require.Contains(t, string(processEnvOutput), "account-token-process-count=0")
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
	executor.agentctlPort = 8765
	name := spritesNamePrefix + "managed-uploads-" + randomSuffix()
	client := executor.newSpritesClient(token)
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if err := client.DeleteSprite(ctx, name); err != nil && !isSpritesNotFound(err) {
			t.Errorf("delete temporary Sprite %s: %v", name, safeSpriteProviderError(err))
		}
		_ = client.Close()
		http.DefaultClient.CloseIdleConnections()
	})

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Minute)
	defer cancel()
	sprite, err := executor.createSprite(ctx, client, token, name, nil)
	require.NoError(t, err)
	backend, err := executor.readSpriteBackend(ctx, token, name)
	require.NoError(t, err)
	require.Equal(t, spriteBackendV2, backend, "the disposable org token must create a Sprite 2")

	req := &ExecutorCreateRequest{
		Metadata: map[string]interface{}{
			MetadataKeySkillManifestJSON: `{"WorkspaceSlug":"e2e","AgentID":"managed-uploads","Instructions":[{"Filename":"AGENTS.md","Content":"Sprite managed upload instruction fixture"}]}`,
			MetadataKeySetupScript:       DefaultPrepareScript("sprites"),
			MetadataKeySpriteName:        name,
		},
		Env: map[string]string{spriteAccountTokenEnv: token},
	}
	_, err = executor.preflightSpritesNewLaunch(ctx, token, sprite, backend, req)
	require.NoError(t, err)
	require.NoError(t, executor.uploadAgentctl(ctx, ctx, sprite, backend, token, nil))
	const instructionContents = "Sprite managed upload instruction fixture"
	require.NoError(t, executor.uploadSkillFiles(ctx, sprite, req, backend, token))

	instructionPath := instructionrefs.SpritesRuntimeBase + "/e2e/instructions/managed-uploads/AGENTS.md"
	instruction, err := executor.runSpriteCommandOutput(ctx, token, sprite, backend, "cat", instructionPath)
	require.NoError(t, err)
	require.Equal(t, instructionContents, string(instruction))

	controllerHelp, err := executor.runSpriteCommandCombined(ctx, token, sprite, backend, "/usr/local/bin/agentctl", "--help")
	require.NoError(t, err)
	require.Contains(t, string(controllerHelp), "-port")

}

const spritesE2EProcessEnvironmentScan = `account_token_count=0
marker_count=0
for process_path in /proc/[0-9]*/environ; do
	process_env=$(sudo -n cat "$process_path" 2>/dev/null | tr '\0' '\n') || continue
	if printf '%s\n' "$process_env" | grep -q '^SPRITES_API_TOKEN='; then
		account_token_count=$((account_token_count + 1))
	fi
	if printf '%s\n' "$process_env" | grep -q '^SPRITE_MARKER=1$'; then
		process_name=$(sudo -n cat "${process_path%/environ}/comm" 2>/dev/null) || continue
		if [ "$process_name" = 'agentctl' ]; then
			marker_count=$((marker_count + 1))
		fi
	fi
done
printf 'account-token-process-count=%s\n' "$account_token_count"
printf 'marker-process-count=%s\n' "$marker_count"
[ "$marker_count" -gt 0 ] || exit 2
[ "$account_token_count" -eq 0 ] || exit 1
`

func longSpritesE2EScript(fail bool) string {
	script := "printf '%s' \"$SPRITE_QUOTED_MARKER\"\n" + strings.Repeat("#", 20*1024) + "\n"
	if fail {
		script += "exit 7\n"
	}
	return script
}
