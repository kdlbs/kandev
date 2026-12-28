package main

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"

	acp "github.com/coder/acp-go-sdk"
)

func scenarioCodexRichOutputUpdateFirst(e *emitter) {
	emitCodexRichOutputUpdateFirst(e, false, true)
}

func scenarioCodexRichOutputUpdateFirstFailure(e *emitter) {
	emitCodexRichOutputUpdateFirst(e, true, true)
}

func emitCodexRichOutputUpdateFirst(e *emitter, fail, echo bool) {
	if !fail {
		if err := writeCodexPreview(); err != nil {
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

func writeCodexPreview() error {
	img := image.NewRGBA(image.Rect(0, 0, 160, 80))
	for y := 0; y < 80; y++ {
		for x := 0; x < 160; x++ {
			img.Set(x, y, color.RGBA{R: 80, G: 120, B: 200, A: 255})
		}
	}
	var data bytes.Buffer
	if err := png.Encode(&data, img); err != nil {
		return err
	}
	if err := os.WriteFile("codex-rich-output.png", data.Bytes(), 0o600); err != nil {
		return err
	}
	return nil
}
