//go:build windows

package lifecycle

import "os"

const exclusivePassthroughSupported = false

// passthroughFileIdentity is unavailable on Windows, where exclusive
// passthrough configuration is not offered.
func passthroughFileIdentity(os.FileInfo) string { return "" }
