package acp

import (
	"strings"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
)

func enrichClaudePayload(payload *streams.NormalizedPayload, frame EnrichFrame) {
	cc := claudeCodeMeta(frame.Meta)

	switch payload.Kind() {
	case streams.ToolKindReadFile:
		enrichClaudeRead(payload.ReadFile(), frame, cc)
	case streams.ToolKindModifyFile:
		enrichClaudeModify(payload.ModifyFile(), frame, cc)
	case streams.ToolKindCodeSearch:
		enrichClaudeSearch(payload.CodeSearch(), frame)
	}
}

func enrichClaudeRead(rf *streams.ReadFilePayload, frame EnrichFrame, cc map[string]any) {
	if rf == nil {
		return
	}
	fillIfEmpty(&rf.FilePath, firstStructuredPath(frame.RawInput, frame.Supplemental))
	if resp, ok := cc["toolResponse"].(map[string]any); ok {
		if file, ok := resp["file"].(map[string]any); ok {
			if fp, _ := file["filePath"].(string); fp != "" {
				fillIfEmpty(&rf.FilePath, fp)
			}
		}
	}
	applyReadBoundsWithSupplemental(rf, frame.RawInput, frame.Supplemental)
}

func claudeRecognizedWrite(frame EnrichFrame, cc map[string]any) bool {
	if recognizedWriteTool(frame.ToolName) {
		return true
	}
	if cc != nil {
		if name, _ := cc["toolName"].(string); strings.EqualFold(strings.TrimSpace(name), "write") {
			return true
		}
	}
	return false
}

func enrichClaudeModify(mf *streams.ModifyFilePayload, frame EnrichFrame, cc map[string]any) {
	if mf == nil {
		return
	}
	fillIfEmpty(&mf.FilePath, firstStructuredPath(frame.RawInput, frame.Supplemental))
	if frame.RawInput == nil {
		return
	}
	path := firstStructuredPath(frame.RawInput, frame.Supplemental)
	if path == "" {
		path = mf.FilePath
	}
	if content, ok := stringField(frame.RawInput, "content"); ok && claudeRecognizedWrite(frame, cc) {
		mf.ClearReplacementInput(path)
		upsertFullWrite(mf, path, content, false)
		return
	}
	oldStr, hasOld := stringField(frame.RawInput, "old_string")
	newStr, hasNew := stringField(frame.RawInput, "new_string")
	if !hasOld && !hasNew {
		return
	}
	upsertMergedReplacementDiff(mf, path, oldStr, hasOld, newStr, hasNew)
}

func enrichClaudeSearch(cs *streams.CodeSearchPayload, frame EnrichFrame) {
	if cs == nil || frame.RawInput == nil {
		return
	}
	cs.SetStructuredQuery(stringFromMap(frame.RawInput, "pattern", "query"))
	cs.SetStructuredPath(pathFromStructuredInput(frame.RawInput))
	cs.SetStructuredGlob(stringFromMap(frame.RawInput, "include", "glob"))
}
