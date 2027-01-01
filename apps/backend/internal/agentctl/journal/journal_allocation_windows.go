//go:build windows

package journal

import "os"

func allocatedBytes(os.FileInfo) (int64, bool) { return 0, false }

func syncDirectory(string) error { return nil }
