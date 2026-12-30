// Package tscompiler fetches the pinned native TypeScript compiler on first use
// and runs it over in-memory files.
//
// The compiler is not shipped with Kandev. The version and the published npm
// sha512 integrity of every supported platform package are pinned here, and the
// archive is verified before a single byte of it is unpacked. Requests carry no
// user, workspace or project data.
package tscompiler

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"crypto/sha512"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"golang.org/x/sync/singleflight"
)

// Version is the pinned stable native TypeScript release.
const Version = "7.1.2"

const (
	defaultRegistryURL     = "https://registry.npmjs.org"
	defaultDownloadTimeout = 3 * time.Minute
	defaultRunTimeout      = 10 * time.Second
	defaultMemoryLimit     = 512 << 20
	maxArchiveBytes        = 40 << 20
	maxUnpackedBytes       = 96 << 20
	maxArchiveEntries      = 500
	userAgent              = "kandev"
	platformWindows        = "windows"
)

type platformPackage struct {
	name      string // npm platform suffix
	integrity string // npm dist.integrity
}

// pinnedPackages is keyed by GOOS/GOARCH.
var pinnedPackages = map[string]platformPackage{
	"linux/amd64":   {"linux-x64", "sha512-LSv/JtN5OWFCbptROBUlqgGaYF1f7oF8jDCvrZiGIUQJZZEfCWI6QPVzV3L/o8at0PavPSzrjVhfUPdpJvg0cg=="},
	"linux/arm64":   {"linux-arm64", "sha512-zq0kYEeJC23DfgGqh8muxOJEAhNxbWpsHpjz1iSex7sO7mX5tGZsLPmIGQO7IkJPQYNLxSQRX4FHpvH094uT1w=="},
	"darwin/amd64":  {"darwin-x64", "sha512-M6lYqP/RRk/R7qhC1/1w529Ta9j+xPmPC07VVqJffPRDcSeV6gapFu3z6kpjv8pt5D3ukjjonG7OZ+6laa4A9Q=="},
	"darwin/arm64":  {"darwin-arm64", "sha512-ROVgh8dtipoZEPF/9iT0KXjmSYYqEvJkE0lZ04hCOXuJM7aaZk/cqorkjTTxTg5flNNmgTkinIMKLso7xsqQAA=="},
	"windows/amd64": {"win32-x64", "sha512-SNVdGaIOq1Ju3DwgbFp6ZgO3mLjR2Glav8VZkTVcfl3yrVVnU5XXKHLHzSNuuQzh/eB72A/+ekqeJ3vr8ofvgQ=="},
	"windows/arm64": {"win32-arm64", "sha512-rX04yghyJ/j+MHeTZ4tF+UEGxJd5ou3vN8/MhEP1HyiGwxDx+di6AWv7jfQppBW5L31d9eIraIgkI64SDwYiFA=="},
}

var (
	// ErrUnsupportedPlatform means no compiler is published for this host.
	ErrUnsupportedPlatform = errors.New("the plugin checker does not support this platform")
	// ErrUnavailable means the compiler could not be fetched or installed. It
	// is retryable.
	ErrUnavailable = errors.New("the plugin checker could not be downloaded; check the network and try again")
	// ErrIntegrity means the downloaded archive did not match the pinned hash.
	ErrIntegrity = errors.New("the plugin checker download failed its integrity check")
)

// Options configure a Manager. Only Dir is required; the rest exist for tests.
type Options struct {
	Dir             string // writable directory inside the Kandev data directory
	RegistryURL     string
	HTTPClient      *http.Client
	DownloadTimeout time.Duration
	RunTimeout      time.Duration
	MemoryLimit     int64
	Platform        string            // GOOS/GOARCH
	Integrity       map[string]string // overrides pinned integrity, by platform
}

// Manager owns the installed compiler.
type Manager struct {
	options Options
	flight  singleflight.Group
}

// New returns a Manager. It performs no I/O.
func New(options Options) *Manager {
	if options.RegistryURL == "" {
		options.RegistryURL = defaultRegistryURL
	}
	if options.HTTPClient == nil {
		options.HTTPClient = http.DefaultClient
	}
	if options.DownloadTimeout <= 0 {
		options.DownloadTimeout = defaultDownloadTimeout
	}
	if options.RunTimeout <= 0 {
		options.RunTimeout = defaultRunTimeout
	}
	if options.MemoryLimit <= 0 {
		options.MemoryLimit = defaultMemoryLimit
	}
	if options.Platform == "" {
		options.Platform = runtime.GOOS + "/" + runtime.GOARCH
	}
	return &Manager{options: options}
}

// Ensure returns the path of the verified compiler binary, downloading it on
// first use. Concurrent callers share one download, and cancelling one caller
// does not cancel the others. An installed compiler is reused offline.
func (m *Manager) Ensure(ctx context.Context) (string, error) {
	pkg, ok := pinnedPackages[m.options.Platform]
	if !ok {
		return "", ErrUnsupportedPlatform
	}
	if override := m.options.Integrity[m.options.Platform]; override != "" {
		pkg.integrity = override
	}
	install := filepath.Join(m.options.Dir, "typescript-"+Version+"-"+pkg.name)
	binary := filepath.Join(install, "lib", "tsc")
	if strings.HasPrefix(m.options.Platform, platformWindows+"/") {
		binary += ".exe"
	}
	if isRegularFile(binary) {
		return binary, nil
	}
	result := m.flight.DoChan(install, func() (any, error) {
		if isRegularFile(binary) {
			return nil, nil
		}
		downloadCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), m.options.DownloadTimeout)
		defer cancel()
		return nil, m.install(downloadCtx, pkg, install, binary)
	})
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case r := <-result:
		if r.Err != nil {
			return "", r.Err
		}
		return binary, nil
	}
}

func isRegularFile(name string) bool {
	info, err := os.Lstat(name)
	return err == nil && info.Mode().IsRegular()
}

func (m *Manager) install(ctx context.Context, pkg platformPackage, install, binary string) error {
	if err := os.MkdirAll(m.options.Dir, 0o700); err != nil {
		return fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	staging, err := os.MkdirTemp(m.options.Dir, ".staging-*")
	if err != nil {
		return fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	defer func() { _ = os.RemoveAll(staging) }()

	archive := filepath.Join(staging, "package.tgz")
	if err := m.download(ctx, pkg, archive); err != nil {
		return err
	}
	tree := filepath.Join(staging, "tree")
	if err := extract(archive, tree); err != nil {
		return fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	staged := filepath.Join(tree, "lib", filepath.Base(binary))
	if !isRegularFile(staged) {
		return fmt.Errorf("%w: archive has no compiler binary", ErrUnavailable)
	}
	if err := os.Chmod(staged, 0o700); err != nil {
		return fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	// A leftover directory without a binary is a broken install; replace it.
	if !isRegularFile(binary) {
		if err := os.RemoveAll(install); err != nil {
			return fmt.Errorf("%w: %w", ErrUnavailable, err)
		}
	}
	if err := os.Rename(tree, install); err != nil && !isRegularFile(binary) {
		return fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	return nil
}

// download writes the archive to dest and rejects it unless it matches the
// pinned integrity.
func (m *Manager) download(ctx context.Context, pkg platformPackage, dest string) error {
	url := fmt.Sprintf("%s/@typescript/typescript-%s/-/typescript-%s-%s.tgz",
		strings.TrimRight(m.options.RegistryURL, "/"), pkg.name, pkg.name, Version)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	req.Header.Set("User-Agent", userAgent)
	response, err := m.options.HTTPClient.Do(req)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("%w: registry returned %d", ErrUnavailable, response.StatusCode)
	}
	file, err := os.OpenFile(dest, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	hash := sha512.New()
	written, copyErr := io.Copy(io.MultiWriter(file, hash), io.LimitReader(response.Body, maxArchiveBytes+1))
	if closeErr := file.Close(); copyErr == nil {
		copyErr = closeErr
	}
	if copyErr != nil {
		return fmt.Errorf("%w: %w", ErrUnavailable, copyErr)
	}
	if written > maxArchiveBytes {
		return fmt.Errorf("%w: archive is too large", ErrIntegrity)
	}
	if "sha512-"+base64.StdEncoding.EncodeToString(hash.Sum(nil)) != pkg.integrity {
		return ErrIntegrity
	}
	return nil
}

// extract unpacks the npm archive below dest. Only regular files and
// directories under "package/" are accepted: links, devices, absolute names
// and traversal fail the whole install.
func extract(archive, dest string) error {
	file, err := os.Open(archive)
	if err != nil {
		return err
	}
	defer func() { _ = file.Close() }()
	compressed, err := gzip.NewReader(file)
	if err != nil {
		return err
	}
	reader := tar.NewReader(compressed)
	var total int64
	for entries := 0; ; entries++ {
		header, err := reader.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		if entries >= maxArchiveEntries {
			return errors.New("archive has too many entries")
		}
		name, err := entryName(header.Name)
		if err != nil {
			return err
		}
		target := filepath.Join(dest, filepath.FromSlash(name))
		switch header.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(target, 0o700); err != nil {
				return err
			}
		case tar.TypeReg:
			total += header.Size
			if header.Size < 0 || total > maxUnpackedBytes {
				return errors.New("archive unpacks to too many bytes")
			}
			if err := writeEntry(target, reader, header.Size); err != nil {
				return err
			}
		default:
			return fmt.Errorf("archive entry %q is not a regular file", header.Name)
		}
	}
}

// entryName returns the slash path below "package/", or "." for the root.
func entryName(raw string) (string, error) {
	clean := path.Clean(raw)
	if clean == "package" {
		return ".", nil
	}
	name, ok := strings.CutPrefix(clean, "package/")
	if !ok || strings.ContainsAny(name, `\:`) || !filepath.IsLocal(filepath.FromSlash(name)) ||
		strings.Contains("/"+raw+"/", "/../") {
		return "", fmt.Errorf("archive entry %q escapes the package", raw)
	}
	return name, nil
}

func writeEntry(target string, source io.Reader, size int64) error {
	if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
		return err
	}
	out, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, copyErr := io.CopyN(out, source, size)
	if closeErr := out.Close(); copyErr == nil {
		copyErr = closeErr
	}
	return copyErr
}
