package acp

import (
	"github.com/kandev/kandev/internal/agent/runtime/routingerr"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
)

const openCodeStoreFailureMessage = "Internal error: Failed to execute statement"
const openCodeStoreFailureService = "session"

// newOpenCodeACPDialect describes the tested OpenCode ACP conversation
// contract. OpenCode keeps one initialized native session usable after a
// temporary provider admission refusal, so capacity recovery may continue in
// that same conversation. It is not a label for the CLI release or provider
// assertion, and it grants no transport-loss restoration support.
func newOpenCodeACPDialect() acpDialect {
	return acpDialect{
		nativeRetry:     openCodeNativeRetry,
		promptErrorKind: openCodePromptErrorKind,
		// Static support enables tool/permission observation; snapshots are
		// published only after the exact storage envelope sets the override.
		continuationSupport:         streams.ContinuationOpenCodeLiveSessionSettledTools,
		continuationSupportForError: openCodeStorageContinuationSupport,
		capacityContinuationSupport: streams.CapacityContinuationOpenCodeLiveSessionV1,
	}
}

func openCodePromptErrorKind(err error) string {
	if !isOpenCodeStorageEnvelope(err) {
		return ""
	}
	return routingerr.OpenCodeSessionStoreFailureErrorKind
}

func openCodeStorageContinuationSupport(err error) streams.ContinuationSupport {
	if !isOpenCodeStorageEnvelope(err) {
		return ""
	}
	return streams.ContinuationOpenCodeLiveSessionSettledTools
}

func isOpenCodeStorageEnvelope(err error) bool {
	requestErr, ok := remotePromptRequestError(err)
	if !ok || requestErr.Code != -32603 || requestErr.Message != openCodeStoreFailureMessage {
		return false
	}
	data, ok := requestErr.Data.(map[string]any)
	if !ok || len(data) != 2 {
		return false
	}
	errorName, ok := data["errorName"].(string)
	if !ok || errorName != "unknown" {
		return false
	}
	service, ok := data["service"].(string)
	return ok && service == openCodeStoreFailureService
}
