package hostusage

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
)

// postRefresh performs one provider refresh exchange. Errors carry only the
// HTTP status: a provider error body can echo request credentials, so it never
// reaches a caller or a log line.
func (a *Adapter) postRefresh(ctx context.Context, endpoint string, payload any) ([]byte, error) {
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("encode request: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := a.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("http: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read response: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, &refreshStatusError{status: resp.StatusCode}
	}
	return respBody, nil
}

type refreshStatusError struct {
	status int
}

func (e *refreshStatusError) Error() string {
	return fmt.Sprintf("status %d", e.status)
}

func isDefinitiveRefreshError(err error) bool {
	var statusErr *refreshStatusError
	if !errors.As(err, &statusErr) {
		return false
	}
	return statusErr.status == http.StatusBadRequest ||
		statusErr.status == http.StatusUnauthorized ||
		statusErr.status == http.StatusForbidden
}
