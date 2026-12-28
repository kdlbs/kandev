package types

import "fmt"

// FileTooLargeError reports a file above the editor read limit. Size is the
// file's full size in bytes.
type FileTooLargeError struct {
	Size int64
}

func (e *FileTooLargeError) Error() string {
	return fmt.Sprintf("file too large to open (%d bytes, max 10MB)", e.Size)
}
