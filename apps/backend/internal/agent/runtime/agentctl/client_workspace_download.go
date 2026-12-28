package client

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	agentctltypes "github.com/kandev/kandev/internal/agentctl/types"
)

const (
	workspaceDownloadOpenTimeout   = 60 * time.Second
	workspaceDownloadMaxErrorBytes = 16 * 1024
)

var workspaceDownloadRequestHeaders = []string{
	"Range", "If-Range", "If-Match", "If-None-Match", "If-Modified-Since", "If-Unmodified-Since",
}

// OpenWorkspaceFileDownload starts streaming one workspace file. Only the wait
// for response headers is bounded; the body lasts as long as ctx.
func (c *Client) OpenWorkspaceFileDownload(
	ctx context.Context, request agentctltypes.WorkspaceDownloadRequest,
) (*agentctltypes.WorkspaceDownload, error) {
	return c.openWorkspaceFileDownload(ctx, request, workspaceDownloadOpenTimeout)
}

func (c *Client) openWorkspaceFileDownload(
	ctx context.Context, request agentctltypes.WorkspaceDownloadRequest, openTimeout time.Duration,
) (*agentctltypes.WorkspaceDownload, error) {
	query := url.Values{"path": {request.Path}}
	if request.Repo != "" {
		query.Set("repo", request.Repo)
	}
	ctx, cancel := context.WithCancel(ctx)
	req, err := http.NewRequestWithContext(
		ctx, request.Method, c.baseURL+"/api/v1/workspace/file/download?"+query.Encode(), nil,
	)
	if err != nil {
		cancel()
		return nil, fmt.Errorf("create workspace download request: %w", err)
	}
	for _, name := range workspaceDownloadRequestHeaders {
		if value := request.Header.Get(name); value != "" {
			req.Header.Set(name, value)
		}
	}
	// Transparent decompression would hide the content length and break ranges.
	req.Header.Set("Accept-Encoding", "identity")

	openTimer := time.AfterFunc(openTimeout, cancel)
	resp, err := c.workspaceDownloadHTTPClient().Do(req)
	if err != nil {
		openTimer.Stop()
		cancel()
		return nil, fmt.Errorf("open workspace download: %w", err)
	}
	body := &workspaceDownloadBody{ReadCloser: resp.Body, cancel: cancel}
	// The timer also bounds reading a refusal body, so it stops only after the check.
	checkErr := checkWorkspaceDownloadResponse(resp)
	timedOut := !openTimer.Stop()
	if checkErr != nil {
		_ = body.Close()
		return nil, checkErr
	}
	if timedOut {
		_ = body.Close()
		return nil, fmt.Errorf("open workspace download: no response within %s", openTimeout)
	}
	return &agentctltypes.WorkspaceDownload{StatusCode: resp.StatusCode, Header: resp.Header, Body: body}, nil
}

func (c *Client) workspaceDownloadHTTPClient() *http.Client {
	httpClient := *c.longRunningHTTPClient
	httpClient.Timeout = 0
	httpClient.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &httpClient
}

func checkWorkspaceDownloadResponse(resp *http.Response) error {
	switch resp.StatusCode {
	case http.StatusOK, http.StatusPartialContent:
		// Without a length, a connection lost midway would read as a complete file.
		if resp.ContentLength < 0 {
			return fmt.Errorf("open workspace download: response has no content length")
		}
		return nil
	case http.StatusNotModified, http.StatusPreconditionFailed, http.StatusRequestedRangeNotSatisfiable:
		return nil
	}
	var payload struct {
		Error string `json:"error"`
	}
	// A HEAD check has no body, so the reason travels in a header.
	_ = json.NewDecoder(io.LimitReader(resp.Body, workspaceDownloadMaxErrorBytes)).Decode(&payload)
	return &agentctltypes.WorkspaceDownloadError{
		StatusCode: resp.StatusCode,
		Message:    payload.Error,
		Reason:     workspaceDownloadRefusalReason(resp),
	}
}

// workspaceDownloadRefusalReason reads the reason from its header. A helper from before
// the header answered a missing file with a JSON 404, which a missing route never does.
func workspaceDownloadRefusalReason(resp *http.Response) string {
	if reason := resp.Header.Get(agentctltypes.WorkspaceDownloadReasonHeader); reason != "" {
		return reason
	}
	if resp.StatusCode == http.StatusNotFound && strings.HasPrefix(resp.Header.Get("Content-Type"), "application/json") {
		return agentctltypes.WorkspaceDownloadReasonFileNotFound
	}
	return ""
}

type workspaceDownloadBody struct {
	io.ReadCloser
	cancel context.CancelFunc
}

func (b *workspaceDownloadBody) Close() error {
	b.cancel()
	return b.ReadCloser.Close()
}
