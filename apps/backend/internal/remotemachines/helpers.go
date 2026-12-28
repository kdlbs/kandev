package remotemachines

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/kandev/kandev/internal/remotemachines/wire"
)

// HelperSource resolves agentctl helper binaries by "os/arch" platform.
// PinnedHelperDigest returns a release-manifest digest without resolving the
// file; ok is false for unpinned development builds.
type HelperSource interface {
	ResolveHelper(ctx context.Context, platform string) (string, error)
	PinnedHelperDigest(platform string) (digest string, ok bool, err error)
}

// HelperCatalog lists and serves verified helpers. Unpinned digests are
// computed once per file identity.
type HelperCatalog struct {
	source HelperSource
	mu     sync.Mutex
	cache  map[string]cachedDigest
}

type cachedDigest struct {
	size    int64
	modTime time.Time
	digest  string
}

// NewHelperCatalog wraps a helper source.
func NewHelperCatalog(source HelperSource) *HelperCatalog {
	return &HelperCatalog{source: source, cache: map[string]cachedDigest{}}
}

// Digest returns the expected SHA-256 of a platform's helper.
func (c *HelperCatalog) Digest(ctx context.Context, platform string) (string, error) {
	if digest, ok, err := c.source.PinnedHelperDigest(platform); err != nil || ok {
		return digest, err
	}
	path, err := c.source.ResolveHelper(ctx, platform)
	if err != nil {
		return "", err
	}
	return c.fileDigest(path)
}

func (c *HelperCatalog) fileDigest(path string) (string, error) {
	info, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	c.mu.Lock()
	cached, ok := c.cache[path]
	c.mu.Unlock()
	if ok && cached.size == info.Size() && cached.modTime.Equal(info.ModTime()) {
		return cached.digest, nil
	}
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer func() { _ = file.Close() }()
	hasher := sha256.New()
	if _, err := io.Copy(hasher, file); err != nil {
		return "", err
	}
	digest := hex.EncodeToString(hasher.Sum(nil))
	c.mu.Lock()
	c.cache[path] = cachedDigest{size: info.Size(), modTime: info.ModTime(), digest: digest}
	c.mu.Unlock()
	return digest, nil
}

// Downloads lists every supported platform whose helper is available.
func (c *HelperCatalog) Downloads(ctx context.Context, pairingURL string) []HelperDownload {
	out := []HelperDownload{}
	if c == nil {
		return out
	}
	for _, platform := range wire.SupportedPlatforms {
		digest, err := c.Digest(ctx, platform)
		if err != nil || digest == "" {
			continue
		}
		out = append(out, HelperDownload{Platform: platform, URL: pairingURL + wire.HelperPathPrefix + platformSlug(platform), SHA256: digest})
	}
	return out
}

func platformSlug(platform string) string { return strings.ReplaceAll(platform, "/", "-") }
