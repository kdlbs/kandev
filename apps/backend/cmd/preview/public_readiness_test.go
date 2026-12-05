package main

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"
)

const (
	previewTestOrigin    = "https://preview.example"
	previewTestIndexHTML = `<!doctype html><html><head><script type="module" crossorigin src="/assets/index-abc123.js"></script></head><body><div id="root"></div></body></html>`
)

type previewRoundTripFunc func(*http.Request) (*http.Response, error)

func (f previewRoundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

type previewRequestRecord struct {
	url         string
	origin      string
	escapedPath string
}

type previewRequestLog struct {
	mu       sync.Mutex
	requests []previewRequestRecord
}

func (l *previewRequestLog) record(req *http.Request) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.requests = append(l.requests, previewRequestRecord{
		url:         req.URL.String(),
		origin:      req.Header.Get("Origin"),
		escapedPath: req.URL.EscapedPath(),
	})
}

func (l *previewRequestLog) snapshot() []previewRequestRecord {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]previewRequestRecord(nil), l.requests...)
}

func previewTestOptions(transport http.RoundTripper) publicReadinessOptions {
	return publicReadinessOptions{
		timeout:    5 * time.Second,
		retryDelay: time.Millisecond,
		client:     &http.Client{Transport: transport},
	}
}

func previewTestResponse(req *http.Request, status int, contentType, body string) *http.Response {
	return &http.Response{
		StatusCode:    status,
		Status:        fmt.Sprintf("%d %s", status, http.StatusText(status)),
		Header:        http.Header{"Content-Type": []string{contentType}},
		Body:          io.NopCloser(strings.NewReader(body)),
		ContentLength: int64(len(body)),
		Request:       req,
	}
}

func previewTestStatusResponse(req *http.Request, status int) *http.Response {
	return previewTestResponse(req, status, "text/plain", http.StatusText(status))
}

func previewTestRedirectResponse(req *http.Request, location string) *http.Response {
	resp := previewTestResponse(req, http.StatusFound, "text/plain", "")
	resp.Header.Set("Location", location)
	return resp
}

type interruptedPreviewBody struct {
	data []byte
	err  error
}

func (b *interruptedPreviewBody) Read(p []byte) (int, error) {
	if len(b.data) > 0 {
		n := copy(p, b.data)
		b.data = b.data[n:]
		return n, nil
	}
	return 0, b.err
}

func (b *interruptedPreviewBody) Close() error { return nil }

func previewTestInterruptedResponse(req *http.Request, data []byte, err error) *http.Response {
	resp := previewTestResponse(req, http.StatusOK, "text/html; charset=utf-8", "")
	resp.Body = &interruptedPreviewBody{data: data, err: err}
	resp.ContentLength = int64(len(data)) + 1
	return resp
}

func TestCheckPublicPreviewFetchesEntryModuleWithPublicOrigin(t *testing.T) {
	log := &previewRequestLog{}
	transport := previewRoundTripFunc(func(req *http.Request) (*http.Response, error) {
		log.record(req)
		switch req.URL.Path {
		case "/":
			return previewTestResponse(req, http.StatusOK, "text/html; charset=utf-8", previewTestIndexHTML), nil
		case "/assets/index-abc123.js":
			return previewTestResponse(req, http.StatusOK, "text/javascript; charset=utf-8", "console.log('ready')"), nil
		default:
			return previewTestStatusResponse(req, http.StatusNotFound), nil
		}
	})

	if err := checkPublicPreviewWithOptions(t.Context(), previewTestOrigin, previewTestOptions(transport)); err != nil {
		t.Fatalf("checkPublicPreviewWithOptions() error = %v", err)
	}
	requests := log.snapshot()
	if len(requests) != 2 {
		t.Fatalf("requests = %d, want the HTML and one entry module: %+v", len(requests), requests)
	}
	if requests[0].url != previewTestOrigin+"/" || requests[0].origin != "" {
		t.Fatalf("HTML request = %+v, want no Origin and the assigned origin", requests[0])
	}
	if requests[1].url != previewTestOrigin+"/assets/index-abc123.js" || requests[1].origin != previewTestOrigin {
		t.Fatalf("entry module request = %+v, want the assigned public Origin", requests[1])
	}
}

func TestCheckPublicPreviewRejectsInvalidEntryResponses(t *testing.T) {
	tests := []struct {
		name          string
		moduleHandler func(*http.Request) *http.Response
		want          string
	}{
		{
			name: "forbidden module",
			moduleHandler: func(req *http.Request) *http.Response {
				return previewTestStatusResponse(req, http.StatusForbidden)
			},
			want: "status 403",
		},
		{
			name: "redirected module",
			moduleHandler: func(req *http.Request) *http.Response {
				return previewTestRedirectResponse(req, "https://attacker.example/app.js")
			},
			want: "status 302",
		},
		{
			name: "empty module",
			moduleHandler: func(req *http.Request) *http.Response {
				return previewTestResponse(req, http.StatusOK, "text/javascript", "")
			},
			want: "empty body",
		},
		{
			name: "non-JavaScript module",
			moduleHandler: func(req *http.Request) *http.Response {
				return previewTestResponse(req, http.StatusOK, "text/html; charset=utf-8", "<html></html>")
			},
			want: "content type",
		},
		{
			name: "server error module",
			moduleHandler: func(req *http.Request) *http.Response {
				return previewTestStatusResponse(req, http.StatusBadGateway)
			},
			want: "status 502",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			transport := previewRoundTripFunc(func(req *http.Request) (*http.Response, error) {
				if req.URL.Path == "/" {
					return previewTestResponse(req, http.StatusOK, "text/html; charset=utf-8", previewTestIndexHTML), nil
				}
				return tt.moduleHandler(req), nil
			})
			opts := previewTestOptions(transport)
			opts.timeout = 100 * time.Millisecond
			opts.retryDelay = 20 * time.Millisecond

			err := checkPublicPreviewWithOptions(t.Context(), previewTestOrigin, opts)
			if err == nil {
				t.Fatal("checkPublicPreviewWithOptions() error = nil, want rejection")
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("checkPublicPreviewWithOptions() error = %v, want %q", err, tt.want)
			}
		})
	}
}

func TestCheckPublicPreviewRejectsNonHTMLPage(t *testing.T) {
	log := &previewRequestLog{}
	transport := previewRoundTripFunc(func(req *http.Request) (*http.Response, error) {
		log.record(req)
		return previewTestResponse(req, http.StatusOK, "application/javascript", previewTestIndexHTML), nil
	})

	err := checkPublicPreviewWithOptions(t.Context(), previewTestOrigin, previewTestOptions(transport))
	if err == nil {
		t.Fatal("checkPublicPreviewWithOptions() error = nil, want non-HTML rejection")
	}
	if !strings.Contains(err.Error(), "content type") {
		t.Fatalf("checkPublicPreviewWithOptions() error = %v, want content type", err)
	}
	if requests := log.snapshot(); len(requests) != 1 {
		t.Fatalf("requests = %d, want only the HTML request: %+v", len(requests), requests)
	}
}

func TestCheckPublicPreviewRejectsInertEntryModule(t *testing.T) {
	tests := []struct {
		name string
		html string
	}{
		{
			name: "commented module",
			html: `<!-- <script type="module" src="/assets/index-abc123.js"></script> -->`,
		},
		{
			name: "templated module",
			html: `<template><script type="module" src="/assets/index-abc123.js"></script></template>`,
		},
		{
			name: "noscript module",
			html: `<noscript><script type="module" src="/assets/index-abc123.js"></script></noscript>`,
		},
		{
			name: "data attribute",
			html: `<script type="module" data-src="/assets/index-abc123.js"></script>`,
		},
		{
			name: "padded module type",
			html: `<script type=" module " src="/assets/index-abc123.js"></script>`,
		},
		{
			name: "svg module script",
			html: `<svg><script type="module" src="/assets/index-abc123.js"></script></svg>`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			log := &previewRequestLog{}
			transport := previewRoundTripFunc(func(req *http.Request) (*http.Response, error) {
				log.record(req)
				if req.URL.Path == "/" {
					return previewTestResponse(req, http.StatusOK, "text/html; charset=utf-8", tt.html), nil
				}
				return previewTestResponse(req, http.StatusOK, "text/javascript", "console.log('inert')"), nil
			})

			err := checkPublicPreviewWithOptions(t.Context(), previewTestOrigin, previewTestOptions(transport))
			if err == nil {
				t.Fatal("checkPublicPreviewWithOptions() error = nil, want inert entry rejection")
			}
			if !strings.Contains(err.Error(), "no active vite module entry") {
				t.Fatalf("checkPublicPreviewWithOptions() error = %v, want missing active entry", err)
			}
			if requests := log.snapshot(); len(requests) != 1 {
				t.Fatalf("requests = %d, want only the HTML request: %+v", len(requests), requests)
			}
		})
	}
}

func TestCheckPublicPreviewRejectsForeignBaseHref(t *testing.T) {
	log := &previewRequestLog{}
	indexHTML := `<html><head><base href="https://attacker.example/"><script type="module" src="/assets/app.js"></script></head></html>`
	transport := previewRoundTripFunc(func(req *http.Request) (*http.Response, error) {
		log.record(req)
		if req.URL.Path == "/" {
			return previewTestResponse(req, http.StatusOK, "text/html; charset=utf-8", indexHTML), nil
		}
		return previewTestResponse(req, http.StatusOK, "text/javascript", "console.log('foreign base')"), nil
	})

	err := checkPublicPreviewWithOptions(t.Context(), previewTestOrigin, previewTestOptions(transport))
	if err == nil {
		t.Fatal("checkPublicPreviewWithOptions() error = nil, want foreign base rejection")
	}
	if !strings.Contains(err.Error(), "base href") {
		t.Fatalf("checkPublicPreviewWithOptions() error = %v, want base href", err)
	}
	requests := log.snapshot()
	if len(requests) != 1 || requests[0].url != previewTestOrigin+"/" {
		t.Fatalf("requests = %+v, want only the assigned page request", requests)
	}
}

func TestCheckPublicPreviewAllowsSameOriginBaseHref(t *testing.T) {
	indexHTML := `<html><head><base href="/deep/"><script type="module" src="/assets/app.js"></script></head></html>`
	transport := previewRoundTripFunc(func(req *http.Request) (*http.Response, error) {
		if req.URL.Path == "/" {
			return previewTestResponse(req, http.StatusOK, "text/html; charset=utf-8", indexHTML), nil
		}
		if req.URL.Path != "/assets/app.js" {
			return previewTestStatusResponse(req, http.StatusNotFound), nil
		}
		return previewTestResponse(req, http.StatusOK, "text/javascript", "console.log('base')"), nil
	})

	if err := checkPublicPreviewWithOptions(t.Context(), previewTestOrigin, previewTestOptions(transport)); err != nil {
		t.Fatalf("checkPublicPreviewWithOptions() error = %v", err)
	}
}

func TestPreviewReadinessDeadlineErrorKeepsCurrentAttempt(t *testing.T) {
	current := errors.New("entry module: request failed: context deadline exceeded")
	previous := errors.New("public HTML: request failed: status 502")

	err := previewReadinessDeadlineError(45*time.Second, current, previous)
	if !strings.Contains(err.Error(), "entry module") {
		t.Fatalf("deadline error = %v, want the current entry-module stage", err)
	}
	if !strings.Contains(err.Error(), "status 502") {
		t.Fatalf("deadline error = %v, want the previous attempt context", err)
	}
}

func TestCheckPublicPreviewRejectsForeignEntryReference(t *testing.T) {
	log := &previewRequestLog{}
	indexHTML := `<html><head><script type="module" src="https://attacker.example/assets/app.js"></script></head></html>`
	transport := previewRoundTripFunc(func(req *http.Request) (*http.Response, error) {
		log.record(req)
		if req.URL.Path == "/" {
			return previewTestResponse(req, http.StatusOK, "text/html; charset=utf-8", indexHTML), nil
		}
		return previewTestResponse(req, http.StatusOK, "text/javascript", "console.log('foreign')"), nil
	})

	err := checkPublicPreviewWithOptions(t.Context(), previewTestOrigin, previewTestOptions(transport))
	if err == nil {
		t.Fatal("checkPublicPreviewWithOptions() error = nil, want foreign entry rejection")
	}
	requests := log.snapshot()
	if len(requests) != 1 || requests[0].url != previewTestOrigin+"/" {
		t.Fatalf("requests = %+v, want only the assigned page request", requests)
	}
}

func TestCheckPublicPreviewPreservesEscapedEntryPath(t *testing.T) {
	log := &previewRequestLog{}
	indexHTML := `<html><head><script type="module" src="/assets/app%20entry.js"></script></head></html>`
	transport := previewRoundTripFunc(func(req *http.Request) (*http.Response, error) {
		log.record(req)
		if req.URL.Path == "/" {
			return previewTestResponse(req, http.StatusOK, "text/html; charset=utf-8", indexHTML), nil
		}
		if req.URL.EscapedPath() != "/assets/app%20entry.js" {
			return previewTestStatusResponse(req, http.StatusNotFound), nil
		}
		return previewTestResponse(req, http.StatusOK, "text/javascript", "console.log('escaped')"), nil
	})

	if err := checkPublicPreviewWithOptions(t.Context(), previewTestOrigin, previewTestOptions(transport)); err != nil {
		t.Fatalf("checkPublicPreviewWithOptions() error = %v", err)
	}
	requests := log.snapshot()
	if len(requests) != 2 || requests[1].url != previewTestOrigin+"/assets/app%20entry.js" {
		t.Fatalf("requests = %+v, want the escaped entry path", requests)
	}
	if requests[1].escapedPath != "/assets/app%20entry.js" {
		t.Fatalf("entry escaped path = %q, want %q", requests[1].escapedPath, "/assets/app%20entry.js")
	}
}

func TestCheckPublicPreviewRejectsInvalidHTMLImmediately(t *testing.T) {
	log := &previewRequestLog{}
	transport := previewRoundTripFunc(func(req *http.Request) (*http.Response, error) {
		log.record(req)
		return previewTestResponse(req, http.StatusOK, "text/html; charset=utf-8", `<html><body><div id="root"></div></body></html>`), nil
	})

	err := checkPublicPreviewWithOptions(t.Context(), previewTestOrigin, previewTestOptions(transport))
	if err == nil {
		t.Fatal("checkPublicPreviewWithOptions() error = nil, want invalid HTML rejection")
	}
	if !strings.Contains(err.Error(), "no active vite module entry") {
		t.Fatalf("checkPublicPreviewWithOptions() error = %v, want missing module entry", err)
	}
	if requests := log.snapshot(); len(requests) != 1 {
		t.Fatalf("requests = %d, want 1 without retry: %+v", len(requests), requests)
	}
}

func TestCheckPublicPreviewRetriesTransientServerErrors(t *testing.T) {
	log := &previewRequestLog{}
	pageRequests := 0
	transport := previewRoundTripFunc(func(req *http.Request) (*http.Response, error) {
		log.record(req)
		switch req.URL.Path {
		case "/":
			pageRequests++
			if pageRequests == 1 {
				return previewTestStatusResponse(req, http.StatusBadGateway), nil
			}
			return previewTestResponse(req, http.StatusOK, "text/html; charset=utf-8", previewTestIndexHTML), nil
		case "/assets/index-abc123.js":
			return previewTestResponse(req, http.StatusOK, "text/javascript", "console.log('ready')"), nil
		default:
			return previewTestStatusResponse(req, http.StatusNotFound), nil
		}
	})

	if err := checkPublicPreviewWithOptions(t.Context(), previewTestOrigin, previewTestOptions(transport)); err != nil {
		t.Fatalf("checkPublicPreviewWithOptions() error = %v", err)
	}
	if pageRequests != 2 {
		t.Fatalf("HTML requests = %d, want retry after the transient 502", pageRequests)
	}
}

func TestCheckPublicPreviewRetriesInterruptedBody(t *testing.T) {
	log := &previewRequestLog{}
	pageRequests := 0
	transport := previewRoundTripFunc(func(req *http.Request) (*http.Response, error) {
		log.record(req)
		switch req.URL.Path {
		case "/":
			pageRequests++
			if pageRequests == 1 {
				return previewTestInterruptedResponse(req, []byte("<html>"), io.ErrUnexpectedEOF), nil
			}
			return previewTestResponse(req, http.StatusOK, "text/html; charset=utf-8", previewTestIndexHTML), nil
		case "/assets/index-abc123.js":
			return previewTestResponse(req, http.StatusOK, "text/javascript", "console.log('ready')"), nil
		default:
			return previewTestStatusResponse(req, http.StatusNotFound), nil
		}
	})

	if err := checkPublicPreviewWithOptions(t.Context(), previewTestOrigin, previewTestOptions(transport)); err != nil {
		t.Fatalf("checkPublicPreviewWithOptions() error = %v", err)
	}
	if pageRequests != 2 {
		t.Fatalf("HTML requests = %d, want retry after the interrupted body", pageRequests)
	}
}

func TestCheckPublicPreviewUsesDeadlineForBrokenRoute(t *testing.T) {
	transport := previewRoundTripFunc(func(req *http.Request) (*http.Response, error) {
		return previewTestStatusResponse(req, http.StatusServiceUnavailable), nil
	})
	opts := previewTestOptions(transport)
	opts.timeout = 100 * time.Millisecond
	opts.retryDelay = 20 * time.Millisecond

	err := checkPublicPreviewWithOptions(t.Context(), previewTestOrigin, opts)
	if err == nil {
		t.Fatal("checkPublicPreviewWithOptions() error = nil, want timeout")
	}
	if !strings.Contains(err.Error(), "did not pass within") || !strings.Contains(err.Error(), "status 503") {
		t.Fatalf("checkPublicPreviewWithOptions() error = %v, want deadline and stage status", err)
	}
}
