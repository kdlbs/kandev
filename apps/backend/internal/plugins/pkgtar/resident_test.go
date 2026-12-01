package pkgtar

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestSSOResidentPackageReceipt(t *testing.T) {
	for _, invalid := range []string{"", "manifest.yaml", "ui/bundle.js", "server/plugin-" + hostPlatformKey, "checksums.txt", "extra.js"} {
		name := invalid
		if name == "" {
			name = "unchanged"
		}
		t.Run(name, func(t *testing.T) {
			archive := writeValidPackage(t, "1.2.3")
			result, err := Install(bytes.NewReader(archive), t.TempDir())
			require.NoError(t, err)
			digest := sha256.Sum256(archive)
			require.Equal(t, hex.EncodeToString(digest[:]), result.PackageSHA256)
			if invalid != "" {
				require.NoError(t, os.WriteFile(filepath.Join(result.InstallPath, invalid), []byte("changed"), 0o644))
			}
			verified, err := VerifyResident(result.InstallPath, result.ChecksumsSHA256)
			if invalid != "" {
				require.Error(t, err)
				require.Nil(t, verified)
				return
			}
			require.NoError(t, err)
			require.Equal(t, "kandev-plugin-hello", verified.ID)
			require.Equal(t, "1.2.3", verified.Version)
		})
	}
}
