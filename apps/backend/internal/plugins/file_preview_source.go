package plugins

import (
	"context"
	"errors"
	"io"

	"github.com/kandev/kandev/internal/agentctl/types"
)

var ErrFilePreviewTooLarge = errors.New("file preview limit exceeded")

// FilePreviewSource binds a selected file to its original authorized execution.
type FilePreviewSource struct {
	WorkspaceID, Path, ExecutionLabel string
	External                          bool
	SizeBytes                         int64
	ReadRange                         func(context.Context, types.FilePreviewRange, io.Writer) error
	Read                              func(context.Context, io.Writer) error
	Validate                          func(context.Context) error
	Close                             func()
}

func (s *Service) SetFilePreviewBackend(prepare func(context.Context, string, string, string, string) (*FilePreviewSource, error)) {
	s.filePreviewBackend = prepare
}
