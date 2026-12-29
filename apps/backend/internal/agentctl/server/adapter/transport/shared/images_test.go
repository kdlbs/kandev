package shared

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"math/rand"
	"testing"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/stretchr/testify/require"
)

func encodePNG(t *testing.T, img image.Image) []byte {
	t.Helper()
	var encoded bytes.Buffer
	require.NoError(t, png.Encode(&encoded, img))
	return encoded.Bytes()
}

func TestPrepareImageAcceptsProviderVariants(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 40, 40))
	pngBytes := encodePNG(t, img)
	var jpegBytes bytes.Buffer
	require.NoError(t, jpeg.Encode(&jpegBytes, img, nil))
	std := base64.StdEncoding.EncodeToString
	webp := "UklGRhoAAABXRUJQVlA4TA0AAAAvAAAAEAcQERGIiP4HAA=="
	wrapped := std(pngBytes)[:20] + "\r\n" + std(pngBytes)[20:] + "\n"
	for name, test := range map[string]struct{ data, mime, wantData, wantMime string }{
		"webp":              {webp, "image/webp", webp, "image/webp"},
		"mislabelled jpeg":  {std(jpegBytes.Bytes()), "image/png", std(jpegBytes.Bytes()), "image/jpeg"},
		"jpg alias":         {std(jpegBytes.Bytes()), "image/jpg", std(jpegBytes.Bytes()), "image/jpeg"},
		"missing mime":      {std(pngBytes), "", std(pngBytes), "image/png"},
		"data url":          {"data:image/png;base64," + std(pngBytes), "image/png", std(pngBytes), "image/png"},
		"wrapped base64":    {wrapped, "image/png", std(pngBytes), "image/png"},
		"unpadded base64":   {base64.RawStdEncoding.EncodeToString(pngBytes), "image/png", std(pngBytes), "image/png"},
		"not base64":        {"invalid-image", "image/png", "", ""},
		"not an image":      {std([]byte("plain text")), "image/png", "", ""},
		"truncated image":   {std(pngBytes[:len(pngBytes)/2]), "image/png", "", ""},
		"executor uri only": {"", "image/png", "", ""},
	} {
		t.Run(name, func(t *testing.T) {
			got := PrepareImage(streams.ContentBlock{Type: "image", Data: test.data, MimeType: test.mime, URI: "/executor/image"})
			require.Equal(t, streams.ContentBlock{Type: "image", Data: test.wantData, MimeType: test.wantMime}, got)
		})
	}
}

func TestPrepareImageReducesOversizedImage(t *testing.T) {
	random := rand.New(rand.NewSource(1))
	img := image.NewNRGBA(image.Rect(0, 0, 1400, 1400))
	for i := range img.Pix {
		img.Pix[i] = uint8(random.Intn(256))
	}
	// A transparent corner must not turn black in the JPEG preview.
	for y := range 200 {
		for x := range 200 {
			img.SetNRGBA(x, y, color.NRGBA{})
		}
	}
	source := base64.StdEncoding.EncodeToString(encodePNG(t, img))
	require.Greater(t, len(source), maxImageData)

	got := PrepareImage(streams.ContentBlock{Type: "image", Data: source, MimeType: "image/png"})
	require.Equal(t, "image/jpeg", got.MimeType)
	require.LessOrEqual(t, len(got.Data), maxImageData)
	data, err := base64.StdEncoding.DecodeString(got.Data)
	require.NoError(t, err)
	preview, err := jpeg.Decode(bytes.NewReader(data))
	require.NoError(t, err)
	require.Equal(t, preview.Bounds().Dx(), preview.Bounds().Dy())
	red, _, _, _ := preview.At(5, 5).RGBA()
	require.Greater(t, red>>8, uint32(240))
}

func TestPrepareImageRejectsPixelBomb(t *testing.T) {
	data := encodePNG(t, image.NewGray(image.Rect(0, 0, 8000, 5001)))
	got := PrepareImage(streams.ContentBlock{Type: "image", Data: base64.StdEncoding.EncodeToString(data), MimeType: "image/png"})
	require.Equal(t, streams.ContentBlock{Type: "image"}, got)
}

func TestSplitMessageImagesKeepsReferencesWithoutBytes(t *testing.T) {
	reference := streams.ContentBlock{Type: "image", URI: "https://example.com/a.png"}
	_, messages := SplitMessageImages(streams.AgentEvent{
		Type: streams.EventTypeMessageChunk, SessionID: "native", ProtocolMessageID: "answer",
		ContentBlocks: []streams.ContentBlock{reference},
	})
	require.Len(t, messages, 1)
	require.Equal(t, []streams.ContentBlock{reference}, messages[0].ContentBlocks)
}

func TestWithoutPayloadImageMatchesEncodedForms(t *testing.T) {
	pngBytes := encodePNG(t, image.NewRGBA(image.Rect(0, 0, 40, 40)))
	plain := base64.StdEncoding.EncodeToString(pngBytes)
	wrapped := plain[:40] + "\n" + plain[40:]
	unpadded := base64.RawStdEncoding.EncodeToString(pngBytes)
	for name, output := range map[string]string{
		"plain":    plain,
		"data url": "data:image/png;base64," + plain,
		"wrapped":  wrapped,
		"unpadded": unpadded,
		"prefix":   plain[:len(plain)-16],
	} {
		t.Run(name, func(t *testing.T) {
			payload := streams.NewGeneric("other", nil)
			payload.Generic().Output = map[string]any{"result": output, "status": "completed"}
			got := withoutPayloadImage(payload, plain).Generic().Output.(map[string]any)
			require.Equal(t, "[image content]", got["result"])
			require.Equal(t, "completed", got["status"])
		})
	}
	payload := streams.NewGeneric("other", nil)
	payload.Generic().Output = map[string]any{"result": "ordinary text output that is long enough to be checked against the image"}
	got := withoutPayloadImage(payload, plain).Generic().Output.(map[string]any)
	require.Equal(t, "ordinary text output that is long enough to be checked against the image", got["result"])
}
