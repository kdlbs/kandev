package webapp

import (
	"io"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"strings"

	"github.com/kdlbs/kandev/apps/backend/internal/common/httpmw"
	"github.com/kdlbs/kandev/apps/backend/internal/i18n"
)

const IndexHTML = "index.html"

func init() {
	_ = mime.AddExtensionType(".webmanifest", "application/manifest+json")
}

type PayloadBuilder func(*http.Request, RouteClassification, BootPayloadOptions) BootPayload

type Handler struct {
	assets       fs.FS
	payloadFor   PayloadBuilder
	runtime      RuntimeConfig
	indexPath    string
	cacheControl string
}

type HandlerOption func(*Handler)

func NewHandler(assets fs.FS, opts ...HandlerOption) *Handler {
	h := newHandlerDefaults(assets)
	for _, opt := range opts {
		opt(h)
	}
	return h
}

func newHandlerDefaults(assets fs.FS) *Handler {
	h := &Handler{
		assets:       assets,
		runtime:      RuntimeConfig{APIPrefix: "/api/v1", WebSocketPath: "/ws"},
		indexPath:    IndexHTML,
		cacheControl: "public, max-age=31536000, immutable",
	}
	h.payloadFor = func(_ *http.Request, route RouteClassification, _ BootPayloadOptions) BootPayload {
		return NewBootPayload(route, h.runtime, nil)
	}
	return h
}

func WithRuntimeConfig(runtime RuntimeConfig) HandlerOption {
	return func(h *Handler) {
		h.runtime = runtime
	}
}

func WithPayloadBuilder(builder PayloadBuilder) HandlerOption {
	return func(h *Handler) {
		if builder != nil {
			h.payloadFor = builder
		}
	}
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if h == nil || h.assets == nil {
		http.NotFound(w, r)
		return
	}

	if h.serveAsset(w, r) {
		return
	}

	route := ClassifyRoute(r.URL.Path)
	if route.Kind != RouteKindSPA {
		http.NotFound(w, r)
		return
	}

	indexHTML, err := fs.ReadFile(h.assets, h.indexPath)
	if err != nil {
		http.Error(w, i18n.T(DefaultLocale, "webapp.shellUnavailable"), http.StatusServiceUnavailable)
		return
	}
	options := BootPayloadOptions{TaskSummary: HTMLSupportsTaskSummary(indexHTML)}
	payload := h.payloadFor(r, route, options)
	locale := NormalizeLocale(payload.Runtime.Locale)
	rendered, err := RenderShellHTML(indexHTML, payload)
	if err != nil {
		http.Error(w, i18n.T(locale, "webapp.shellUnavailable"), http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store, no-transform")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(rendered)
}

func (h *Handler) serveAsset(w http.ResponseWriter, r *http.Request) bool {
	name := assetName(r.URL.Path)
	if name == "" || name == h.indexPath {
		return false
	}

	file, err := h.assets.Open(name)
	if err != nil {
		return false
	}
	defer func() {
		_ = file.Close()
	}()

	stat, err := file.Stat()
	if err != nil || stat.IsDir() {
		return false
	}

	if contentType := mime.TypeByExtension(path.Ext(name)); contentType != "" {
		w.Header().Set("Content-Type", contentType)
	}
	h.setAssetHeaders(w, name)
	httpmw.ServeHTTPWithGzip(w, r, func(w http.ResponseWriter, r *http.Request) {
		seeker, ok := file.(io.ReadSeeker)
		if !ok {
			data, readErr := io.ReadAll(file)
			if readErr != nil {
				http.Error(w, i18n.T(i18n.FromRequest(r), "webapp.assetReadFailed"), http.StatusInternalServerError)
				return
			}
			_, _ = w.Write(data)
			return
		}
		http.ServeContent(w, r, stat.Name(), stat.ModTime(), seeker)
	})
	return true
}

// revalidatedAssets are fixed-URL files that must never be served from a stale
// HTTP cache: browsers decide on a new service worker or app manifest by
// refetching these, and a day-old copy delays every deploy by a day.
var revalidatedAssets = map[string]bool{
	"sw.js":                true,
	"manifest.webmanifest": true,
	"offline.html":         true,
}

func (h *Handler) setAssetHeaders(w http.ResponseWriter, name string) {
	if !revalidatedAssets[name] {
		w.Header().Set("Cache-Control", h.cacheControl)
		return
	}
	w.Header().Set("Cache-Control", "no-cache")
	if name == "sw.js" {
		// The worker lives at the origin root, so its default scope already is
		// "/"; the header makes that explicit and survives path rewriting proxies.
		w.Header().Set("Service-Worker-Allowed", "/")
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
	}
}

func assetName(requestPath string) string {
	cleanPath := path.Clean("/" + strings.TrimPrefix(requestPath, "/"))
	if cleanPath == "/" {
		return ""
	}
	return strings.TrimPrefix(cleanPath, "/")
}
