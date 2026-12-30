package shared

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"image"
	"image/color"
	_ "image/gif" // register the GIF decoder
	"image/jpeg"
	_ "image/png" // register the PNG decoder
	"strings"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp" // register the WebP decoder

	"github.com/kandev/kandev/internal/agentctl/types/deliverylimits"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
)

const (
	imageBlockType = "image"
	// maxImageData is the base64 size one standalone image event can carry
	// after its delivery envelope is reserved.
	maxImageData    = int(deliverylimits.MaxEventBytes - 2*deliverylimits.DeliveryEnvelopeAllowanceBytes)
	maxImagePixels  = 40_000_000
	imagePreviewJPG = 85
)

var imagePreviewScales = [...]float64{1, 0.75, 0.5, 0.35, 0.2}

// SplitToolImages moves image content out of a tool event into standalone
// message events, because the tool display budget cannot carry binary data.
// It also removes the same bytes from the generic output. occurrence separates
// reuses of one tool call ID within a prompt. emit reports whether
// an image identity still needs delivery; nil delivers every image.
func SplitToolImages(
	event streams.AgentEvent, generation, occurrence uint64, emit func(id string) bool,
) (streams.AgentEvent, []streams.AgentEvent) {
	if (event.Type != streams.EventTypeToolCall && event.Type != streams.EventTypeToolUpdate) || event.ToolCallID == "" {
		return event, nil
	}
	owner := fmt.Sprintf("%s\x00%s\x00%d", event.SessionID, event.ToolCallID, generation)
	if occurrence > 0 {
		owner = fmt.Sprintf("%s\x00%d", owner, occurrence)
	}
	var messages []streams.AgentEvent
	contents := make([]streams.ToolCallContentItem, 0, len(event.ToolCallContents))
	seen := make(map[string]bool)
	for _, item := range event.ToolCallContents {
		if item.Content == nil || item.Content.Type != imageBlockType {
			contents = append(contents, item)
			continue
		}
		block := *item.Content
		id := imageID("tool-image", owner, block)
		if seen[id] {
			continue
		}
		seen[id] = true
		event.NormalizedPayload = withoutPayloadImage(event.NormalizedPayload, block.Data)
		if emit != nil && !emit(id) {
			continue
		}
		messages = append(messages, streams.AgentEvent{
			Type: streams.EventTypeMessageChunk, SessionID: event.SessionID,
			ProtocolMessageID: id,
			PromptGeneration:  generation, AttemptID: event.AttemptID,
			TurnID: event.TurnID, ParentToolCallID: event.ParentToolCallID,
			ContentBlocks: []streams.ContentBlock{PrepareImage(block)},
		})
	}
	if len(seen) > 0 {
		event.ToolCallContents = contents
	}
	return event, messages
}

// SplitMessageImages moves image content out of an assistant message event into
// standalone events, so text and image delivery keep separate identities.
func SplitMessageImages(event streams.AgentEvent) (streams.AgentEvent, []streams.AgentEvent) {
	if event.Type != streams.EventTypeMessageChunk || len(event.ContentBlocks) == 0 {
		return event, nil
	}
	messages := make([]streams.AgentEvent, 0, len(event.ContentBlocks))
	for _, block := range event.ContentBlocks {
		message := event
		message.Text, message.ReplaceMessageContent = "", false
		message.ProtocolMessageID = imageID("message-image", event.SessionID+"\x00"+event.ProtocolMessageID, block)
		// A block without inline data is a reference and passes through with its
		// URI intact; only inline data is decoded and bounded.
		if block.Type == imageBlockType && block.Data != "" {
			block = PrepareImage(block)
		}
		message.ContentBlocks = []streams.ContentBlock{block}
		messages = append(messages, message)
	}
	event.ContentBlocks = nil
	return event, messages
}

func imageID(prefix, owner string, block streams.ContentBlock) string {
	data := block.Data
	if data == "" {
		data = block.URI
	}
	digest := sha256.Sum256([]byte(block.MimeType + "\x00" + data))
	return fmt.Sprintf("%s-%x", prefix, sha256.Sum256(fmt.Appendf(nil, "%s\x00%x", owner, digest)))
}

// PrepareImage returns a browser-ready inline image within the delivery limit.
// The media type comes from the decoded bytes. An image above the limit becomes
// a reduced JPEG preview. An image that cannot be decoded becomes an empty
// block, which the chat renders as unavailable.
func PrepareImage(block streams.ContentBlock) streams.ContentBlock {
	unavailable := streams.ContentBlock{Type: imageBlockType}
	data, ok := decodeImageData(block.Data)
	if !ok {
		return unavailable
	}
	config, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || config.Width <= 0 || config.Height <= 0 || int64(config.Width)*int64(config.Height) > maxImagePixels {
		return unavailable
	}
	decoded, format, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return unavailable
	}
	mimeType := "image/" + format
	if base64.StdEncoding.EncodedLen(len(data)) > maxImageData {
		if data = reducedImage(decoded); data == nil {
			return unavailable
		}
		mimeType = "image/jpeg"
	}
	return streams.ContentBlock{Type: imageBlockType, Data: base64.StdEncoding.EncodeToString(data), MimeType: mimeType}
}

// decodeImageData accepts padded, unpadded, line-wrapped and data-URL base64.
func decodeImageData(value string) ([]byte, bool) {
	if strings.HasPrefix(value, "data:") {
		_, encoded, found := strings.Cut(value, ";base64,")
		if !found {
			return nil, false
		}
		value = encoded
	}
	value = strings.TrimRight(strings.TrimSpace(value), "=")
	if value == "" {
		return nil, false
	}
	// The decoder skips line breaks inside the value.
	data, err := base64.RawStdEncoding.DecodeString(value)
	return data, err == nil
}

func reducedImage(source image.Image) []byte {
	bounds := source.Bounds()
	for _, scale := range imagePreviewScales {
		width := max(1, int(float64(bounds.Dx())*scale))
		height := max(1, int(float64(bounds.Dy())*scale))
		target := image.NewRGBA(image.Rect(0, 0, width, height))
		// JPEG has no alpha channel, so transparent areas become white.
		draw.Draw(target, target.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
		draw.ApproxBiLinear.Scale(target, target.Bounds(), source, bounds, draw.Over, nil)
		var encoded bytes.Buffer
		if err := jpeg.Encode(&encoded, target, &jpeg.Options{Quality: imagePreviewJPG}); err != nil {
			return nil
		}
		if base64.StdEncoding.EncodedLen(encoded.Len()) <= maxImageData {
			return encoded.Bytes()
		}
	}
	return nil
}

func withoutPayloadImage(payload *streams.NormalizedPayload, data string) *streams.NormalizedPayload {
	if payload == nil || payload.Generic() == nil || payload.Generic().Output == nil {
		return payload
	}
	payload = payload.Snapshot()
	payload.Generic().Output = withoutImageBytes(payload.Generic().Output, imagePayloadText(data))
	return payload
}

// imagePayloadText reduces inline image data to its bare base64 characters, so
// a data URL, wrapped lines or missing padding still match the same bytes.
func imagePayloadText(value string) string {
	if strings.HasPrefix(value, "data:") {
		if _, encoded, found := strings.Cut(value, ";base64,"); found {
			value = encoded
		}
	}
	return strings.TrimRight(strings.Join(strings.Fields(value), ""), "=")
}

// withoutImageBytes replaces output that repeats the normalized image payload.
func withoutImageBytes(value any, data string) any {
	switch v := value.(type) {
	case string:
		if len(v) > 64 {
			if candidate := imagePayloadText(v); len(candidate) > 64 && strings.HasPrefix(data, candidate) {
				return "[image content]"
			}
		}
	case map[string]any:
		result := make(map[string]any, len(v))
		for key, child := range v {
			result[key] = withoutImageBytes(child, data)
		}
		return result
	case []any:
		result := make([]any, len(v))
		for index, child := range v {
			result[index] = withoutImageBytes(child, data)
		}
		return result
	}
	return value
}
