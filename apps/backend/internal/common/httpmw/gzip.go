package httpmw

import (
	"bufio"
	"compress/gzip"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"

	"github.com/gin-gonic/gin"
)

const (
	defaultGzipMinBytes = 1024
	gzipEncoding        = "gzip"
	acceptEncoding      = "Accept-Encoding"
	varyHeader          = "Vary"
	contentEncoding     = "Content-Encoding"
	contentTypeHeader   = "Content-Type"
	contentLengthHeader = "Content-Length"
	cacheControlHeader  = "Cache-Control"
	noTransformToken    = "no-transform"
	eventStreamType     = "text/event-stream"
	ndjsonType          = "application/x-ndjson"
)

type gzipConfig struct {
	pathPredicate func(string) bool
	minBytes      int
	level         int
}

// GzipOption configures Gzip and ServeHTTPWithGzip.
type GzipOption func(*gzipConfig)

// WithPathPredicate limits compression to request paths accepted by predicate.
// Requests outside the predicate are not wrapped at all.
func WithPathPredicate(predicate func(string) bool) GzipOption {
	return func(config *gzipConfig) {
		if predicate != nil {
			config.pathPredicate = predicate
		}
	}
}

// WithMinBytes changes the smallest body size at which gzip is engaged.
func WithMinBytes(size int) GzipOption {
	return func(config *gzipConfig) {
		if size > 0 {
			config.minBytes = size
		}
	}
}

// WithLevel changes the gzip compression level used for new writers.
func WithLevel(level int) GzipOption {
	return func(config *gzipConfig) {
		config.level = level
	}
}

func newGzipConfig(opts []GzipOption) gzipConfig {
	config := gzipConfig{minBytes: defaultGzipMinBytes, level: gzip.DefaultCompression}
	for _, option := range opts {
		option(&config)
	}
	return config
}

// Gzip returns Gin middleware that compresses eligible responses with stdlib
// gzip. It wraps every request on an audited path, including identity and HEAD
// requests, so negotiable responses consistently advertise Vary.
func Gzip(opts ...GzipOption) gin.HandlerFunc {
	config := newGzipConfig(opts)
	pool := gzipPoolForLevel(config.level)
	return func(c *gin.Context) {
		if config.pathPredicate != nil && !config.pathPredicate(c.Request.URL.Path) {
			c.Next()
			return
		}
		if bypassGzipRequest(c.Request) {
			c.Next()
			return
		}

		original := c.Writer
		core := newGzipCore(original, c.Request, pool, config.minBytes)
		wrapped := &gzipGinWriter{ResponseWriter: original, core: core}
		c.Writer = wrapped
		completed := false
		defer func() {
			if completed {
				core.finish()
			} else {
				core.abort()
			}
			c.Writer = original
		}()
		c.Next()
		completed = true
	}
}

// ServeHTTPWithGzip wraps one finite HTTP handler with the same streaming-safe
// gzip state machine used by Gzip. It is intended for audited static assets,
// not for reverse-proxied or streaming responses.
func ServeHTTPWithGzip(
	w http.ResponseWriter,
	r *http.Request,
	next http.HandlerFunc,
	opts ...GzipOption,
) {
	config := newGzipConfig(opts)
	if config.pathPredicate != nil && !config.pathPredicate(r.URL.Path) {
		next(w, r)
		return
	}
	if bypassGzipRequest(r) {
		next(w, r)
		return
	}
	core := newGzipCore(w, r, gzipPoolForLevel(config.level), config.minBytes)
	wrapped := &gzipHTTPWriter{ResponseWriter: w, core: core}
	completed := false
	defer func() {
		if completed {
			core.finish()
		} else {
			core.abort()
		}
	}()
	next(wrapped, r)
	completed = true
}

// ParseAcceptEncodingGzip reports whether header accepts gzip with q > 0.
func ParseAcceptEncodingGzip(header string) bool {
	wildcard := -1.0
	for _, part := range strings.Split(header, ",") {
		fields := strings.Split(part, ";")
		token := strings.ToLower(strings.TrimSpace(fields[0]))
		if token == "" {
			continue
		}
		quality := 1.0
		for _, parameter := range fields[1:] {
			key, value, ok := strings.Cut(strings.TrimSpace(parameter), "=")
			if !ok || !strings.EqualFold(strings.TrimSpace(key), "q") {
				continue
			}
			parsed, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
			if err != nil {
				parsed = 0
			}
			quality = parsed
		}
		if token == gzipEncoding {
			return quality > 0
		}
		if token == "*" {
			wildcard = quality
		}
	}
	return wildcard > 0
}

// AppendVary merges token into Vary without duplicating it or overwriting
// existing tokens such as Origin.
func AppendVary(header http.Header, token string) {
	token = strings.TrimSpace(token)
	if token == "" {
		return
	}
	for _, value := range header.Values(varyHeader) {
		for _, existing := range strings.Split(value, ",") {
			if strings.EqualFold(strings.TrimSpace(existing), token) {
				return
			}
		}
	}
	header.Add(varyHeader, token)
}

func bypassGzipRequest(r *http.Request) bool {
	if r == nil {
		return true
	}
	if r.Header.Get("Upgrade") != "" || headerHasToken(r.Header.Get("Connection"), "upgrade") {
		return true
	}
	if r.Header.Get("Range") != "" {
		return true
	}
	return headerHasToken(strings.Join(r.Header.Values("Accept"), ","), eventStreamType)
}

func headerHasToken(header, token string) bool {
	for _, part := range strings.Split(header, ",") {
		value, _, _ := strings.Cut(part, ";")
		if strings.EqualFold(strings.TrimSpace(value), token) {
			return true
		}
	}
	return false
}

var gzipPools sync.Map

func gzipPoolForLevel(level int) *sync.Pool {
	if pooled, ok := gzipPools.Load(level); ok {
		return pooled.(*sync.Pool)
	}
	pool := &sync.Pool{New: func() any {
		writer, err := gzip.NewWriterLevel(io.Discard, level)
		if err != nil {
			writer = gzip.NewWriter(io.Discard)
		}
		return writer
	}}
	actual, _ := gzipPools.LoadOrStore(level, pool)
	return actual.(*sync.Pool)
}

type gzipWriteMode int

const (
	gzipModePending gzipWriteMode = iota
	gzipModePassthrough
	gzipModeGzip
)

type gzipCore struct {
	orig              http.ResponseWriter
	pool              *sync.Pool
	minBytes          int
	clientAcceptsGzip bool
	isHead            bool
	status            int
	mode              gzipWriteMode
	buffer            []byte
	writer            *gzip.Writer
	headerWritten     bool
	finished          bool
}

func newGzipCore(
	orig http.ResponseWriter,
	r *http.Request,
	pool *sync.Pool,
	minBytes int,
) *gzipCore {
	accepts := false
	method := http.MethodGet
	if r != nil {
		accepts = ParseAcceptEncodingGzip(strings.Join(r.Header.Values(acceptEncoding), ","))
		method = r.Method
	}
	return &gzipCore{
		orig:              orig,
		pool:              pool,
		minBytes:          minBytes,
		clientAcceptsGzip: accepts,
		isHead:            method == http.MethodHead,
	}
}

func (g *gzipCore) header() http.Header {
	return g.orig.Header()
}

func (g *gzipCore) recordStatus(code int) {
	if g.headerWritten {
		return
	}
	if code < 100 {
		return
	}
	g.status = code
	switch {
	case code == http.StatusNotModified:
		g.mode = gzipModePassthrough
	case code < 200, code == http.StatusNoContent, code == http.StatusPartialContent:
		g.mode = gzipModePassthrough
	}
}

func (g *gzipCore) commitHeaderNow() {
	if commitNow, ok := g.orig.(interface{ WriteHeaderNow() }); ok {
		commitNow.WriteHeaderNow()
	}
}

func (g *gzipCore) headerNow() {
	if !g.headerWritten {
		switch g.mode {
		case gzipModePending, gzipModePassthrough:
			// Drain any buffered prefix before later writes go straight to the
			// origin writer; otherwise WriteHeaderNow reorders the body.
			g.commitPassthroughWithEmptyBodyVary()
			_, _ = g.flushBuffer()
		}
	}
	g.commitHeaderNow()
}

func (g *gzipCore) commitPassthroughWithEmptyBodyVary() {
	if len(g.buffer) == 0 {
		g.appendVaryForEmptyBody()
	}
	g.commitPassthrough()
}

func (g *gzipCore) appendVaryForEmptyBody() {
	if !g.negotiable() {
		return
	}
	status := g.status
	if status == 0 {
		status = http.StatusOK
	}
	if status == http.StatusNotModified {
		AppendVary(g.header(), acceptEncoding)
		return
	}
	if status < 200 || status == http.StatusNoContent || status == http.StatusPartialContent {
		return
	}
	if contentType := g.header().Get(contentTypeHeader); compressibleMediaType(contentType) {
		AppendVary(g.header(), acceptEncoding)
	}
}

func (g *gzipCore) write(p []byte) (int, error) {
	if g.finished {
		return 0, http.ErrBodyNotAllowed
	}
	if g.status == 0 {
		g.status = http.StatusOK
	}
	switch g.mode {
	case gzipModeGzip:
		return g.writer.Write(p)
	case gzipModePassthrough:
		g.commitPassthrough()
		return g.orig.Write(p)
	}
	if len(p) == 0 {
		return 0, nil
	}
	g.buffer = append(g.buffer, p...)
	g.decide()
	switch g.mode {
	case gzipModePending:
		return len(p), nil
	case gzipModeGzip:
		// commitGzip already wrote the buffered prefix.
		return len(p), nil
	}
	g.commitPassthrough()
	_, err := g.orig.Write(g.buffer)
	g.buffer = nil
	if err != nil {
		return 0, err
	}
	return len(p), nil
}

func (g *gzipCore) decide() {
	status := g.status
	if status == 0 {
		status = http.StatusOK
	}
	if status < 200 || status == http.StatusNoContent || status == http.StatusPartialContent ||
		status == http.StatusNotModified {
		g.mode = gzipModePassthrough
		return
	}
	if g.header().Get(contentEncoding) != "" || hasNoTransform(g.header()) {
		g.mode = gzipModePassthrough
		return
	}
	contentType := g.header().Get(contentTypeHeader)
	if contentType == "" {
		contentType = http.DetectContentType(g.buffer)
		g.header().Set(contentTypeHeader, contentType)
	}
	if !compressibleMediaType(contentType) {
		g.mode = gzipModePassthrough
		return
	}
	AppendVary(g.header(), acceptEncoding)
	if !g.clientAcceptsGzip || g.isHead {
		g.mode = gzipModePassthrough
		return
	}
	if len(g.buffer) >= g.minBytes {
		g.commitGzip()
	}
}

func (g *gzipCore) flushBuffer() (int, error) {
	if g.mode == gzipModeGzip {
		if len(g.buffer) > 0 {
			_, err := g.writer.Write(g.buffer)
			g.buffer = nil
			return 0, err
		}
		return 0, nil
	}
	if len(g.buffer) == 0 {
		return 0, nil
	}
	g.commitPassthrough()
	_, err := g.orig.Write(g.buffer)
	written := len(g.buffer)
	g.buffer = nil
	return written, err
}

func (g *gzipCore) commitPassthrough() {
	if g.headerWritten {
		return
	}
	g.mode = gzipModePassthrough
	status := g.status
	if status == 0 {
		status = http.StatusOK
	}
	g.orig.WriteHeader(status)
	g.headerWritten = true
}

func (g *gzipCore) commitGzip() {
	if g.headerWritten {
		return
	}
	if len(g.buffer) > 0 && g.header().Get(contentTypeHeader) == "" {
		g.header().Set(contentTypeHeader, http.DetectContentType(g.buffer))
	}
	AppendVary(g.header(), acceptEncoding)
	g.header().Del(contentLengthHeader)
	weakenETag(g.header())
	g.header().Set(contentEncoding, gzipEncoding)
	status := g.status
	if status == 0 {
		status = http.StatusOK
	}
	g.orig.WriteHeader(status)
	g.headerWritten = true
	g.mode = gzipModeGzip
	writer := g.pool.Get().(*gzip.Writer)
	writer.Reset(g.orig)
	g.writer = writer
	if len(g.buffer) > 0 {
		_, err := g.writer.Write(g.buffer)
		g.buffer = nil
		if err != nil {
			g.abort()
		}
	}
}

func (g *gzipCore) flush() {
	if g.finished {
		return
	}
	if g.mode == gzipModePending {
		// An early flush means the handler needs incremental delivery; commit
		// the identity representation rather than buffering it.
		g.commitPassthroughWithEmptyBodyVary()
		_, _ = g.flushBuffer()
	}
	if g.mode == gzipModeGzip && g.writer != nil {
		_ = g.writer.Flush()
	}
	if flusher, ok := g.orig.(http.Flusher); ok {
		flusher.Flush()
	}
}

func (g *gzipCore) finish() {
	if g.finished {
		return
	}
	g.finished = true
	switch g.mode {
	case gzipModeGzip:
		if g.writer != nil {
			_ = g.writer.Close()
			g.writer.Reset(io.Discard)
			g.pool.Put(g.writer)
			g.writer = nil
		}
	case gzipModePending:
		if g.status != 0 || len(g.buffer) > 0 {
			g.commitPassthroughWithEmptyBodyVary()
			g.commitHeaderNow()
			_, _ = g.flushBuffer()
		}
	case gzipModePassthrough:
		if !g.headerWritten && (g.status != 0 || len(g.buffer) > 0) {
			g.commitPassthroughWithEmptyBodyVary()
			g.commitHeaderNow()
		}
		_, _ = g.flushBuffer()
	}
	g.buffer = nil
}

func (g *gzipCore) abort() {
	if g.finished {
		return
	}
	g.finished = true
	if g.writer != nil {
		// Never Close a truncated gzip stream onto the real writer: that would
		// emit a valid trailer for a body the handler never finished.
		g.writer.Reset(io.Discard)
		g.pool.Put(g.writer)
		g.writer = nil
	}
	g.buffer = nil
}

func (g *gzipCore) negotiable() bool {
	return g.header().Get(contentEncoding) == "" && !hasNoTransform(g.header())
}

func hasNoTransform(header http.Header) bool {
	for _, value := range header.Values(cacheControlHeader) {
		for _, token := range strings.Split(value, ",") {
			if strings.EqualFold(strings.TrimSpace(token), noTransformToken) {
				return true
			}
		}
	}
	return false
}

func compressibleMediaType(contentType string) bool {
	mediaType := strings.ToLower(strings.TrimSpace(strings.Split(contentType, ";")[0]))
	if mediaType == "" {
		return false
	}
	if mediaType == eventStreamType || mediaType == ndjsonType {
		return false
	}
	switch mediaType {
	case "application/json", "text/html", "text/plain", "text/css", "text/javascript",
		"application/javascript", "image/svg+xml", "application/xml":
		return true
	}
	return strings.HasSuffix(mediaType, "+json") || strings.HasSuffix(mediaType, "+xml")
}

func weakenETag(header http.Header) {
	etag := header.Get("ETag")
	if etag == "" || strings.HasPrefix(etag, "W/") || !strings.HasPrefix(etag, `"`) {
		return
	}
	header.Set("ETag", "W/"+etag)
}

type gzipGinWriter struct {
	gin.ResponseWriter
	core *gzipCore
}

func (w *gzipGinWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

func (w *gzipGinWriter) Header() http.Header {
	return w.ResponseWriter.Header()
}

func (w *gzipGinWriter) WriteHeader(code int) {
	w.core.recordStatus(code)
}

func (w *gzipGinWriter) WriteHeaderNow() {
	w.core.headerNow()
}

func (w *gzipGinWriter) Write(p []byte) (int, error) {
	return w.core.write(p)
}

func (w *gzipGinWriter) WriteString(s string) (int, error) {
	return w.core.write([]byte(s))
}

func (w *gzipGinWriter) Status() int {
	if w.core.status != 0 {
		return w.core.status
	}
	return w.ResponseWriter.Status()
}

func (w *gzipGinWriter) Size() int {
	return w.ResponseWriter.Size()
}

func (w *gzipGinWriter) Written() bool {
	return w.core.headerWritten || w.ResponseWriter.Written()
}

func (w *gzipGinWriter) Flush() {
	w.core.flush()
}

type gzipHTTPWriter struct {
	http.ResponseWriter
	core *gzipCore
}

func (w *gzipHTTPWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

func (w *gzipHTTPWriter) WriteHeader(code int) {
	w.core.recordStatus(code)
}

func (w *gzipHTTPWriter) Write(p []byte) (int, error) {
	return w.core.write(p)
}

func (w *gzipHTTPWriter) Flush() {
	w.core.flush()
}

func (w *gzipHTTPWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	hijacker, ok := w.ResponseWriter.(http.Hijacker)
	if !ok {
		return nil, nil, http.ErrNotSupported
	}
	return hijacker.Hijack()
}
