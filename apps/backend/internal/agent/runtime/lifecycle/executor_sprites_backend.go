package lifecycle

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	sprites "github.com/superfly/sprites-go"
	spritesv2 "github.com/superfly/sprites-go/v2"

	spritesutil "github.com/kandev/kandev/internal/sprites"
)

func safeSpriteProviderError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	if errors.Is(err, spritesutil.ErrSpriteNotFound) {
		return fmt.Errorf("%w", spritesutil.ErrSpriteNotFound)
	}
	var apiErr *sprites.APIError
	if errors.As(err, &apiErr) && apiErr.StatusCode > 0 {
		return fmt.Errorf("sprite provider request failed with HTTP %d", apiErr.StatusCode)
	}
	var apiV2Err *spritesv2.Error
	if errors.As(err, &apiV2Err) && apiV2Err.StatusCode > 0 {
		return fmt.Errorf("sprite provider request failed with HTTP %d", apiV2Err.StatusCode)
	}
	return err
}

type definiteSpriteCreateRefusalError struct{ cause error }

func (e *definiteSpriteCreateRefusalError) Error() string { return e.cause.Error() }

func (e *definiteSpriteCreateRefusalError) Unwrap() error { return e.cause }

func isDefiniteSpriteCreateStatus(status int) bool {
	// A timeout or a rate limit does not prove that nothing was created.
	return status >= http.StatusBadRequest && status < http.StatusInternalServerError &&
		status != http.StatusRequestTimeout && status != http.StatusTooManyRequests
}

func isDefiniteSpriteCreateRefusal(err error) bool {
	var refusal *definiteSpriteCreateRefusalError
	if errors.As(err, &refusal) {
		return true
	}
	var apiErr *sprites.APIError
	if errors.As(err, &apiErr) {
		return isDefiniteSpriteCreateStatus(apiErr.StatusCode)
	}
	var apiV2Err *spritesv2.Error
	if errors.As(err, &apiV2Err) {
		return isDefiniteSpriteCreateStatus(apiV2Err.StatusCode)
	}
	return false
}

const (
	defaultSpritesAPIBaseURL = "https://api.sprites.dev"
	spritesAPIVersion        = "2026-12-01"
	spritesMetadataLimit     = 1 << 20
)

type spriteBackend string

const (
	spriteBackendV1 spriteBackend = "sprites_1"
	spriteBackendV2 spriteBackend = "sprites_2"
)

func (r *SpritesExecutor) readSpriteBackend(ctx context.Context, token, name string) (spriteBackend, error) {
	baseURL := strings.TrimSpace(r.spriteAPIBaseURL)
	if baseURL == "" {
		baseURL = defaultSpritesAPIBaseURL
	}
	return readSpriteBackend(ctx, token, name, baseURL)
}

func readSpriteBackend(ctx context.Context, token, name, baseURL string) (spriteBackend, error) {
	details, err := readSpriteDetails(ctx, token, name, baseURL)
	if err != nil {
		return "", err
	}
	return spriteBackendFromDetails(name, *details)
}

func readSpriteDetails(ctx context.Context, token, name, baseURL string) (*spriteBackendDetails, error) {
	if strings.TrimSpace(token) == "" || strings.TrimSpace(name) == "" {
		return nil, fmt.Errorf("sprite identity is incomplete")
	}
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if baseURL == "" {
		baseURL = defaultSpritesAPIBaseURL
	}
	endpoint := strings.TrimRight(baseURL, "/") + "/v1/sprites/" + url.PathEscape(name)
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, fmt.Errorf("create Sprite details request: %w", err)
	}
	request.Header.Set("Authorization", "Bearer "+token)
	request.Header.Set("Sprites-Api-Version", spritesAPIVersion)

	client := &http.Client{Timeout: 15 * time.Second}
	response, err := client.Do(request)
	if err != nil {
		return nil, fmt.Errorf("read Sprite details: %w", err)
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode == http.StatusNotFound {
		return nil, fmt.Errorf("%w: Sprite %s", spritesutil.ErrSpriteNotFound, name)
	}
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("read Sprite details failed with HTTP %d", response.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(response.Body, spritesMetadataLimit+1))
	if err != nil {
		return nil, fmt.Errorf("read Sprite details response: %w", err)
	}
	if len(body) > spritesMetadataLimit {
		return nil, fmt.Errorf("sprite details response exceeds %d bytes", spritesMetadataLimit)
	}
	var details spriteBackendDetails
	if err := json.Unmarshal(body, &details); err != nil {
		return nil, fmt.Errorf("parse Sprite details: %w", err)
	}
	return &details, nil
}

type spriteBackendDetails struct {
	Status    string                 `json:"status"`
	CreatedAt time.Time              `json:"created_at"`
	Name      string                 `json:"name"`
	Backend   *string                `json:"backend"`
	Data      *spriteBackendResource `json:"data"`
}

type spriteBackendResource struct {
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"created_at"`
	Name      string    `json:"name"`
	Backend   *string   `json:"backend"`
}

func spriteBackendFromDetails(name string, details spriteBackendDetails) (spriteBackend, error) {
	resourceName := details.Name
	backend := details.Backend
	if details.Data != nil {
		if err := validateSpriteBackendData(name, resourceName, backend, details.Data); err != nil {
			return "", err
		}
		if resourceName == "" {
			resourceName = details.Data.Name
		}
		if backend == nil {
			backend = details.Data.Backend
		}
	}
	if resourceName != name {
		return "", fmt.Errorf("sprite details returned a different resource")
	}
	if backend == nil {
		return "", fmt.Errorf("sprite backend is not reported by the provider")
	}
	switch spriteBackend(*backend) {
	case spriteBackendV1, spriteBackendV2:
		return spriteBackend(*backend), nil
	default:
		return "", fmt.Errorf("sprite backend %q is not supported", *backend)
	}
}

func validateSpriteBackendData(name, resourceName string, backend *string, data *spriteBackendResource) error {
	if data.Name != "" && data.Name != name {
		return fmt.Errorf("sprite details returned a different resource")
	}
	if resourceName != "" && data.Name != "" && resourceName != data.Name {
		return fmt.Errorf("sprite details returned conflicting resource identities")
	}
	if backend != nil && data.Backend != nil && *backend != *data.Backend {
		return fmt.Errorf("sprite details returned conflicting backend identities")
	}
	return nil
}

func resolveSpriteBackendBinding(actual spriteBackend, saved string, reconnect bool) error {
	if !reconnect || saved == "" {
		return nil
	}
	if string(actual) != saved {
		return fmt.Errorf("saved Sprite backend binding does not match the provider resource")
	}
	return nil
}
