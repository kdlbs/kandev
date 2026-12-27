package process

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
)

// OpenFileDownload opens a regular file for streaming, under the same path
// rules as GetFileContent and without its size limit. The caller closes the file.
func (wt *WorkspaceTracker) OpenFileDownload(reqPath string) (*os.File, fs.FileInfo, error) {
	var (
		file *os.File
		info fs.FileInfo
	)
	_, err := wt.withReadablePath(reqPath, func(path string) error {
		var openErr error
		file, info, openErr = openRegularFile(path)
		return openErr
	})
	return file, info, err
}

// openRegularFile checks the opened handle, so the file that is validated is the
// file that is served. The open flags keep a FIFO from blocking the open.
func openRegularFile(path string) (*os.File, fs.FileInfo, error) {
	// codeql[go/path-injection] path is validated by withReadablePath before it reaches this open.
	file, err := os.OpenFile(path, projectMCPReadFlags(), 0)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil, fmt.Errorf("%w: %w", ErrFileNotFound, err)
		}
		return nil, nil, fmt.Errorf("failed to open file: %w", err)
	}
	info, err := file.Stat()
	if err != nil {
		_ = file.Close()
		return nil, nil, fmt.Errorf("failed to stat file: %w", err)
	}
	if !info.Mode().IsRegular() {
		_ = file.Close()
		return nil, nil, fmt.Errorf("path is not a regular file")
	}
	return file, info, nil
}
