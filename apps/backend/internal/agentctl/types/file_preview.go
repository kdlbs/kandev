package types

import "errors"

var ErrFilePreviewLimit = errors.New("file preview limit exceeded")

// FilePreviewMetadata describes a metadata-only selection on one agentctl instance.
// Token is a mode-specific read handle, never a grant of user permission.
type FilePreviewMetadata struct {
	ReadMode  string `json:"read_mode,omitempty"`
	Token     string `json:"token"`
	Path      string `json:"path"`
	External  bool   `json:"external"`
	SizeBytes int64  `json:"size_bytes"`
}

const (
	PreviewRangeMode  = "range"
	MaxRangeFileBytes = 1 << 30
	MaxPreviewRange   = 256 << 10
)

type FilePreviewRange struct {
	Offset *int64 `json:"offset"`
	Length int64  `json:"length"`
}

func (r FilePreviewRange) Valid(size int64) bool {
	return r.Offset != nil && *r.Offset >= 0 && r.Length > 0 && r.Length <= MaxPreviewRange && r.Length <= size-*r.Offset
}

func PreviewLimit(mode string) int64 {
	switch mode {
	case "":
		return 64 << 20
	case PreviewRangeMode:
		return MaxRangeFileBytes
	default:
		return -1
	}
}
