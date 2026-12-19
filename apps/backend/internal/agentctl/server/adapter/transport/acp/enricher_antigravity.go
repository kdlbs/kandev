package acp

import (
	"github.com/kandev/kandev/internal/agentctl/types/streams"
)

func enrichAntigravityPayload(payload *streams.NormalizedPayload, frame EnrichFrame) {
	switch payload.Kind() {
	case streams.ToolKindReadFile:
		enrichAntigravityRead(payload.ReadFile(), frame)
	case streams.ToolKindModifyFile:
		enrichAntigravityModify(payload.ModifyFile(), frame)
	}
}

func antigravityPath(frame EnrichFrame) string {
	return pathFromAnyInput(frame.RawInput, frame.Supplemental,
		"Path", "path", "TargetFile", "target_file", "file_path", "filePath")
}

func enrichAntigravityRead(rf *streams.ReadFilePayload, frame EnrichFrame) {
	if rf == nil {
		return
	}
	fillIfEmpty(&rf.FilePath, antigravityPath(frame))
	if frame.RawInput == nil || isMultiFileReadPath(rf.FilePath) {
		return
	}
	if readBoundsTargetConflict(rf.FilePath, frame.RawInput, frame.Supplemental) {
		return
	}
	if start, present := boundField(frame.RawInput, "StartLine", "start_line"); present {
		rf.SetPendingStartLine(start)
	}
	if end, present := boundField(frame.RawInput, "EndLine", "end_line"); present {
		rf.SetPendingEndLine(end)
	}
	start := rf.PendingStartLine()
	end := rf.PendingEndLine()
	limit := inclusiveReadRange(start, end)
	if limit <= 0 || !readRangeFits(start, limit) {
		return
	}
	if rf.Offset == 0 {
		rf.Offset = start
	}
	if rf.Limit == 0 {
		rf.Limit = limit
	}
}

func enrichAntigravityModify(mf *streams.ModifyFilePayload, frame EnrichFrame) {
	if mf == nil {
		return
	}
	fillIfEmpty(&mf.FilePath, antigravityPath(frame))
	if frame.RawInput == nil {
		return
	}
	path := antigravityPath(frame)
	if path == "" {
		path = mf.FilePath
	}
	fillIfEmpty(&mf.FilePath, path)
	if content, ok := stringField(frame.RawInput, "Content", "content"); ok && recognizedWriteTool(frame.ToolName) {
		mf.ClearReplacementInput(path)
		upsertFullWrite(mf, path, content, false)
		return
	}
	target, hasTarget := stringField(frame.RawInput, "Target", "target")
	replacement, hasReplacement := stringField(frame.RawInput, "Replacement", "replacement")
	if hasTarget || hasReplacement {
		upsertMergedReplacementDiff(mf, path, target, hasTarget, replacement, hasReplacement)
	}
}
