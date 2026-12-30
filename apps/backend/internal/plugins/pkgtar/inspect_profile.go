package pkgtar

import (
	"io"

	"github.com/kandev/kandev/internal/plugins/manifest"
)

// Inspect classifies an archive under the supplied policy. Extraction still
// verifies the complete package before any files can be adopted.
func (p UIOnlyPolicy) Inspect(r io.Reader) (*manifest.Manifest, error) { return p.inspect(r) }
