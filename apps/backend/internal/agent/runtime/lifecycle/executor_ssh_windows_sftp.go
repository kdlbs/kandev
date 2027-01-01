package lifecycle

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	mrand "math/rand/v2"
	"os"
	"path"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
)

// sftpInstallWindowsFile installs data at a new versioned path on a Windows host.
// Windows can lock an executable image while it runs, so existing helper paths
// are immutable. A same-content target can only come from a concurrent uploader.
func sftpInstallWindowsFile(client *ssh.Client, remotePath string, data []byte) error {
	c, err := sftp.NewClient(client)
	if err != nil {
		return fmt.Errorf("sftp: new client: %w", err)
	}
	defer func() { _ = c.Close() }()

	target := toSFTPPath(remotePath)
	if err := sshMkdirAll(c, path.Dir(target)); err != nil {
		return fmt.Errorf("sftp: mkdir for %s: %w", target, err)
	}
	if info, err := c.Stat(target); err == nil {
		if info.Size() > 0 && info.Size() == int64(len(data)) && installedByConcurrentUploader(c, target, data) {
			return nil
		}
		if info.Size() > 0 {
			return fmt.Errorf("sftp: versioned target %s already exists with different data", target)
		}
		if err := c.Remove(target); err != nil {
			return fmt.Errorf("sftp: remove empty versioned target %s: %w", target, err)
		}
	} else if !isMissingSFTPPath(err) {
		return fmt.Errorf("sftp: stat %s: %w", target, err)
	}
	tmp := fmt.Sprintf("%s.tmp.%d.%d", target, os.Getpid(), mrand.Uint64())
	if err := writeSFTPFile(c, tmp, data); err != nil {
		_ = c.Remove(tmp)
		return err
	}
	if err := c.Rename(tmp, target); err != nil {
		if !installedByConcurrentUploader(c, target, data) {
			_ = c.Remove(tmp)
			return fmt.Errorf("sftp: rename %s -> %s: %w", tmp, target, err)
		}
		// The target already holds these bytes, so a concurrent upload of the
		// same helper installed them. Its copy stands; this temporary file is spare.
		_ = c.Remove(tmp)
	}
	// Antivirus software can quarantine a new executable as soon as it lands.
	if info, err := c.Stat(target); err != nil || info.Size() == 0 {
		return fmt.Errorf("sftp: %s is missing after upload", target)
	}
	return nil
}

// installedByConcurrentUploader reports whether target already holds data. It
// reads the target only after a rename has failed, so the common path never
// downloads the helper.
func installedByConcurrentUploader(c *sftp.Client, target string, data []byte) bool {
	f, err := c.Open(target)
	if err != nil {
		return false
	}
	defer func() { _ = f.Close() }()
	existing, err := io.ReadAll(f)
	return err == nil && bytes.Equal(existing, data)
}

func sftpWindowsFileExists(client *ssh.Client, remotePath string) (bool, error) {
	c, err := sftp.NewClient(client)
	if err != nil {
		return false, fmt.Errorf("sftp: new client: %w", err)
	}
	defer func() { _ = c.Close() }()

	info, err := c.Stat(toSFTPPath(remotePath))
	if isMissingSFTPPath(err) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("sftp: stat %s: %w", remotePath, err)
	}
	return info.Size() > 0, nil
}

func isMissingSFTPPath(err error) bool {
	if errors.Is(err, os.ErrNotExist) {
		return true
	}
	var statusErr *sftp.StatusError
	return errors.As(err, &statusErr) && statusErr.FxCode() == sftp.ErrSSHFxNoSuchFile
}

func writeSFTPFile(c *sftp.Client, remotePath string, data []byte) error {
	f, err := c.Create(remotePath)
	if err != nil {
		return fmt.Errorf("sftp: create %s: %w", remotePath, err)
	}
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		return fmt.Errorf("sftp: write %s: %w", remotePath, err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("sftp: close %s: %w", remotePath, err)
	}
	return nil
}
