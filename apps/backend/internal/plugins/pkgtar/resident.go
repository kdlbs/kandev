package pkgtar

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"hash"
	"io"
	"io/fs"
	"os"

	"github.com/kandev/kandev/internal/plugins/manifest"
)

// VerifyResident checks an extracted tree against the checksum-list digest
// captured at installation, including the bytes used to parse its manifest.
// A receipt is not an approval and does not make the path immutable.
func VerifyResident(path, checksumsSHA256 string) (*manifest.Manifest, error) {
	if len(checksumsSHA256) != sha256.Size*2 {
		return nil, ErrMissingChecksums
	}
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("%w: package root is not a directory", ErrPathTraversal)
	}
	root, err := os.OpenRoot(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = root.Close() }()
	f := root.FS()
	checks, err := readResidentChecksums(f, checksumsSHA256)
	if err != nil {
		return nil, err
	}
	verification := residentTraversal{files: f, checks: checks, digest: sha256.New(), buffer: make([]byte, 32<<10)}
	if err := fs.WalkDir(f, ".", verification.verifyEntry); err != nil {
		return nil, err
	}
	if len(checks) != 0 || verification.manifest == nil {
		return nil, fmt.Errorf("%w: extracted files are missing", ErrChecksumMismatch)
	}
	return verification.manifest, nil
}

type residentTraversal struct {
	files    fs.FS
	checks   map[string]string
	digest   hash.Hash
	buffer   []byte
	manifest *manifest.Manifest
}

func readResidentChecksums(files fs.FS, expected string) (map[string]string, error) {
	info, err := fs.Stat(files, checksumsFileName)
	if err != nil || !info.Mode().IsRegular() {
		return nil, ErrMissingChecksums
	}
	buf, err := readResidentFile(files, checksumsFileName, maxPackageFileSize)
	if err != nil {
		return nil, err
	}
	digest := sha256.Sum256(buf)
	if hex.EncodeToString(digest[:]) != expected {
		return nil, fmt.Errorf("%w: checksum list differs from installation receipt", ErrChecksumMismatch)
	}
	return parseChecksums(buf)
}

func (v *residentTraversal) verifyEntry(name string, entry fs.DirEntry, walkErr error) error {
	if walkErr != nil || entry.IsDir() {
		return walkErr
	}
	if !entry.Type().IsRegular() {
		return fmt.Errorf("%w: non-regular extracted file %q", ErrPathTraversal, name)
	}
	if name == checksumsFileName || name == checksumsSigFileName {
		return nil
	}
	want, ok := v.checks[name]
	if !ok {
		return fmt.Errorf("%w: %s", ErrUnlistedFile, name)
	}
	delete(v.checks, name)
	if name == manifestFileName {
		return v.verifyManifest(want)
	}
	return v.verifyFile(name, want)
}

func (v *residentTraversal) verifyManifest(want string) error {
	data, err := readResidentFile(v.files, manifestFileName, maxManifestSize)
	if err != nil {
		return err
	}
	sum := sha256.Sum256(data)
	if hex.EncodeToString(sum[:]) != want {
		return fmt.Errorf("%w: %s", ErrChecksumMismatch, manifestFileName)
	}
	v.manifest, err = parseManifestBytes(data)
	return err
}

func (v *residentTraversal) verifyFile(name, want string) error {
	f, err := v.files.Open(name)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	v.digest.Reset()
	size, err := io.CopyBuffer(v.digest, io.LimitReader(f, maxPackageFileSize+1), v.buffer)
	if err != nil {
		return err
	}
	var sum [sha256.Size]byte
	if size > maxPackageFileSize || hex.EncodeToString(v.digest.Sum(sum[:0])) != want {
		return fmt.Errorf("%w: %s", ErrChecksumMismatch, name)
	}
	return nil
}

func readResidentFile(files fs.FS, name string, limit int64) ([]byte, error) {
	f, err := files.Open(name)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	return readCapped(f, limit)
}
