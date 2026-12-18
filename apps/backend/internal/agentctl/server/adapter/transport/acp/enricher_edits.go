package acp

import (
	"strings"

	"github.com/kandev/kandev/internal/agentctl/server/adapter/transport/shared"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
)

func lineCountPointer(content string) *int {
	count := streams.CountContentLines(content)
	return &count
}

func upsertReplacementDiff(mf *streams.ModifyFilePayload, path, oldText, newText string, startLine int, quality streams.DiffQuality) {
	if mf == nil {
		return
	}
	mutation := streams.FileMutation{
		Type:      streams.MutationPatch,
		StartLine: startLine,
	}
	mutation.SetDiff(shared.GenerateUnifiedDiff(oldText, newText, path, startLine), quality)
	streams.UpsertModifyFileMutation(mf, path, mutation)
}

func upsertMergedReplacementDiff(
	mf *streams.ModifyFilePayload, path, oldText string, hasOld bool, newText string, hasNew bool,
) {
	if mf == nil || (!hasOld && !hasNew) {
		return
	}
	oldText, newText = mf.MergeReplacementInput(path, oldText, hasOld, newText, hasNew)
	upsertReplacementDiff(mf, path, oldText, newText, 0, streams.DiffQualityGenerated)
}

func upsertFullWrite(mf *streams.ModifyFilePayload, path, content string, create bool) {
	if mf == nil {
		return
	}
	operation := streams.MutationReplace
	if create {
		operation = streams.MutationCreate
	}
	streams.UpsertModifyFileMutation(mf, path, streams.FileMutation{
		Type:      operation,
		Content:   content,
		LineCount: lineCountPointer(content),
	})
}

func recognizedWriteTool(name string) bool {
	lower := strings.ToLower(strings.TrimSpace(name))
	if lower == "" {
		return false
	}
	switch lower {
	case "write", "write_file", "write_to_file", "create", "create_file", "writefile":
		return true
	}
	return strings.Contains(lower, "write")
}

func pathFromAnyInput(rawInput, supplemental map[string]any, keys ...string) string {
	if rawInput != nil {
		if path := stringFromMap(rawInput, keys...); path != "" {
			return path
		}
	}
	return pathFromLocations(supplemental)
}
