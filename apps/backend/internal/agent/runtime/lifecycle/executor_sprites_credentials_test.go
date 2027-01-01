package lifecycle

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/kandev/kandev/internal/common/logger"
	"github.com/stretchr/testify/require"
	sprites "github.com/superfly/sprites-go"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"
)

func TestSpritesCredentialSetupFailureShowsWarning(t *testing.T) {
	const credential = "credential-output-secret-sentinel"
	api := newSpritesAPIServer(t)
	api.fileStatus = http.StatusCreated
	var uploads [][]byte
	api.execHandler = spriteLauncherExecHandler(t, &uploads, false, true,
		spriteLauncherExecFailure{status: 1, output: credential})

	agent := newCredentialAgent(".credential-agent/creds.json")
	agent.remoteAuth.Methods[1].SetupScript = `printf %s "$CREDENTIAL_AGENT_TOKEN"; exit 1`
	executor := newTestSpritesExecutor(nil)
	executor.agentList = agent.lister()
	executor.spriteAPIBaseURL = api.server.URL
	core, observedLogs := observer.New(zapcore.DebugLevel)
	log, err := logger.NewFromZap(zap.New(core))
	require.NoError(t, err)
	executor.logger = log

	spriteClient := sprites.New("fixture-token", sprites.WithBaseURL(api.server.URL), sprites.WithDisableControl())
	req := &ExecutorCreateRequest{
		Metadata: map[string]interface{}{},
		Env:      map[string]string{"CREDENTIAL_AGENT_TOKEN": credential},
	}
	step := beginStep("Uploading credentials")
	err = executor.uploadCredentials(context.Background(), spriteClient.Sprite("fixture"), req,
		spriteBackendV1, "fixture-token", "/home/agent", func(output, warning, detail string) {
			if output != "" {
				step.Output = output
			}
			if warning != "" {
				step.Warning = warning
				step.WarningDetail = detail
			}
		})
	require.NoError(t, err, "credential setup is best-effort")
	completeStepSuccess(&step)
	require.Equal(t, PrepareStepCompleted, step.Status)
	require.Equal(t, "credential-agent credential setup failed", step.Warning)
	require.Contains(t, step.WarningDetail, "status 1")
	require.NotContains(t, step.Output, credential)
	require.NotContains(t, step.WarningDetail, credential)

	encodedLogs, marshalErr := json.Marshal(observedLogs.All())
	require.NoError(t, marshalErr)
	require.NotContains(t, string(encodedLogs), credential)
	require.NotContains(t, string(encodedLogs), "provider diagnostic")
	require.True(t, strings.Contains(step.Output, "Setting up credential-agent credentials..."))
}

func TestSpriteCommandHTTPStatusErrorKeepsSafeProviderMetadata(t *testing.T) {
	const privateDetail = "private provider diagnostic sentinel"
	apiErr := &sprites.APIError{
		StatusCode: http.StatusBadRequest,
		ErrorCode:  "invalid_argv",
		Message:    privateDetail,
		RequestID:  "req-1234-example",
	}
	safeErr := safeSpriteCommandError(apiErr)
	require.EqualError(t, safeErr, "sprite command transport failed with HTTP 400 (invalid_argv)")

	core, observedLogs := observer.New(zapcore.WarnLevel)
	log, err := logger.NewFromZap(zap.New(core))
	require.NoError(t, err)
	executor := &SpritesExecutor{logger: log}
	executor.logSpriteCommandHTTPError(safeErr)

	logs := observedLogs.All()
	require.Len(t, logs, 1)
	fields := logs[0].ContextMap()
	require.Equal(t, int64(http.StatusBadRequest), fields["status_code"])
	require.Equal(t, "invalid_argv", fields["error_code"])
	require.Equal(t, "req-1234-example", fields["request_id"])
	encodedLogs, marshalErr := json.Marshal(fields)
	require.NoError(t, marshalErr)
	require.NotContains(t, string(encodedLogs), privateDetail)

	unsafeErr := safeSpriteCommandError(&sprites.APIError{
		StatusCode: http.StatusBadRequest,
		ErrorCode:  "Invalid argv: secret",
		RequestID:  "request id with spaces",
	})
	var statusErr *spriteCommandHTTPStatusError
	require.ErrorAs(t, unsafeErr, &statusErr)
	require.Empty(t, statusErr.errorCode)
	require.Empty(t, statusErr.requestID)
}
