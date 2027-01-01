package main

import (
	"bytes"
	"encoding/base64"
	acp "github.com/coder/acp-go-sdk"
	"image"
	"image/color"
	"image/draw"
	"image/png"
)

func scenarioToolImageBatch(e *emitter) {
	firstID := nextToolID()
	e.startTool(firstID, "Read image batch", acp.ToolKindRead, map[string]any{
		"paths": []string{"batch-1.png", "batch-2.png", "batch-3.png"},
	})
	emitToolImageUpdate(e, firstID, []acp.ToolCallContent{
		toolImageContent(e, 320, 180, color.RGBA{R: 70, G: 125, B: 200, A: 255}),
		toolImageContent(e, 240, 240, color.RGBA{R: 74, G: 160, B: 110, A: 255}),
		toolImageContent(e, 180, 240, color.RGBA{R: 190, G: 110, B: 70, A: 255}),
	})
	secondID := nextToolID()
	e.startTool(secondID, "Read follow-up image", acp.ToolKindRead, map[string]any{
		"file_path": "batch-4.png",
	})
	emitToolImageUpdate(e, secondID, []acp.ToolCallContent{
		toolImageContent(e, 320, 120, color.RGBA{R: 150, G: 90, B: 180, A: 255}),
	})
}

func toolImageContent(e *emitter, width, height int, fill color.RGBA) acp.ToolCallContent {
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	draw.Draw(img, img.Bounds(), image.NewUniform(fill), image.Point{}, draw.Src)
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, img); err != nil {
		e.text(err.Error())
		return acp.ToolCallContent{}
	}
	data := base64.StdEncoding.EncodeToString(encoded.Bytes())
	return acp.ToolCallContent{
		Content: &acp.ToolCallContentContent{Content: acp.ImageBlock(data, "image/png")},
	}
}

func emitToolImageUpdate(e *emitter, id acp.ToolCallId, content []acp.ToolCallContent) {
	status := acp.ToolCallStatusCompleted
	if err := e.conn.SessionUpdate(e.ctx, acp.SessionNotification{
		SessionId: e.sid,
		Update: acp.SessionUpdate{ToolCallUpdate: &acp.SessionToolCallUpdate{
			ToolCallId: id,
			Status:     &status,
			Content:    content,
		}},
	}); err != nil {
		e.text(err.Error())
	}
}

func scenarioToolImages(e *emitter) {
	id := nextToolID()
	e.startTool(id, "Image generation", acp.ToolKindOther, map[string]any{"prompt": "image fixture"})
	img := image.NewRGBA(image.Rect(0, 0, 320, 180))
	draw.Draw(img, img.Bounds(), image.NewUniform(color.RGBA{R: 70, G: 125, B: 200, A: 255}), image.Point{}, draw.Src)
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, img); err != nil {
		e.text(err.Error())
		return
	}
	dataBytes := append(encoded.Bytes(), make([]byte, 1401438-encoded.Len())...)
	data := base64.StdEncoding.EncodeToString(dataBytes)
	e.text("The generated preview follows this answer.")
	status := acp.ToolCallStatusCompleted
	update := acp.SessionNotification{SessionId: e.sid, Update: acp.SessionUpdate{ToolCallUpdate: &acp.SessionToolCallUpdate{
		ToolCallId: id, Status: &status, RawOutput: map[string]any{"result": data},
		Content: []acp.ToolCallContent{{Content: &acp.ToolCallContentContent{Content: acp.ImageBlock(data, "image/png")}},
			{Content: &acp.ToolCallContentContent{Content: acp.ImageBlock("invalid-image", "image/png")}}},
	}}}
	for range 2 {
		if err := e.conn.SessionUpdate(e.ctx, update); err != nil {
			e.text(err.Error())
			return
		}
	}
}
