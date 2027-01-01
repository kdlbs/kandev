package main

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"

	acp "github.com/coder/acp-go-sdk"
)

func scenarioCodexRichOutputUpdateFirst(e *emitter) {
	emitCodexRichOutputUpdateFirst(e, false, true)
}

func scenarioCodexRichOutputUpdateFirstFailure(e *emitter) {
	emitCodexRichOutputUpdateFirst(e, true, true)
}

func mcpToolResultEnvelope(text string, isError bool) map[string]any {
	return map[string]any{
		"isError": isError,
		"content": []map[string]string{{"type": "text", "text": text}},
	}
}

func emitCodexRichOutputUpdateFirst(e *emitter, fail, echo bool) {
	if !fail {
		if err := writeCodexPreviews(); err != nil {
			e.text(err.Error())
			return
		}
	}
	args := map[string]any{
		"version": 2, "catalog_version": 1, "title": "Codex update-first preview",
		"spec": map[string]any{"root": "report", "elements": map[string]any{
			"report":  map[string]any{"type": "Stack", "props": map[string]any{"direction": "vertical"}, "children": []string{"image", "missing"}},
			"missing": map[string]any{"type": "FilePreview", "props": map[string]any{"path": "missing-codex-preview.png", "title": "Unavailable mockup"}, "children": []string{}},
			"image": map[string]any{"type": "FilePreview", "props": map[string]any{
				"path": "codex-rich-output.png", "title": "Generated mockup",
			}, "children": []string{}},
		}},
	}
	if !echo {
		e.text("Before publication.")
		if _, err := e.callMCPToolCtx(e.ctx, "kandev-rich-output", "show_rich_output_kandev", args); err != nil {
			e.text(err.Error())
			return
		}
		_ = os.Remove("missing-codex-preview.png")
		e.text("After publication.")
		return
	}
	id := acp.ToolCallId(nextToolID())
	title := "kandev-rich-output: show_rich_output_kandev"
	kind, status := acp.ToolKindExecute, acp.ToolCallStatusInProgress
	if err := e.conn.SessionUpdate(e.ctx, acp.SessionNotification{SessionId: e.sid,
		Update: acp.SessionUpdate{ToolCallUpdate: &acp.SessionToolCallUpdate{
			ToolCallId: id, Title: &title, Kind: &kind, Status: &status,
			Meta:     map[string]any{"is_mcp_tool_call": true},
			RawInput: map[string]any{"server": "kandev-rich-output", "tool": "show_rich_output_kandev", "arguments": args},
		}},
	}); err != nil {
		e.text(err.Error())
		return
	}
	var result any
	var err error
	if fail {
		result = map[string]any{
			"isError": true,
			"content": []map[string]string{{"type": "text", "text": "Codex preview fixture rejected."}},
		}
	} else {
		result, err = e.callMCPToolCtx(e.ctx, "kandev-rich-output", "show_rich_output_kandev", args)
		if err == nil {
			err = os.Remove("missing-codex-preview.png")
		}
	}
	status = acp.ToolCallStatusCompleted
	var failure any
	if fail || err != nil {
		status = acp.ToolCallStatusFailed
	}
	if err != nil {
		failure = err.Error()
	}
	if err := e.conn.SessionUpdate(e.ctx, acp.SessionNotification{SessionId: e.sid,
		Update: acp.SessionUpdate{ToolCallUpdate: &acp.SessionToolCallUpdate{
			ToolCallId: id, Status: &status, RawOutput: map[string]any{"result": result, "error": failure},
		}},
	}); err != nil {
		e.text(err.Error())
		return
	}
	e.text("Codex preview fixture complete.")
}

func writeCodexPreviews() error {
	data, err := codexPreviewPNG()
	if err != nil {
		return err
	}
	for _, name := range []string{"codex-rich-output.png", "missing-codex-preview.png"} {
		if err := os.WriteFile(name, data, 0o600); err != nil {
			return err
		}
	}
	return nil
}

func codexPreviewPNG() ([]byte, error) {
	img := image.NewRGBA(image.Rect(0, 0, 160, 80))
	for y := 0; y < 80; y++ {
		for x := 0; x < 160; x++ {
			img.Set(x, y, color.RGBA{R: 80, G: 120, B: 200, A: 255})
		}
	}
	var data bytes.Buffer
	if err := png.Encode(&data, img); err != nil {
		return nil, err
	}
	return data.Bytes(), nil
}

func scenarioRichOutputTaskArtifacts(e *emitter) {
	artifactDir := os.Getenv("KANDEV_TASK_ARTIFACTS_DIR")
	if artifactDir == "" {
		e.text("Task artifacts folder is unavailable.")
		return
	}
	missing := map[string]any{"version": 2, "catalog_version": 1, "title": "Missing file retry", "spec": map[string]any{
		"root": "image", "elements": map[string]any{"image": map[string]any{"type": "FilePreview", "props": map[string]any{"path": "missing-artifact.png"}, "children": []string{}}},
	}}
	missingCallID := nextToolID()
	missingToolName := "kandev-rich-output/show_rich_output_kandev"
	missingTitle := "kandev-rich-output: show_rich_output_kandev"
	missingKind := acp.ToolKindOther
	missingStatus := acp.ToolCallStatusInProgress
	if err := e.conn.SessionUpdate(e.ctx, acp.SessionNotification{
		SessionId: e.sid,
		Update: acp.SessionUpdate{ToolCall: &acp.SessionUpdateToolCall{
			ToolCallId: missingCallID,
			Name:       &missingToolName,
			Title:      missingTitle,
			Kind:       missingKind,
			Status:     missingStatus,
			RawInput:   missing,
		}},
	}); err != nil {
		e.text(err.Error())
		return
	}
	missingResult, missingErr := e.callMCPToolCtx(e.ctx, "kandev-rich-output", "show_rich_output_kandev", missing)
	missingIsError := missingErr != nil || strings.Contains(missingResult, "File not found")
	missingStatus = acp.ToolCallStatusCompleted
	if missingIsError {
		missingStatus = acp.ToolCallStatusFailed
	}
	if err := e.conn.SessionUpdate(e.ctx, acp.SessionNotification{
		SessionId: e.sid,
		Update: acp.SessionUpdate{ToolCallUpdate: &acp.SessionToolCallUpdate{
			ToolCallId: missingCallID,
			Status:     &missingStatus,
			RawOutput:  mcpToolResultEnvelope(missingResult, missingIsError),
		}},
	}); err != nil {
		e.text(err.Error())
		return
	}
	if missingErr != nil || !strings.Contains(missingResult, "File not found") {
		e.text(fmt.Sprintf("Missing-file rejection failed: %s %v", missingResult, missingErr))
		return
	}
	if err := os.MkdirAll(artifactDir, 0o700); err != nil {
		e.text(err.Error())
		return
	}
	image, err := codexPreviewPNG()
	if err != nil {
		e.text(err.Error())
		return
	}
	if err := os.WriteFile(filepath.Join(artifactDir, "task-artifact-preview.png"), image, 0o600); err != nil {
		e.text(err.Error())
		return
	}
	args := map[string]any{"version": 2, "catalog_version": 1, "title": "Task artifact preview", "spec": map[string]any{
		"root": "image", "elements": map[string]any{"image": map[string]any{"type": "FilePreview", "props": map[string]any{"path": ".kandev-artifacts/task-artifact-preview.png", "title": "Task artifact"}, "children": []string{}}},
	}}
	if result, err := e.callMCPToolCtx(e.ctx, "kandev-rich-output", "show_rich_output_kandev", args); err != nil || strings.Contains(result, "File not found") {
		e.text(fmt.Sprintf("Task artifact preview failed: %s %v", result, err))
		return
	}
	e.text("Task artifact preview complete.")
}
