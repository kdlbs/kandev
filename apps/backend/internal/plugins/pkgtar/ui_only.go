package pkgtar

import (
	"archive/tar"
	"compress/gzip"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/kandev/kandev/internal/plugins/manifest"
)

// UIOnlyPolicy has no production release floor until the host supports activation.
type UIOnlyPolicy struct{ Floor string }

func (p UIOnlyPolicy) validate(m *manifest.Manifest) error {
	if m.PackageKind == manifest.UIOnlyKind {
		return m.ValidateUIOnly(p.Floor)
	}
	return m.Validate()
}

// Extract verifies a UI-only archive and stages inert files in a private
// directory under an existing caller-owned root.
func (p UIOnlyPolicy) Extract(r io.Reader, root, host string) (*InstallResult, error) {
	files, result, err := p.verifyArchive(r, true)
	if err != nil {
		return nil, err
	}
	m := result.Manifest
	if m.PackageKind != manifest.UIOnlyKind {
		return nil, ErrManifestInvalid
	}
	if err := m.CheckUIOnlyHost(host); err != nil {
		return nil, err
	}
	dir, err := os.MkdirTemp(root, ".ui-*")
	if err != nil {
		return nil, err
	}
	if err := writePackageFiles(dir, files, nil); err != nil {
		_ = os.RemoveAll(dir)
		return nil, err
	}
	return &InstallResult{Manifest: m, Version: m.Version, InstallPath: dir}, nil
}

func readUIOnly(r io.Reader, m *manifest.Manifest) (map[string][]byte, error) {
	gz, err := gzip.NewReader(r)
	if err != nil {
		return nil, err
	}
	defer func() { _ = gz.Close() }()
	limited := &io.LimitedReader{R: gz, N: maxPackageTotalSize + (1 << 20)}
	tr := tar.NewReader(limited)
	allowed := map[string]bool{manifestFileName: true, checksumsFileName: true, strings.TrimPrefix(m.UI.Bundle, "/"): true}
	files := make(map[string][]byte)
	remaining := maxPackageTotalSize
	var padding int64
	for len(allowed) > 0 {
		h, err := tr.Next()
		if err != nil {
			return nil, err
		}
		if !allowed[h.Name] || h.Typeflag != tar.TypeReg || h.Mode&0111 != 0 || h.Linkname != "" {
			return nil, fmt.Errorf("pkgtar: unexpected UI-only member %q", h.Name)
		}
		delete(allowed, h.Name)
		if h.Size <= 0 || h.Size > min(maxPackageFileSize, remaining) {
			return nil, fmt.Errorf("pkgtar: invalid UI-only size for %q", h.Name)
		}
		data, err := readCapped(tr, h.Size)
		if err != nil {
			return nil, err
		}
		padding = (512 - h.Size%512) % 512
		remaining -= h.Size
		files[h.Name] = data
	}
	// Next skips metadata headers. Inspect the remaining bytes directly so
	// only alignment padding and complete zero blocks can follow the payload.
	if !validTarPadding(limited, padding) {
		return nil, fmt.Errorf("pkgtar: invalid UI-only archive trailer")
	}
	return files, nil
}

func validTarPadding(r *io.LimitedReader, padding int64) bool {
	var block [512]byte
	if _, err := io.ReadFull(r, block[:padding]); err != nil || block != [512]byte{} {
		return false
	}
	for blocks := 0; ; blocks++ {
		n, err := io.ReadFull(r, block[:])
		if n == 0 && err == io.EOF {
			return blocks >= 2 && r.N > 0
		}
		if err != nil || block != [512]byte{} {
			return false
		}
	}
}
