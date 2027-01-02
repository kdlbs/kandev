package lifecycle

import (
	"os"
	"testing"
)

// Windows has no numeric file owner, and the Sprite guest is always Linux.
func requireOwnedByCurrentUser(*testing.T, os.FileInfo) {}
