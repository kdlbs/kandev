package pkgtar

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
)

// DigestTree returns a content digest over every regular file under root,
// including package-relative paths. It recomputes from the bytes currently on
// disk and rejects links or other non-regular entries so a manifest hash or
// policy counter cannot stand in for loaded package evidence.
func DigestTree(root string) (string, error) {
	if err := digestRootDirectory(root); err != nil {
		return "", err
	}
	paths, err := digestTreePaths(root)
	if err != nil {
		return "", err
	}
	hash := sha256.New()
	for _, rel := range paths {
		if err := digestTreeFile(hash, root, rel); err != nil {
			return "", err
		}
	}
	return "sha256:" + hex.EncodeToString(hash.Sum(nil)), nil
}

func digestRootDirectory(root string) error {
	if root == "" {
		return fmt.Errorf("pkgtar: digest empty install path")
	}
	info, err := os.Lstat(root)
	if err != nil {
		return fmt.Errorf("pkgtar: digest install path: %w", err)
	}
	if !info.IsDir() {
		return fmt.Errorf("pkgtar: digest install path is not a directory")
	}
	return nil
}

func digestTreePaths(root string) ([]string, error) {
	var paths []string
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if path == root {
			return nil
		}
		if entry.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("pkgtar: digest rejects symlink %s", path)
		}
		if entry.IsDir() {
			return nil
		}
		if !entry.Type().IsRegular() {
			return fmt.Errorf("pkgtar: digest rejects non-regular entry %s", path)
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		paths = append(paths, filepath.ToSlash(rel))
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("pkgtar: walk install path: %w", err)
	}
	sort.Strings(paths)
	return paths, nil
}

func digestTreeFile(hash io.Writer, root, rel string) error {
	path := filepath.Join(root, filepath.FromSlash(rel))
	if _, err := fmt.Fprintf(hash, "%d:%s\x00", len(rel), rel); err != nil {
		return err
	}
	file, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("pkgtar: digest open %s: %w", rel, err)
	}
	info, statErr := file.Stat()
	if statErr != nil {
		_ = file.Close()
		return fmt.Errorf("pkgtar: digest stat %s: %w", rel, statErr)
	}
	if _, err := fmt.Fprintf(hash, "%d\x00", info.Size()); err != nil {
		_ = file.Close()
		return err
	}
	if _, err := io.Copy(hash, file); err != nil {
		_ = file.Close()
		return fmt.Errorf("pkgtar: digest read %s: %w", rel, err)
	}
	if err := file.Close(); err != nil {
		return fmt.Errorf("pkgtar: digest close %s: %w", rel, err)
	}
	return nil
}
