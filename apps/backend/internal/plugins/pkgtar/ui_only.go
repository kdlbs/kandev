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
	files, result, err := p.verifyArchive(r, true, maxPackageTotalSize)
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
	totalLimit := min(maxPackageTotalSize, MaxPackageBytes)
	limited := &io.LimitedReader{R: gz, N: totalLimit + (1 << 20)}
	checker := &padChecker{r: limited}
	tr := tar.NewReader(checker)
	allowed := map[string]bool{manifestFileName: true, checksumsFileName: true, strings.TrimPrefix(m.UI.Bundle, "/"): true}
	files := make(map[string][]byte)
	remaining := totalLimit
	for len(allowed) > 0 {
		before, padding := limited.N, checker.padding
		h, err := tr.Next()
		if err != nil {
			return nil, err
		}
		if !validUIOnlyHeader(h, before-limited.N-padding) {
			return nil, fmt.Errorf("pkgtar: unexpected UI-only archive metadata")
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
		// tar.Reader skips inter-member padding on the next header read; arm
		// the stream checker now so nonzero padding fails before advancing.
		checker.padding = (512 - h.Size%512) % 512
		remaining -= h.Size
		files[h.Name] = data
	}
	// Next skips metadata headers. Inspect the remaining bytes directly so
	// only alignment padding and complete zero blocks can follow the payload.
	if !validTarPadding(limited, checker.padding) {
		return nil, fmt.Errorf("pkgtar: invalid UI-only archive trailer")
	}
	return files, nil
}

// A portable long filename can require one metadata header and one data block.
func validUIOnlyHeader(h *tar.Header, size int64) bool {
	if size == 512 {
		return true
	}
	if size != 3*512 || len(h.Name) <= 100 {
		return false
	}
	return h.Format == tar.FormatGNU ||
		(h.Format == tar.FormatPAX && len(h.PAXRecords) == 1 && h.PAXRecords["path"] == h.Name)
}

type padChecker struct {
	r       *io.LimitedReader
	padding int64
}

func (p *padChecker) Read(b []byte) (int, error) {
	n, err := p.r.Read(b)
	if p.padding > 0 && n > 0 {
		check := min(int64(n), p.padding)
		for _, c := range b[:check] {
			if c != 0 {
				return 0, fmt.Errorf("pkgtar: nonzero UI-only archive padding")
			}
		}
		p.padding -= check
	}
	return n, err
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
