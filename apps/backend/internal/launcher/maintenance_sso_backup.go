package launcher

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/kandev/kandev/internal/common/config"
	"github.com/kandev/kandev/internal/secrets"
)

func recordVerifiedSSOBackup(source *ssoPrepareSource, dir, path, expected string) error {
	digest, err := privateStateDigest(path)
	if err != nil || digest != expected {
		return errors.New("recovery artifact changed during verification")
	}
	evidence := struct {
		Engine   string            `json:"engine"`
		Target   string            `json:"target_sha256"`
		Artifact string            `json:"artifact_digest"`
		Source   ssoPrepareProfile `json:"source"`
	}{source.engine, source.targetToken, digest, source.profile}
	data, err := json.MarshalIndent(evidence, "", "  ")
	if err != nil {
		return err
	}
	file, err := os.OpenFile(filepath.Join(dir, "verified.json"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, writeErr := file.Write(data)
	if err := errors.Join(writeErr, file.Sync(), file.Close()); err != nil {
		return err
	}
	return syncSSOBackupDirectories(dir, syncSSODirectory)
}

// Publish children before their parents, including the entry for maintenance
// in the existing home. Both engines require this barrier before schema DDL.
func syncSSOBackupDirectories(dir string, syncDir func(string) error) error {
	root := filepath.Dir(dir)
	maintenance := filepath.Dir(root)
	dirs := []string{filepath.Dir(maintenance), maintenance, root}
	err := filepath.WalkDir(dir, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			dirs = append(dirs, path)
		} else if !entry.Type().IsRegular() {
			return fmt.Errorf("unexpected recovery artifact: %s", path)
		}
		return nil
	})
	if err != nil {
		return err
	}
	for i := len(dirs) - 1; i >= 0; i-- {
		if err := syncDir(dirs[i]); err != nil {
			return fmt.Errorf("sync recovery directory %s: %w", dirs[i], err)
		}
	}
	return nil
}

func canonicalExistingDirectory(path string) (string, error) {
	if err := rejectSymlinkComponents(path); err != nil {
		return "", err
	}
	info, err := os.Stat(path)
	if err != nil || !info.IsDir() {
		return "", errors.New("directory does not exist")
	}
	return filepath.EvalSymlinks(path)
}

func newSSOPrepareBackupDir(home string) (string, error) {
	root := filepath.Join(home, "maintenance", "sso-preparation")
	if err := rejectSymlinkComponents(root); err != nil {
		return "", err
	}
	if err := os.MkdirAll(root, 0o700); err != nil {
		return "", err
	}
	if err := os.Chmod(root, 0o700); err != nil {
		return "", err
	}
	dir := filepath.Join(root, time.Now().UTC().Format("20060102T150405.000000000Z"))
	if err := os.Mkdir(dir, 0o700); err != nil {
		return "", err
	}
	return dir, nil
}

func copySSOPrepareHostState(cfg *config.Config, backupDir string) error {
	configPath := cfg.Source.FilePath
	if configPath == "" {
		return errors.New("verified recovery requires a file-backed Kandev configuration")
	}
	if err := rejectSymlinkComponents(configPath); err != nil {
		return err
	}
	key := filepath.Join(resolveDataDirForConfig(cfg), secrets.MasterKeyFile)
	if err := rejectSymlinkComponents(key); err != nil {
		return err
	}
	if info, err := os.Lstat(key); err != nil || !info.Mode().IsRegular() || info.Size() != secrets.MasterKeySize {
		return errors.New("verified recovery requires the existing master key")
	}
	if err := copyPrivateRegularFile(key, filepath.Join(backupDir, secrets.MasterKeyFile)); err != nil {
		return fmt.Errorf("copy master key: %w", err)
	}
	if err := copyPrivateRegularFile(configPath, filepath.Join(backupDir, "config.yaml")); err != nil {
		return fmt.Errorf("copy matching Kandev configuration: %w", err)
	}
	pluginsDir := filepath.Join(resolveDataDirForConfig(cfg), "plugins")
	if err := rejectSymlinkComponents(pluginsDir); err != nil {
		return err
	}
	if info, err := os.Lstat(pluginsDir); err == nil {
		if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			return errors.New("plugin state directory is not a regular directory")
		}
		if err := copyPrivateTree(pluginsDir, filepath.Join(backupDir, "plugins")); err != nil {
			return fmt.Errorf("copy matching plugin state: %w", err)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

func copyPrivateRegularFile(source, target string) error {
	info, err := os.Lstat(source)
	if err != nil || !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 {
		return errors.New("source is missing or not a regular file")
	}
	input, err := os.Open(source)
	if err != nil {
		return err
	}
	defer func() { _ = input.Close() }()
	mode := os.FileMode(0600)
	if info.Mode()&0111 != 0 {
		mode = 0700
	}
	output, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(output, input)
	syncErr := output.Sync()
	closeErr := output.Close()
	return errors.Join(copyErr, syncErr, closeErr)
}

func copyPrivateTree(source, target string) error {
	if err := os.Mkdir(target, 0o700); err != nil {
		return err
	}
	entries, err := os.ReadDir(source)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		from, to := filepath.Join(source, entry.Name()), filepath.Join(target, entry.Name())
		info, err := os.Lstat(from)
		if err != nil || info.Mode()&os.ModeSymlink != 0 {
			return errors.New("plugin state contains a missing or symbolic-link entry")
		}
		if info.IsDir() {
			if err := copyPrivateTree(from, to); err != nil {
				return err
			}
			continue
		}
		if err := copyPrivateRegularFile(from, to); err != nil {
			return err
		}
	}
	return nil
}

func writeSSOPrepareReceipt(backupDir string, source *ssoPrepareSource, final ssoPrepareProfile) error {
	receipt := struct {
		Engine       string            `json:"engine"`
		TargetSHA256 string            `json:"target_sha256"`
		Before       ssoPrepareProfile `json:"before"`
		After        ssoPrepareProfile `json:"after"`
		VerifiedAt   time.Time         `json:"verified_at"`
	}{Engine: source.engine, TargetSHA256: source.targetToken, Before: source.profile, After: final, VerifiedAt: time.Now().UTC()}
	data, err := json.MarshalIndent(receipt, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(backupDir, "receipt.json"), append(data, '\n'), 0o600)
}

func verifySSOPrepareHostState(cfg *config.Config, dir string) error {
	data := resolveDataDirForConfig(cfg)
	for name, source := range map[string]string{
		"config.yaml":         cfg.Source.FilePath,
		secrets.MasterKeyFile: filepath.Join(data, secrets.MasterKeyFile),
		"plugins":             filepath.Join(data, "plugins"),
	} {
		target := filepath.Join(dir, name)
		if name == "plugins" {
			_, srcErr := os.Lstat(source)
			_, dstErr := os.Lstat(target)
			if os.IsNotExist(srcErr) && os.IsNotExist(dstErr) {
				continue
			}
		}
		before, err := privateStateDigest(source)
		if err != nil {
			return err
		}
		after, err := privateStateDigest(target)
		if err != nil || before != after {
			return fmt.Errorf("recovery copy of %s did not match the source", name)
		}
	}
	return nil
}

func privateStateDigest(root string) (string, error) {
	if err := rejectSymlinkComponents(root); err != nil {
		return "", err
	}
	hash := sha256.New()
	err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		if info.IsDir() {
			_, _ = fmt.Fprintf(hash, "dir %q\n", rel)
			return nil
		}
		if !info.Mode().IsRegular() {
			return errors.New("recovery state contains a non-regular file")
		}
		f, err := os.Open(path)
		if err != nil {
			return err
		}
		_, _ = fmt.Fprintf(hash, "file %q %t %d\n", rel, info.Mode()&0111 != 0, info.Size())
		_, err = io.Copy(hash, f)
		return errors.Join(err, f.Close())
	})
	return hex.EncodeToString(hash.Sum(nil)), err
}
