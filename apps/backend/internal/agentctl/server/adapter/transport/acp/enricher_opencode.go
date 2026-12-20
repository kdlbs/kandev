package acp

import "github.com/kandev/kandev/internal/agentctl/types/streams"

func enrichOpenCodePayload(payload *streams.NormalizedPayload, frame EnrichFrame) {
	switch payload.Kind() {
	case streams.ToolKindReadFile:
		if rf := payload.ReadFile(); rf != nil {
			fillIfEmpty(&rf.FilePath, firstStructuredPath(frame.RawInput, frame.Supplemental))
			applyReadBoundsWithSupplemental(rf, frame.RawInput, frame.Supplemental)
		}
	case streams.ToolKindModifyFile:
		enrichOpenCodeModify(payload.ModifyFile(), frame)
	case streams.ToolKindCodeSearch:
		if cs := payload.CodeSearch(); cs != nil {
			applyCodeSearchRawInput(cs, frame.RawInput, pathFromLocations(frame.Supplemental))
		}
	}
}

func enrichOpenCodeModify(mf *streams.ModifyFilePayload, frame EnrichFrame) {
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
	if content, ok := stringField(frame.RawInput, "content"); ok && recognizedWriteTool(frame.ToolName) {
		mf.ClearReplacementInput(path)
		upsertFullWrite(mf, path, content, false)
		return
	}
	oldStr, hasOld := stringField(frame.RawInput, "oldString")
	newStr, hasNew := stringField(frame.RawInput, "newString")
	if !hasOld && !hasNew {
		return
	}
	upsertMergedReplacementDiff(mf, path, oldStr, hasOld, newStr, hasNew)
}
