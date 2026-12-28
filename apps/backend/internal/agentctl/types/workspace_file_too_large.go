package types

import "fmt"

// FileTooLargeError reports a file above the editor read limit. Size is the
// file's full size in bytes.
type FileTooLargeError struct {
	Size int64
}

// FileTooLargeMessagePrefix opens the message of an over-limit file. Helpers before
// the 413 status sent it with a 400, so clients match the prefix to recognize them.
const FileTooLargeMessagePrefix = "file too large to open"

// LegacyFileTooLargeMessage is the message of an over-limit file from the helper that
// predates the download route.
const LegacyFileTooLargeMessage = "file too large (max 10MB)"

func (e *FileTooLargeError) Error() string {
	return fmt.Sprintf("%s (%d bytes, max 10MB)", FileTooLargeMessagePrefix, e.Size)
}
