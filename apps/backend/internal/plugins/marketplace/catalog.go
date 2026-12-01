package marketplace

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"golang.org/x/sync/singleflight"

	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/plugins/manifest"
)

var (
	ErrCanvasListingNotFound = errors.New("canvas marketplace listing not found")
	ErrCanvasListingStale    = errors.New("canvas marketplace listing is stale")
)

// maxIndexBytes caps the index.json body read from any source, bounding
// worst-case memory from a hostile or misconfigured source.
const maxIndexBytes = 5 << 20 // 5 MiB

// defaultCacheTTL is how long a fetched index document is reused before the
// source is re-fetched. Refresh() (and adding/removing a source) invalidates
// the cache immediately.
const defaultCacheTTL = 5 * time.Minute

const (
	marketplaceKindPlugin = "plugin"
	marketplaceKindCanvas = "canvas"
)

// Service fetches, caches, and merges catalog documents across the configured
// marketplace sources.
type Service struct {
	store  *SourceStore
	client *http.Client
	log    *logger.Logger

	ttl time.Duration
	now func() time.Time

	mu    sync.Mutex
	cache map[string]cacheEntry
	// sf collapses concurrent downloads for the same source revision.
	sf singleflight.Group
}

type cacheEntry struct {
	doc *IndexDocument
	at  time.Time
}

// NewService builds a marketplace Service over the given source store.
func NewService(store *SourceStore, log *logger.Logger) *Service {
	return &Service{
		store:  store,
		client: &http.Client{Timeout: 20 * time.Second},
		log:    log,
		ttl:    defaultCacheTTL,
		now:    time.Now,
		cache:  map[string]cacheEntry{},
	}
}

// Sources returns every configured source (built-in first).
func (s *Service) Sources() ([]SourceRecord, error) { return s.store.List() }

// AddSource registers a new operator source and clears the cache.
func (s *Service) AddSource(name, url string) (*SourceRecord, error) {
	rec, err := s.store.Add(name, url)
	if err == nil {
		s.Refresh()
	}
	return rec, err
}

// UpdateSource renames or enables/disables a source and clears the cache.
func (s *Service) UpdateSource(id string, name *string, enabled *bool, expectedRevision string) (*SourceRecord, error) {
	rec, err := s.store.Update(id, name, enabled, expectedRevision)
	if err == nil {
		s.Refresh()
	}
	return rec, err
}

// DeleteSource removes a non-builtin source and clears the cache.
func (s *Service) DeleteSource(id string) error {
	err := s.store.Delete(id)
	if err == nil {
		s.Refresh()
	}
	return err
}

// LockActiveSource keeps the matching source active until publication ends.
// The caller must release it and must not perform remote I/O under this lease.
func (s *Service) LockActiveSource(entry CatalogEntry) (func(), error) {
	return s.store.lockActiveRevision(entry.SourceID, entry.SourceRevision)
}

// Refresh drops every cached index document so the next Catalog call re-fetches.
func (s *Service) Refresh() {
	s.mu.Lock()
	s.cache = map[string]cacheEntry{}
	s.mu.Unlock()
}

// Catalog fetches and merges every enabled source into a single deduped
// catalog, annotating each entry with its install state against `installed`.
// A source that fails to fetch/parse is reported degraded (Healthy=false) and
// contributes no entries; the healthy sources still return. When the same id
// appears in more than one source, the first configured source (built-in
// first) wins and later duplicates are dropped.
func (s *Service) Catalog(ctx context.Context, installed []InstalledPlugin) (*CatalogResult, error) {
	sources, err := s.store.List()
	if err != nil {
		return nil, err
	}
	fetched := s.fetchAll(ctx, sources)

	// Merge sequentially in source order so first-source-wins dedup is stable,
	// even though the fetches above ran concurrently.
	installedByID := indexInstalled(installed)
	result := &CatalogResult{Plugins: []CatalogEntry{}, Canvases: []CatalogEntry{}, Sources: []SourceStatus{}}
	seen := map[string]bool{}
	for i, src := range sources {
		status := statusFor(src)
		if !src.Enabled {
			result.Sources = append(result.Sources, status)
			continue
		}
		if fetched[i].err != nil {
			status.Healthy = false
			status.Error = fetched[i].err.Error()
			result.Sources = append(result.Sources, status)
			continue
		}
		if fetched[i].doc.warning != "" {
			status.Healthy = false
			status.Error = fetched[i].doc.warning
		}
		for _, entry := range mergeEntries(fetched[i].doc, src, installedByID, seen) {
			if entry.Kind == marketplaceKindCanvas {
				result.Canvases = append(result.Canvases, entry)
				continue
			}
			result.Plugins = append(result.Plugins, entry)
		}
		result.Sources = append(result.Sources, status)
	}
	return result, nil
}

// ResolveCanvasPackage resolves an exact canvas listing from the configured
// source. The caller supplies only the source and expected identity/digest;
// the package URL and repository URL come from the freshly validated source
// document.
func (s *Service) ResolveCanvasPackage(ctx context.Context, sourceID, packageID, version, digest string) (string, string, error) {
	source, err := s.store.Get(strings.TrimSpace(sourceID))
	if err != nil {
		return "", "", ErrCanvasListingNotFound
	}
	if !source.Enabled {
		return "", "", ErrCanvasListingNotFound
	}
	doc, err := s.fetch(ctx, *source)
	if err != nil {
		return "", "", ErrCanvasListingNotFound
	}
	for _, entry := range doc.Plugins {
		if entry.Kind != marketplaceKindCanvas || entry.ID != packageID {
			continue
		}
		if entry.Version != version || !strings.EqualFold(entry.PackageSHA256, digest) {
			return "", "", ErrCanvasListingStale
		}
		if entry.PackageURL == "" {
			return "", "", ErrCanvasListingNotFound
		}
		return entry.PackageURL, entry.RepoURL, nil
	}
	return "", "", ErrCanvasListingNotFound
}

// ResolveReviewedPlugin resolves the same active source epoch and exact plugin
// listing an operator reviewed, without trusting a client-supplied download URL.
func (s *Service) ResolveReviewedPlugin(ctx context.Context, sourceID, revision, id, version, digest string) (CatalogEntry, error) {
	source, err := s.store.Get(sourceID)
	if err != nil || !source.Enabled || source.Revision != revision || !validSHA256(digest) {
		return CatalogEntry{}, ErrSourceRevision
	}
	doc, err := s.fetch(ctx, *source)
	if err != nil {
		return CatalogEntry{}, err
	}
	for _, entry := range doc.Plugins {
		if entry.Kind == marketplaceKindCanvas || entry.ID != id {
			continue
		}
		if entry.Version == version && strings.EqualFold(entry.PackageSHA256, digest) && entry.PackageURL != "" {
			return annotate(entry, *source, nil), nil
		}
	}
	return CatalogEntry{}, ErrSourceRevision
}

type fetchOutcome struct {
	doc *IndexDocument
	err error
}

// fetchAll fetches every enabled source concurrently, so one slow/unreachable
// source can't serialize (up to 20s each) in front of the others — the Browse
// tab's latency is bounded by the slowest single source, not their sum.
func (s *Service) fetchAll(ctx context.Context, sources []SourceRecord) []fetchOutcome {
	out := make([]fetchOutcome, len(sources))
	var wg sync.WaitGroup
	for i, src := range sources {
		if !src.Enabled {
			continue
		}
		wg.Add(1)
		go func(i int, source SourceRecord) {
			defer wg.Done()
			doc, err := s.fetch(ctx, source)
			out[i] = fetchOutcome{doc: doc, err: err}
		}(i, src)
	}
	wg.Wait()
	return out
}

// mergeEntries appends this source's not-yet-seen entries as annotated catalog
// entries, marking their ids seen so later sources can't shadow them.
func mergeEntries(doc *IndexDocument, src SourceRecord, installed map[string]string, seen map[string]bool) []CatalogEntry {
	out := make([]CatalogEntry, 0, len(doc.Plugins))
	for _, e := range doc.Plugins {
		if e.ID == "" || seen[e.ID] {
			continue
		}
		seen[e.ID] = true
		out = append(out, annotate(e, src, installed))
	}
	return out
}

func statusFor(src SourceRecord) SourceStatus {
	return SourceStatus{
		ID:               src.ID,
		Name:             src.Name,
		URL:              src.URL,
		Enabled:          src.Enabled,
		Builtin:          src.Builtin,
		Healthy:          true,
		Revision:         src.Revision,
		ApprovalRequired: src.ApprovalRequired,
	}
}

func indexInstalled(installed []InstalledPlugin) map[string]string {
	m := make(map[string]string, len(installed))
	for _, p := range installed {
		m[p.ID] = p.Version
	}
	return m
}

// annotate derives a catalog entry's install state from what is installed.
func annotate(e IndexEntry, src SourceRecord, installed map[string]string) CatalogEntry {
	if e.Kind == "" {
		e.Kind = marketplaceKindPlugin
	}
	ce := CatalogEntry{IndexEntry: e, SourceID: src.ID, SourceName: src.Name,
		SourceRevision: src.Revision, InstallState: StateAvailable}
	if v, ok := installed[e.ID]; ok {
		ce.InstalledVersion = v
		if manifest.CompareVersions(v, e.Version) < 0 {
			ce.InstallState = StateUpdateAvailable
		} else {
			ce.InstallState = StateInstalled
		}
	}
	return ce
}

// fetch returns a source's index document from cache when fresh, otherwise
// downloads and caches it.
func (s *Service) fetch(ctx context.Context, source SourceRecord) (*IndexDocument, error) {
	key := source.ID + "/" + source.Revision
	if doc, ok := s.cached(key); ok {
		return doc, nil
	}
	v, err, _ := s.sf.Do(key, func() (any, error) {
		if doc, ok := s.cached(key); ok {
			return doc, nil
		}
		// Detach from the leader's cancellation: the singleflight result is
		// shared across all waiters, so if the first caller navigates away its
		// canceled ctx must not fail everyone else's still-live request. Values
		// are preserved; the client's 20s timeout still bounds the download.
		doc, derr := s.download(context.WithoutCancel(ctx), source.URL)
		if derr != nil {
			return nil, derr
		}
		s.mu.Lock()
		s.cache[key] = cacheEntry{doc: doc, at: s.now()}
		s.mu.Unlock()
		return doc, nil
	})
	if err != nil {
		return nil, err
	}
	return v.(*IndexDocument), nil
}

// cached returns a still-fresh cached document for the source revision.
func (s *Service) cached(key string) (*IndexDocument, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if ce, ok := s.cache[key]; ok && s.now().Sub(ce.at) < s.ttl {
		return ce.doc, true
	}
	return nil, false
}

func (s *Service) download(ctx context.Context, url string) (*IndexDocument, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := s.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("source returned status %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxIndexBytes+1))
	if err != nil {
		return nil, err
	}
	if len(body) > maxIndexBytes {
		return nil, fmt.Errorf("index exceeds %d bytes", maxIndexBytes)
	}
	var doc IndexDocument
	if err := json.Unmarshal(body, &doc); err != nil {
		return nil, fmt.Errorf("parse index: %w", err)
	}
	if err := validateIndexDocument(&doc); err != nil {
		return nil, err
	}
	return &doc, nil
}

func validateIndexDocument(doc *IndexDocument) error {
	if doc.SchemaVersion != 1 {
		return fmt.Errorf("unsupported index schema version %d", doc.SchemaVersion)
	}
	if doc.Plugins == nil {
		return fmt.Errorf("index plugins list is missing")
	}
	seen := make(map[string]struct{}, len(doc.Plugins))
	valid := make([]IndexEntry, 0, len(doc.Plugins))
	var warnings []string
	for _, entry := range doc.Plugins {
		kind := strings.TrimSpace(entry.Kind)
		if kind == "" {
			kind = marketplaceKindPlugin
		}
		if entry.ID == "" {
			warnings = append(warnings, "an entry has no id")
			continue
		}
		if _, exists := seen[entry.ID]; exists {
			warnings = append(warnings, "duplicate entry "+entry.ID)
			continue
		}
		seen[entry.ID] = struct{}{}
		if kind != marketplaceKindPlugin && kind != marketplaceKindCanvas {
			warnings = append(warnings, "entry "+entry.ID+" has an unsupported kind")
			continue
		}
		if err := validatePreviews(entry.Previews, kind == marketplaceKindCanvas); err != nil {
			warnings = append(warnings, "entry "+entry.ID+": "+err.Error())
			continue
		}
		if kind == marketplaceKindCanvas && !validSHA256(entry.PackageSHA256) {
			warnings = append(warnings, "entry "+entry.ID+": canvas package digest is missing or invalid")
			continue
		}
		entry.Kind = kind
		valid = append(valid, entry)
	}
	doc.Plugins = valid
	if len(warnings) > 0 {
		doc.warning = strings.Join(warnings, "; ")
	}
	return nil
}

func validatePreviews(previews []Preview, required bool) error {
	if required && len(previews) == 0 {
		return fmt.Errorf("canvas listings require at least one preview")
	}
	if len(previews) > 8 {
		return fmt.Errorf("preview limit exceeded")
	}
	for _, preview := range previews {
		if utf8.RuneCountInString(strings.TrimSpace(preview.Alt)) < 1 || utf8.RuneCountInString(strings.TrimSpace(preview.Alt)) > 300 {
			return fmt.Errorf("preview alt text is invalid")
		}
		if len(preview.URL) > 2048 {
			return fmt.Errorf("preview URL is too long")
		}
		parsed, err := url.Parse(preview.URL)
		if err != nil || parsed.Scheme != "https" || parsed.Hostname() == "" || parsed.User != nil || parsed.Fragment != "" || parsed.Opaque != "" {
			return fmt.Errorf("preview URL must be an HTTPS URL without credentials or fragments")
		}
	}
	return nil
}

func validSHA256(value string) bool {
	if len(value) != 64 {
		return false
	}
	for _, char := range value {
		if (char < '0' || char > '9') && (char < 'a' || char > 'f') && (char < 'A' || char > 'F') {
			return false
		}
	}
	return true
}

// ApplyQuery filters and sorts a merged catalog per the request. Filtering:
// Text matches id/name/description (case-insensitive substring); Category
// matches any of an entry's categories. Sort: "name" (asc), "recent"
// (updated_at desc), or "stars" (desc, the default).
func ApplyQuery(entries []CatalogEntry, q Query) []CatalogEntry {
	out := make([]CatalogEntry, 0, len(entries))
	text := strings.ToLower(strings.TrimSpace(q.Text))
	category := strings.ToLower(strings.TrimSpace(q.Category))
	kind := strings.ToLower(strings.TrimSpace(q.Kind))
	for _, e := range entries {
		entryKind := strings.ToLower(strings.TrimSpace(e.Kind))
		if entryKind == "" {
			entryKind = marketplaceKindPlugin
		}
		if (kind == "" || entryKind == kind) && matchesText(e, text) && matchesCategory(e, category) && matchesFileExtension(e, q.Extension) {
			out = append(out, e)
		}
	}
	sortEntries(out, q.Sort)
	return out
}

func matchesText(e CatalogEntry, text string) bool {
	if text == "" {
		return true
	}
	hay := strings.ToLower(e.ID + " " + e.Name + " " + e.Description)
	return strings.Contains(hay, text)
}

func matchesCategory(e CatalogEntry, category string) bool {
	if category == "" {
		return true
	}
	for _, c := range e.Categories {
		if strings.ToLower(c) == category {
			return true
		}
	}
	return false
}

func sortEntries(entries []CatalogEntry, mode string) {
	switch mode {
	case "name":
		sort.SliceStable(entries, func(i, j int) bool {
			return strings.ToLower(entries[i].Name) < strings.ToLower(entries[j].Name)
		})
	case "recent":
		sort.SliceStable(entries, func(i, j int) bool {
			return entries[i].UpdatedAt > entries[j].UpdatedAt
		})
	default: // "stars"
		sort.SliceStable(entries, func(i, j int) bool {
			return starsBefore(entries[i].Stars, entries[j].Stars)
		})
	}
}

// starsBefore orders by star count descending, with unknown (nil) stars sorted
// last so a repo whose star lookup failed never outranks a real one.
func starsBefore(a, b *int) bool {
	if a == nil {
		return false
	}
	if b == nil {
		return true
	}
	return *a > *b
}

func matchesFileExtension(entry CatalogEntry, query string) bool {
	if query == "" {
		return true
	}
	extension := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(query)), ".")
	if len(extension) == 0 || len(extension) > 32 {
		return false
	}
	for _, char := range extension {
		if (char < 'a' || char > 'z') && (char < '0' || char > '9') && char != '_' && char != '-' {
			return false
		}
	}
	for _, supported := range entry.FileExtensions {
		if supported == extension {
			return true
		}
	}
	return false
}
