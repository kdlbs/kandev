package acp

import (
	"errors"

	sdk "github.com/coder/acp-go-sdk"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
)

func newMockACPDialect() acpDialect {
	return acpDialect{
		goalBridge:                  mockAgentID,
		subagentControl:             claudeSubagentControl,
		responseAttemptReset:        mockResponseAttemptResetMeta,
		continuationSupport:         streams.ContinuationNativeSavedHistoryV2,
		continuationSupportForError: mockContinuationSupportForError,
		capacityContinuationSupport: streams.CapacityContinuationMockLiveSessionV2,
		continuationError:           mockContinuationError,
		noticeStartupModel:          mockStartupModelNoticeEvidence,
		replyDisposition:            mockReplyDispositionEvidence}
}

// mockReplyDispositionEvidence is test-only support: the mock agent supplies an
// explicit structured content-filter marker so the presentation path can be
// exercised without a provider-specific wire field.
func mockReplyDispositionEvidence(
	stopReason string,
	meta map[string]any,
) streams.ReplyDisposition {
	if stopReason != string(sdk.StopReasonEndTurn) {
		return ""
	}
	mock, ok := nestedMap(meta, "kandevMock")
	if !ok {
		return ""
	}
	filtered, ok := mock["content_filtered"].(bool)
	if !ok || !filtered {
		return ""
	}
	return streams.ReplyDispositionContentFiltered
}

// mockStartupModelNoticeEvidence is test-only support: the mock agent supplies
// explicit structured evidence so the lifecycle decision can be exercised
// without a provider-specific text parser.
func mockStartupModelNoticeEvidence(notice sdk.SessionUpdateNotice) (streams.SessionNoticeStartupModel, bool) {
	if notice.Severity != sdk.NoticeSeverityWarning ||
		(notice.Description != nil && *notice.Description != "") {
		return streams.SessionNoticeStartupModel{}, false
	}
	evidence, ok := nestedMap(notice.Meta, "startup_model")
	if !ok {
		return streams.SessionNoticeStartupModel{}, false
	}
	return mockStartupModelEvidenceFromMap(evidence)
}

func mockStartupModelEvidenceFromMap(evidence map[string]any) (streams.SessionNoticeStartupModel, bool) {
	recorded, recordedOK := evidence["recorded_model"].(string)
	starting, startingOK := evidence["starting_model"].(string)
	model := streams.SessionNoticeStartupModel{RecordedModel: recorded, StartingModel: starting}
	if !recordedOK || !startingOK || !streams.ValidSessionNoticeStartupModel(model) {
		return streams.SessionNoticeStartupModel{}, false
	}
	return model, true
}

func mockContinuationSupportForError(err error) streams.ContinuationSupport {
	var request *sdk.RequestError
	if !errors.As(err, &request) || request.Code != -32603 {
		return ""
	}
	data, ok := request.Data.(map[string]any)
	if !ok {
		return ""
	}
	meta, ok := nestedMap(data, "kandevMock")
	if !ok || meta["agentManagedPendingTools"] != true {
		return ""
	}
	return streams.ContinuationAgentManagedToolsV3
}

func mockContinuationError(err error) bool {
	var request *sdk.RequestError
	if !errors.As(err, &request) || request.Code != -32603 || request.Message != "peer disconnected before response" {
		return false
	}
	data, ok := request.Data.(map[string]any)
	if !ok {
		return false
	}
	meta, ok := nestedMap(data, "kandevMock")
	return ok && meta["continuationInterruption"] == true
}

func mockResponseAttemptResetMeta(meta map[string]any) bool {
	mock, ok := nestedMap(meta, "kandevMock")
	if !ok {
		return false
	}
	reset, ok := mock["responseAttemptReset"].(bool)
	return ok && reset
}
