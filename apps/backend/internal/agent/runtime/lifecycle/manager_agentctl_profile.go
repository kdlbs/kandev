package lifecycle

import (
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

const (
	agentctlProfileHeap   = "heap"
	agentctlProfileAllocs = "allocs"
	agentctlProfileMemory = "memory"
)

// AgentctlProfileError carries a sanitized HTTP status for a failed capture.
type AgentctlProfileError struct {
	Status int
	Err    error
}

func (e *AgentctlProfileError) Error() string {
	return fmt.Sprintf("agentctl profile capture failed (%d)", e.Status)
}
func (e *AgentctlProfileError) Unwrap() error   { return e.Err }
func (e *AgentctlProfileError) StatusCode() int { return e.Status }

type profileFile struct {
	*os.File
	dir string
}

func (f *profileFile) Close() error {
	err := f.File.Close()
	cleanupErr := os.RemoveAll(f.dir)
	return errors.Join(err, cleanupErr)
}

// CaptureAgentctlProfile releases the execution lease before returning the private capture.
func (m *Manager) CaptureAgentctlProfile(ctx context.Context, sessionID, profile string) (io.ReadCloser, error) {
	if !isAgentctlProfile(profile) {
		return profileFailure(http.StatusBadRequest, nil)
	}
	execution, ok := m.GetExecutionBySessionID(sessionID)
	if !ok || execution == nil {
		return profileFailure(http.StatusNotFound, nil)
	}
	if !execution.agentctlLifecycleMu.TryRLock() {
		return profileFailure(http.StatusServiceUnavailable, nil)
	}
	defer execution.agentctlLifecycleMu.RUnlock()
	client := execution.currentAgentCtlClient()
	if client == nil {
		return profileFailure(http.StatusServiceUnavailable, nil)
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	response, err := client.AgentctlProfile(ctx, profile)
	if err != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return profileFailure(http.StatusGatewayTimeout, err)
		}
		return profileFailure(http.StatusServiceUnavailable, err)
	}
	defer func() { _ = response.Body.Close() }()
	return captureAgentctlProfileResponse(ctx, response, profile)
}

// captureAgentctlProfileResponse copies a successful helper response into a
// private file and returns it rewound, after checking it is the requested format.
func captureAgentctlProfileResponse(ctx context.Context, response *http.Response, profile string) (io.ReadCloser, error) {
	switch {
	case response.StatusCode == http.StatusNotFound:
		return profileFailure(http.StatusServiceUnavailable, nil)
	case response.StatusCode != http.StatusOK:
		return profileFailure(http.StatusBadGateway, nil)
	}
	limit := agentctlProfileLimit(profile)
	if response.ContentLength > limit {
		return profileFailure(http.StatusBadGateway, nil)
	}
	dir, err := os.MkdirTemp("", "kandev-agentctl-profile-")
	if err != nil {
		return profileFailure(http.StatusServiceUnavailable, err)
	}
	file, err := os.OpenFile(filepath.Join(dir, "profile"), os.O_CREATE|os.O_EXCL|os.O_RDWR, 0600)
	if err != nil {
		_ = os.RemoveAll(dir)
		return profileFailure(http.StatusServiceUnavailable, err)
	}
	capture := &profileFile{File: file, dir: dir}
	if err := copyAgentctlProfile(ctx, file, response.Body, limit); err != nil {
		_ = capture.Close()
		return nil, err
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		_ = capture.Close()
		return profileFailure(http.StatusServiceUnavailable, err)
	}
	if err := validateAgentctlProfile(file, profile); err != nil {
		_ = capture.Close()
		return profileFailure(http.StatusBadGateway, err)
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		_ = capture.Close()
		return profileFailure(http.StatusServiceUnavailable, err)
	}
	return capture, nil
}

func profileFailure(status int, err error) (io.ReadCloser, error) {
	return nil, &AgentctlProfileError{Status: status, Err: err}
}

func isAgentctlProfile(profile string) bool {
	return profile == agentctlProfileHeap || profile == agentctlProfileAllocs || profile == agentctlProfileMemory
}

func agentctlProfileLimit(profile string) int64 {
	if profile == agentctlProfileMemory {
		return 1 << 20
	}
	return 64 << 20
}

func copyAgentctlProfile(ctx context.Context, dst io.Writer, src io.Reader, limit int64) error {
	count, err := io.CopyBuffer(dst, io.LimitReader(src, limit+1), make([]byte, 32<<10))
	if err == nil && count <= limit {
		return nil
	}
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return &AgentctlProfileError{Status: http.StatusGatewayTimeout, Err: err}
	}
	var pathErr *os.PathError
	if errors.As(err, &pathErr) {
		return &AgentctlProfileError{Status: http.StatusServiceUnavailable, Err: err}
	}
	return &AgentctlProfileError{Status: http.StatusBadGateway, Err: err}
}

// validateAgentctlProfile rejects any 200 response that is not the requested
// format: a complete, non-empty gzip stream for pprof, or memory statistics JSON.
func validateAgentctlProfile(src io.Reader, profile string) error {
	if profile == agentctlProfileMemory {
		return validateAgentctlMemoryStats(src)
	}
	reader, err := gzip.NewReader(src)
	if err != nil {
		return err
	}
	defer func() { _ = reader.Close() }()
	const maxExpanded = 512 << 20
	size, err := io.Copy(io.Discard, io.LimitReader(reader, maxExpanded+1))
	if err != nil {
		return err
	}
	if size == 0 || size > maxExpanded {
		return errors.New("profile size out of range")
	}
	return nil
}

func validateAgentctlMemoryStats(src io.Reader) error {
	var stats struct {
		HeapAllocMB *float64 `json:"heap_alloc_mb"`
	}
	data, err := io.ReadAll(src)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(data, &stats); err != nil {
		return err
	}
	if stats.HeapAllocMB == nil {
		return errors.New("memory statistics missing")
	}
	return nil
}
