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

func scenarioToolImages(e *emitter) {
	id := acp.ToolCallId(nextToolID())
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
