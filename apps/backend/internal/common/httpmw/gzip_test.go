package httpmw

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"

	"github.com/kdlbs/kandev/apps/backend/internal/common/logger"
)

func gzipTestRouter(handler gin.HandlerFunc, opts ...GzipOption) *gin.Engine {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(gin.Recovery())
	router.Use(Gzip(append([]GzipOption{
		WithPathPredicate(func(path string) bool { return strings.HasPrefix(path, "/api/v1/") }),
	}, opts...)...))
	router.GET("/api/v1/test", handler)
	router.HEAD("/api/v1/test", handler)
	return router
}

func performGzipTest(
	router *gin.Engine,
	method string,
	headers map[string]string,
	path ...string,
) *httptest.ResponseRecorder {
	target := "/api/v1/test"
	if len(path) > 0 && path[0] != "" {
		target = path[0]
	}
	req := httptest.NewRequest(method, target, nil)
	for key, value := range headers {
		req.Header.Set(key, value)
	}
	resp := httptest.NewRecorder()
	router.ServeHTTP(resp, req)
	return resp
}

func decodeGzipBody(t *testing.T, body []byte) string {
	t.Helper()
	reader, err := gzip.NewReader(bytes.NewReader(body))
	if err != nil {
		t.Fatalf("gzip.NewReader: %v", err)
	}
	defer func() {
		_ = reader.Close()
	}()
	decoded, err := io.ReadAll(reader)
	if err != nil {
		t.Fatalf("read gzip body: %v", err)
	}
	return string(decoded)
}

func TestGzipCompressesEligibleJSONAboveThreshold(t *testing.T) {
	body := strings.Repeat(`{"message":"compress me"}`, 200)
	router := gzipTestRouter(func(c *gin.Context) {
		c.Header("ETag", `"strong"`)
		c.Header("Content-Type", "application/json")
		_, _ = c.Writer.Write([]byte(body))
	})

	resp := performGzipTest(router, http.MethodGet, map[string]string{"Accept-Encoding": "gzip"})
	if got := resp.Header().Get("Content-Encoding"); got != "gzip" {
		t.Fatalf("Content-Encoding = %q, want gzip", got)
	}
	if got := resp.Header().Get("ETag"); got != `W/"strong"` {
		t.Fatalf("ETag = %q, want weakened gzip ETag", got)
	}
	if got := resp.Header().Get("Vary"); !strings.Contains(got, "Accept-Encoding") {
		t.Fatalf("Vary = %q, want Accept-Encoding", got)
	}
	if got := resp.Header().Get("Content-Length"); got != "" {
		t.Fatalf("Content-Length = %q, want removed", got)
	}
	if got := decodeGzipBody(t, resp.Body.Bytes()); got != body {
		t.Fatalf("decompressed body mismatch: got %d bytes want %d", len(got), len(body))
	}
}

func TestGzipCommitsSniffedContentTypeBeforeEncoding(t *testing.T) {
	body := strings.Repeat("plain text response ", 100)
	router := gzipTestRouter(func(c *gin.Context) {
		_, _ = c.Writer.Write([]byte(body))
	})
	resp := performGzipTest(router, http.MethodGet, map[string]string{"Accept-Encoding": "gzip"})
	if got := resp.Header().Get("Content-Type"); !strings.HasPrefix(got, "text/plain") {
		t.Fatalf("Content-Type = %q, want sniffed text/plain", got)
	}
	if got := resp.Header().Get("Content-Encoding"); got != "gzip" {
		t.Fatalf("Content-Encoding = %q, want gzip", got)
	}
}

func TestGzipEmitsVaryOnIdentityCompressedHeadAnd304WriteHeaderNow(t *testing.T) {
	router := gzipTestRouter(func(c *gin.Context) {
		c.Header("Content-Type", "application/json")
		if c.Request.Method == http.MethodHead {
			c.Status(http.StatusOK)
			return
		}
		if c.Query("not-modified") == "1" {
			c.Status(http.StatusNotModified)
			c.Writer.WriteHeaderNow()
			return
		}
		_, _ = c.Writer.Write([]byte(`{"ok":true}`))
	})

	identity := performGzipTest(router, http.MethodGet, nil)
	if got := identity.Header().Get("Vary"); !strings.Contains(got, "Accept-Encoding") {
		t.Fatalf("identity Vary = %q, want Accept-Encoding", got)
	}

	head := performGzipTest(router, http.MethodHead, map[string]string{"Accept-Encoding": "gzip"})
	if got := head.Header().Get("Vary"); !strings.Contains(got, "Accept-Encoding") {
		t.Fatalf("HEAD Vary = %q, want Accept-Encoding", got)
	}
	if got := head.Header().Get("Content-Encoding"); got != "" {
		t.Fatalf("HEAD Content-Encoding = %q, want empty", got)
	}

	notModified := performGzipTest(router, http.MethodGet, map[string]string{"Accept-Encoding": "gzip"}, "/api/v1/test?not-modified=1")
	if notModified.Code != http.StatusNotModified {
		t.Fatalf("status = %d, want 304", notModified.Code)
	}
	if got := notModified.Header().Get("Vary"); !strings.Contains(got, "Accept-Encoding") {
		t.Fatalf("304 Vary = %q, want Accept-Encoding", got)
	}
}

func TestGzipSkipsSmallResponsesAndDisallowedAcceptEncoding(t *testing.T) {
	router := gzipTestRouter(func(c *gin.Context) {
		c.Header("Content-Type", "application/json")
		_, _ = c.Writer.Write([]byte(`{"ok":true}`))
	})
	small := performGzipTest(router, http.MethodGet, map[string]string{"Accept-Encoding": "gzip"})
	if got := small.Header().Get("Content-Encoding"); got != "" {
		t.Fatalf("small Content-Encoding = %q, want empty", got)
	}
	if got := small.Header().Get("Vary"); !strings.Contains(got, "Accept-Encoding") {
		t.Fatalf("small Vary = %q, want Accept-Encoding", got)
	}
	rejected := performGzipTest(router, http.MethodGet, map[string]string{"Accept-Encoding": "gzip;q=0"})
	if got := rejected.Header().Get("Content-Encoding"); got != "" {
		t.Fatalf("q=0 Content-Encoding = %q, want empty", got)
	}
}

func TestGzipPreservesVaryOriginAndWeakensETag(t *testing.T) {
	router := gzipTestRouter(func(c *gin.Context) {
		c.Header("Vary", "Origin")
		c.Header("ETag", `"etag"`)
		c.Header("Content-Type", "application/json")
		_, _ = c.Writer.Write([]byte(strings.Repeat(`{"ok":true}`, 200)))
	})
	resp := performGzipTest(router, http.MethodGet, map[string]string{
		"Accept-Encoding": "gzip",
		"Origin":          "https://example.test",
	})
	vary := resp.Header().Values("Vary")
	joined := strings.Join(vary, ",")
	if !strings.Contains(joined, "Origin") || !strings.Contains(joined, "Accept-Encoding") {
		t.Fatalf("Vary = %v, want Origin and Accept-Encoding", vary)
	}
	if got := resp.Header().Get("ETag"); got != `W/"etag"` {
		t.Fatalf("ETag = %q, want weakened", got)
	}
}

func TestGzipBypassesStreamingSSEWebSocketAndProxyRoutes(t *testing.T) {
	router := gzipTestRouter(func(c *gin.Context) {
		c.Header("Content-Type", "application/json")
		_, _ = c.Writer.Write([]byte(strings.Repeat(`{"ok":true}`, 200)))
	})
	cases := map[string]struct {
		headers map[string]string
		path    string
	}{
		"sse accept":        {headers: map[string]string{"Accept": "text/event-stream", "Accept-Encoding": "gzip"}},
		"websocket":         {headers: map[string]string{"Upgrade": "websocket", "Connection": "Upgrade", "Accept-Encoding": "gzip"}},
		"range":             {headers: map[string]string{"Range": "bytes=0-10", "Accept-Encoding": "gzip"}},
		"outside predicate": {headers: map[string]string{"Accept-Encoding": "gzip"}, path: "/health"},
	}
	for name, testCase := range cases {
		t.Run(name, func(t *testing.T) {
			resp := performGzipTest(router, http.MethodGet, testCase.headers, testCase.path)
			if got := resp.Header().Get("Content-Encoding"); got != "" {
				t.Fatalf("Content-Encoding = %q, want empty", got)
			}
		})
	}
}

func TestGzipFlushesUncompressedBeforeThreshold(t *testing.T) {
	router := gzipTestRouter(func(c *gin.Context) {
		c.Header("Content-Type", "application/json")
		_, _ = c.Writer.Write([]byte(`{"first":true}`))
		c.Writer.Flush()
		_, _ = c.Writer.Write([]byte(strings.Repeat(`{"second":true}`, 200)))
	})
	resp := performGzipTest(router, http.MethodGet, map[string]string{"Accept-Encoding": "gzip"})
	if got := resp.Header().Get("Content-Encoding"); got != "" {
		t.Fatalf("Content-Encoding = %q, want uncompressed early flush", got)
	}
	if !strings.Contains(resp.Body.String(), `"first"`) || !strings.Contains(resp.Body.String(), `"second"`) {
		t.Fatalf("body missing flushed chunks: %s", resp.Body.String())
	}
}

func TestGzipSkipsRangeNoTransformAndPreEncoded(t *testing.T) {
	router := gzipTestRouter(func(c *gin.Context) {
		if c.Query("no-transform") == "1" {
			c.Header("Cache-Control", "no-store, no-transform")
		}
		if c.Query("pre-encoded") == "1" {
			c.Header("Content-Encoding", "br")
		}
		if c.Query("binary") == "1" {
			c.Header("Content-Type", "application/octet-stream")
		} else if c.Writer.Header().Get("Content-Type") == "" {
			c.Header("Content-Type", "application/json")
		}
		_, _ = c.Writer.Write([]byte(strings.Repeat("payload", 300)))
	})
	for _, query := range []string{"no-transform=1", "pre-encoded=1", "binary=1"} {
		resp := performGzipTest(router, http.MethodGet, map[string]string{"Accept-Encoding": "gzip"}, "/api/v1/test?"+query)
		if got := resp.Header().Get("Content-Encoding"); got != "" && query != "pre-encoded=1" {
			t.Fatalf("%s Content-Encoding = %q, want empty", query, got)
		}
	}
	rangeResp := performGzipTest(router, http.MethodGet, map[string]string{"Range": "bytes=0-1", "Accept-Encoding": "gzip"})
	if got := rangeResp.Header().Get("Content-Encoding"); got != "" {
		t.Fatalf("range Content-Encoding = %q, want empty", got)
	}
}

func TestGzipPanicBeforeCommitmentReturnsClean500(t *testing.T) {
	router := gzipTestRouter(func(_ *gin.Context) {
		panic("before write")
	})
	resp := performGzipTest(router, http.MethodGet, map[string]string{"Accept-Encoding": "gzip"})
	if resp.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", resp.Code)
	}
	if got := resp.Header().Get("Content-Encoding"); got != "" {
		t.Fatalf("Content-Encoding = %q, want empty", got)
	}
}

func TestGzipPanicAfterCommitmentResetsPoolWithoutValidTrailer(t *testing.T) {
	router := gzipTestRouter(func(c *gin.Context) {
		c.Header("Content-Type", "application/json")
		_, _ = c.Writer.Write([]byte(strings.Repeat(`{"ok":true}`, 200)))
		panic("after write")
	})
	resp := performGzipTest(router, http.MethodGet, map[string]string{"Accept-Encoding": "gzip"})
	if got := resp.Header().Get("Content-Encoding"); got != "gzip" {
		t.Fatalf("Content-Encoding = %q, want gzip", got)
	}
	reader, err := gzip.NewReader(bytes.NewReader(resp.Body.Bytes()))
	if err == nil {
		_, readErr := io.ReadAll(reader)
		_ = reader.Close()
		if readErr == nil {
			t.Fatal("panicked compressed response unexpectedly had a valid gzip trailer")
		}
	}
}

func TestParseAcceptEncodingGzip(t *testing.T) {
	cases := map[string]bool{
		"gzip":                true,
		"br, gzip;q=0.5":      true,
		"gzip;q=0":            false,
		"deflate":             false,
		"*":                   true,
		"*;q=0.2, br":         true,
		"gzip;q=0.000, *;q=1": false,
	}
	for header, want := range cases {
		if got := ParseAcceptEncodingGzip(header); got != want {
			t.Errorf("ParseAcceptEncodingGzip(%q) = %v, want %v", header, got, want)
		}
	}
}

func TestAppendVary(t *testing.T) {
	header := http.Header{"Vary": {"Origin"}}
	AppendVary(header, "Accept-Encoding")
	AppendVary(header, "accept-encoding")
	values := strings.Join(header.Values("Vary"), ",")
	if strings.Count(strings.ToLower(values), "accept-encoding") != 1 {
		t.Fatalf("Vary = %v, want one Accept-Encoding token", header.Values("Vary"))
	}
	if !strings.Contains(values, "Origin") {
		t.Fatalf("Vary = %v, want existing Origin preserved", header.Values("Vary"))
	}
}

func TestGzipDefersStatusCommitUntilWriteHeaderNow(t *testing.T) {
	router := gzipTestRouter(func(c *gin.Context) {
		c.Status(http.StatusNotModified)
		c.Header("X-After-Status", "yes")
		c.Writer.WriteHeaderNow()
	})
	resp := performGzipTest(router, http.MethodGet, map[string]string{"Accept-Encoding": "gzip"})
	if resp.Code != http.StatusNotModified {
		t.Fatalf("status = %d, want 304", resp.Code)
	}
	if got := resp.Header().Get("X-After-Status"); got != "yes" {
		t.Fatalf("header set after c.Status was lost: %q", got)
	}
	if got := resp.Header().Get("Vary"); !strings.Contains(got, "Accept-Encoding") {
		t.Fatalf("Vary = %q, want Accept-Encoding", got)
	}
}

func TestGzipWriteHeaderNowKeepsBufferedWriteOrder(t *testing.T) {
	router := gzipTestRouter(func(c *gin.Context) {
		c.Header("Content-Type", "application/json")
		_, _ = c.Writer.Write([]byte("first"))
		c.Writer.WriteHeaderNow()
		_, _ = c.Writer.Write([]byte("second"))
	})
	resp := performGzipTest(router, http.MethodGet, nil)
	if got := resp.Body.String(); got != "firstsecond" {
		t.Fatalf("body = %q, want firstsecond", got)
	}
}

func TestGzipPoolReusedPerLevel(t *testing.T) {
	defaultA := gzipPoolForLevel(gzip.DefaultCompression)
	defaultB := gzipPoolForLevel(gzip.DefaultCompression)
	if defaultA != defaultB {
		t.Fatal("same compression level must reuse one pooled writer set")
	}
	if gzipPoolForLevel(gzip.BestSpeed) == gzipPoolForLevel(gzip.DefaultCompression) {
		t.Fatal("different compression levels must not share a pool")
	}
}

type hijackGinWriter struct {
	gin.ResponseWriter
	hijacked bool
}

func (w *hijackGinWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	w.hijacked = true
	return nil, nil, nil
}

func TestGzipForwardsUnwrapAndHijack(t *testing.T) {
	recorder := httptest.NewRecorder()
	context, _ := gin.CreateTestContext(recorder)
	origin := &hijackGinWriter{ResponseWriter: context.Writer}
	core := newGzipCore(origin, httptest.NewRequest(http.MethodGet, "/api/v1/test", nil), gzipPoolForLevel(gzip.DefaultCompression), 1024)
	wrapped := &gzipGinWriter{ResponseWriter: origin, core: core}

	if wrapped.Unwrap() != origin {
		t.Fatal("Unwrap did not return the original writer")
	}
	if _, _, err := wrapped.Hijack(); err != nil {
		t.Fatalf("Hijack: %v", err)
	}
	if !origin.hijacked {
		t.Fatal("Hijack was not forwarded to the original writer")
	}
}

func TestGzipRequestLoggerRecordsWireBytes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	core, logs := observer.New(zapcore.DebugLevel)
	log, err := logger.NewFromZap(zap.New(core))
	if err != nil {
		t.Fatalf("NewFromZap: %v", err)
	}
	router := gin.New()
	router.Use(RequestLogger(log, "test-server"))
	router.Use(Gzip(WithPathPredicate(func(path string) bool {
		return strings.HasPrefix(path, "/api/v1/")
	})))
	body := strings.Repeat(`{"message":"compress me"}`, 200)
	router.GET("/api/v1/data", func(c *gin.Context) {
		c.Header("Content-Type", "application/json")
		_, _ = c.Writer.Write([]byte(body))
	})

	req := httptest.NewRequest(http.MethodGet, "/api/v1/data", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, req)

	entries := logs.All()
	if len(entries) != 1 {
		t.Fatalf("log entries = %d, want 1", len(entries))
	}
	recorded, ok := entries[0].ContextMap()["bytes"].(int64)
	if !ok {
		t.Fatalf("bytes field missing: %v", entries[0].ContextMap())
	}
	if int(recorded) != recorder.Body.Len() {
		t.Fatalf("logged bytes = %d, wire body = %d", recorded, recorder.Body.Len())
	}
}
