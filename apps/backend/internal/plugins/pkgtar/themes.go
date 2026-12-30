package pkgtar

import (
	"fmt"
	"io"
	"io/fs"
	"os"

	"github.com/kandev/kandev/internal/plugins/manifest"
	"github.com/kandev/kandev/internal/plugins/themes"
)

const MaxThemePackageBytes = 8 << 20

func validateThemeFiles(m *manifest.Manifest, files map[string][]byte) error {
	allowed := map[string]int{manifestFileName: 64 << 10, checksumsFileName: 64 << 10}
	for _, name := range []string{"README", "README.md", "README.txt", "LICENSE", "LICENSE.txt", "NOTICE", "NOTICE.txt"} {
		allowed[name] = 64 << 10
	}
	for _, theme := range m.Themes {
		allowed[theme.Path] = themes.MaxDefinitionBytes
		data, ok := files[theme.Path]
		if !ok {
			return fmt.Errorf("theme_missing: %s", theme.Path)
		}
		if _, err := themes.Parse(data, theme.Base); err != nil {
			return fmt.Errorf("theme %s: %w", theme.Key, err)
		}
	}
	total := 0
	for name, data := range files {
		limit, ok := allowed[name]
		if !ok {
			return fmt.Errorf("theme_file: undeclared file %q", name)
		}
		if len(data) > limit {
			return fmt.Errorf("theme_size: %s exceeds %d bytes", name, limit)
		}
		total += len(data)
	}
	if len(files) > 128 || total > MaxThemePackageBytes {
		return fmt.Errorf("theme_size: package limit exceeded")
	}
	return nil
}

// ReadThemeDirectory revalidates persisted data before enabling or restoring it.
func ReadThemeDirectory(dir string) (*manifest.Manifest, map[string]*themes.Definition, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = root.Close() }()
	files, err := readThemeDirectoryFiles(root)
	if err != nil {
		return nil, nil, err
	}
	if err = verifyPackageIntegrity(files, false); err != nil {
		return nil, nil, err
	}
	m, err := manifest.Parse(files[manifestFileName])
	if err != nil {
		return nil, nil, fmt.Errorf("%w: %v", ErrManifestInvalid, err)
	}
	if err := m.Validate(); err != nil {
		return nil, nil, fmt.Errorf("%w: %v", ErrManifestInvalid, err)
	}
	if err := validatePackageFiles(m, files, false); err != nil {
		return nil, nil, err
	}
	if !m.IsThemeDistribution() {
		return nil, nil, fmt.Errorf("theme_profile: theme package required")
	}
	definitions := make(map[string]*themes.Definition, len(m.Themes))
	for _, theme := range m.Themes {
		definition, err := themes.Parse(files[theme.Path], theme.Base)
		if err != nil {
			return nil, nil, err
		}
		definitions[theme.Key] = definition
	}
	return m, definitions, nil
}

func readThemeDirectoryFiles(root *os.Root) (map[string][]byte, error) {
	files := map[string][]byte{}
	total := 0
	err := fs.WalkDir(root.FS(), ".", func(name string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			return nil
		}
		if !entry.Type().IsRegular() {
			return fmt.Errorf("theme_file: regular files required")
		}
		if len(files) >= 128 {
			return fmt.Errorf("theme_size: too many files")
		}
		file, err := root.Open(name)
		if err != nil {
			return err
		}
		data, readErr := readCapped(file, themes.MaxDefinitionBytes)
		closeErr := file.Close()
		if readErr != nil {
			return readErr
		}
		if closeErr != nil {
			return closeErr
		}
		total += len(data)
		if total > MaxThemePackageBytes {
			return fmt.Errorf("theme_size: expanded limit exceeded")
		}
		files[name] = data
		return nil
	})
	return files, err
}

// A bounded compressed spool lets manifest discovery precede allocation of
// expanded files even when the manifest is the last archive entry.
func (p UIOnlyPolicy) readProfileArchive(r io.Reader, totalLimit int64) (map[string][]byte, *manifest.Manifest, error) {
	spool, err := os.CreateTemp("", "kandev-package-*")
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = spool.Close(); _ = os.Remove(spool.Name()) }()
	const compressedLimit = MaxPackageBytes
	size, err := io.Copy(spool, io.LimitReader(r, compressedLimit+1))
	if err != nil {
		return nil, nil, err
	}
	if size > compressedLimit {
		return nil, nil, fmt.Errorf("%w: compressed size limit exceeded", ErrPackageTooLarge)
	}
	if _, err = spool.Seek(0, io.SeekStart); err != nil {
		return nil, nil, err
	}
	m, err := p.inspect(spool)
	if err != nil {
		return nil, nil, fmt.Errorf("%w: %w", ErrManifestInvalid, err)
	}
	if _, err = spool.Seek(0, io.SeekStart); err != nil {
		return nil, nil, err
	}
	var files map[string][]byte
	switch {
	case m.PackageKind == manifest.UIOnlyKind:
		files, err = readUIOnly(spool, m)
	case m.IsThemeDistribution():
		if size > MaxThemePackageBytes {
			return nil, nil, fmt.Errorf("theme_size: compressed size limit exceeded")
		}
		files, err = readArchiveLimited(spool, themes.MaxDefinitionBytes, MaxThemePackageBytes, 128)
	default:
		files, err = readArchiveLimited(spool, maxPackageFileSize, totalLimit, 0)
	}
	return files, m, err
}
