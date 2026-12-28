package types

import (
	"fmt"
	"io"
	"net/http"
)

// WorkspaceDownloadRequest selects one workspace file and forwards the caller's
// range and conditional headers.
type WorkspaceDownloadRequest struct {
	// Method is GET, or HEAD to check availability without a body.
	Method string
	Path   string
	Repo   string
	Header http.Header
}

// WorkspaceDownload is an open download. Callers must close Body, which also
// ends the upstream transfer.
type WorkspaceDownload struct {
	StatusCode int
	Header     http.Header
	Body       io.ReadCloser
}

// WorkspaceDownloadReasonFileNotFound marks a refusal for a missing file. Helpers that
// predate the reason header answer a missing file with a JSON 404; a route the helper
// lacks answers with plain text.
const WorkspaceDownloadReasonFileNotFound = "file_not_found"

// WorkspaceDownloadReasonHeader carries the refusal reason as a header, so a HEAD check
// (which has no body) reports it too.
const WorkspaceDownloadReasonHeader = "X-Workspace-Download-Reason"

// WorkspaceDownloadError is a download that agentctl refused to start.
type WorkspaceDownloadError struct {
	StatusCode int
	Message    string
	Reason     string
}

func (e *WorkspaceDownloadError) Error() string {
	return fmt.Sprintf("workspace download refused with status %d: %s", e.StatusCode, e.Message)
}
