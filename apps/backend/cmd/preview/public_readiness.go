package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/kdlbs/kandev/apps/backend/internal/common/httpmw"
)

const (
	previewPublicReadinessTimeout = 45 * time.Second
	previewPublicRetryDelay       = 2 * time.Second
	previewHTMLReadLimit          = 2 << 20
	previewModuleReadLimit        = 8 << 20
)

var errPreviewResponseTooLarge = errors.New("preview response exceeds read limit")

type publicReadinessOptions struct {
	timeout    time.Duration
	retryDelay time.Duration
	client     *http.Client
}

// checkPublicPreview verifies the deployed preview through its public origin
// after the localhost readiness probe passes.
func checkPublicPreview(ctx context.Context, previewURL string) error {
	return checkPublicPreviewWithOptions(ctx, previewURL, publicReadinessOptions{
		timeout:    previewPublicReadinessTimeout,
		retryDelay: previewPublicRetryDelay,
	})
}

func checkPublicPreviewWithOptions(ctx context.Context, previewURL string, opts publicReadinessOptions) error {
	origin, err := httpmw.NormalizePreviewOrigin(previewURL)
	if err != nil {
		return err
	}
	originURL, err := url.Parse(origin)
	if err != nil {
		return fmt.Errorf("parse preview origin: %w", err)
	}
	client := previewReadinessClient(opts.client)
	deadlineCtx, cancel := context.WithTimeout(ctx, opts.timeout)
	defer cancel()

	var lastErr error
	for {
		err := checkPublicPreviewOnce(deadlineCtx, client, originURL)
		if err == nil {
			return nil
		}
		if deadlineCtx.Err() != nil {
			return previewReadinessDeadlineError(opts.timeout, err, lastErr)
		}
		if !isRetryablePreviewError(err) {
			return err
		}
		lastErr = err
		select {
		case <-deadlineCtx.Done():
			return previewReadinessDeadlineError(opts.timeout, lastErr, nil)
		case <-time.After(opts.retryDelay):
		}
	}
}

func previewReadinessDeadlineError(timeout time.Duration, current, previous error) error {
	err := fmt.Errorf("public readiness did not pass within %s: %w", timeout, current)
	if previous != nil && previous.Error() != current.Error() {
		return fmt.Errorf("%w; previous attempt: %v", err, previous)
	}
	return err
}

func checkPublicPreviewOnce(ctx context.Context, client *http.Client, origin *url.URL) error {
	originText := origin.String()
	pageURL := originText + "/"
	page, err := fetchPreviewResponse(ctx, client, pageURL, "", previewHTMLReadLimit)
	if err != nil {
		return fmt.Errorf("public HTML: %w", err)
	}
	if !isHTMLMediaType(page.contentType) {
		return fmt.Errorf("public HTML: %s returned content type %q", pageURL, page.contentType)
	}
	entryURL, err := previewEntryModuleURL(origin, string(page.body))
	if err != nil {
		return fmt.Errorf("public HTML: %w", err)
	}
	module, err := fetchPreviewResponse(ctx, client, entryURL.String(), originText, previewModuleReadLimit)
	if err != nil {
		return fmt.Errorf("entry module: %w", err)
	}
	if len(module.body) == 0 {
		return fmt.Errorf("entry module: %s returned an empty body", entryURL.String())
	}
	if !isJavaScriptMediaType(module.contentType) {
		return fmt.Errorf("entry module: %s returned content type %q", entryURL.String(), module.contentType)
	}
	return nil
}

func previewEntryModuleURL(origin *url.URL, indexHTML string) (*url.URL, error) {
	base, err := previewDocumentBase(origin, indexHTML)
	if err != nil {
		return nil, err
	}
	src, err := viteEntryModuleSrc(indexHTML)
	if err != nil {
		return nil, err
	}
	ref, err := parseViteAssetReference(src)
	if err != nil {
		return nil, err
	}
	resolved := base.ResolveReference(ref)
	if resolved.Scheme != origin.Scheme || resolved.Host != origin.Host {
		return nil, fmt.Errorf("vite entry %q left the preview origin", src)
	}
	return resolved, nil
}

func previewDocumentBase(origin *url.URL, indexHTML string) (*url.URL, error) {
	href, ok, err := activeBaseHref(indexHTML)
	if err != nil {
		return nil, err
	}
	if !ok {
		return origin, nil
	}
	ref, err := url.Parse(strings.TrimSpace(href))
	if err != nil {
		return nil, fmt.Errorf("parse base href %q: %w", href, err)
	}
	base := origin.ResolveReference(ref)
	if base.Scheme != origin.Scheme || base.Host != origin.Host {
		return nil, fmt.Errorf("base href %q must stay on the preview origin", href)
	}
	return base, nil
}

type previewResponse struct {
	body        []byte
	contentType string
}

func fetchPreviewResponse(ctx context.Context, client *http.Client, rawURL, origin string, limit int64) (previewResponse, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return previewResponse{}, err
	}
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	req.Header.Set("User-Agent", "kandev-preview-readiness")
	resp, err := client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return previewResponse{}, ctx.Err()
		}
		return previewResponse{}, retryablePreviewError(fmt.Errorf("request %s: %w", rawURL, err))
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode >= http.StatusInternalServerError {
		return previewResponse{}, retryablePreviewError(fmt.Errorf("request %s: status %d", rawURL, resp.StatusCode))
	}
	if resp.StatusCode != http.StatusOK {
		return previewResponse{}, fmt.Errorf("request %s: status %d", rawURL, resp.StatusCode)
	}
	body, err := readPreviewBody(resp.Body, limit)
	if err != nil {
		if errors.Is(err, errPreviewResponseTooLarge) {
			return previewResponse{}, fmt.Errorf("read %s: %w", rawURL, err)
		}
		if ctx.Err() != nil {
			return previewResponse{}, ctx.Err()
		}
		return previewResponse{}, retryablePreviewError(fmt.Errorf("read %s: %w", rawURL, err))
	}
	return previewResponse{body: body, contentType: resp.Header.Get("Content-Type")}, nil
}

func previewReadinessClient(base *http.Client) *http.Client {
	client := &http.Client{Transport: http.DefaultTransport}
	if base != nil {
		*client = *base
	}
	client.Jar = nil
	client.CheckRedirect = func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}
	return client
}

func readPreviewBody(body io.Reader, limit int64) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(body, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("%w (%d bytes)", errPreviewResponseTooLarge, limit)
	}
	return data, nil
}

func isHTMLMediaType(value string) bool {
	mediaType, _, err := mime.ParseMediaType(value)
	if err != nil {
		return false
	}
	return mediaType == "text/html" || mediaType == "application/xhtml+xml"
}

func isJavaScriptMediaType(value string) bool {
	mediaType, _, err := mime.ParseMediaType(value)
	if err != nil {
		return false
	}
	switch mediaType {
	case "text/javascript", "application/javascript", "application/x-javascript",
		"text/ecmascript", "application/ecmascript":
		return true
	default:
		return false
	}
}

type retryablePreviewErrorType struct {
	err error
}

func (e retryablePreviewErrorType) Error() string { return e.err.Error() }
func (e retryablePreviewErrorType) Unwrap() error { return e.err }

func retryablePreviewError(err error) error {
	return retryablePreviewErrorType{err: err}
}

func isRetryablePreviewError(err error) bool {
	var retryable retryablePreviewErrorType
	return errors.As(err, &retryable)
}
