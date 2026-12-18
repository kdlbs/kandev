package profile

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestBuiltinSelectionHashIgnoresOrderAndPreservesInput(t *testing.T) {
	ordered := []PackageID{PackageCore, PackageRichOutput, PackageDiagnostics}
	reversed := []PackageID{PackageDiagnostics, PackageCore, PackageRichOutput}
	require.Equal(t, "8e044de0316762a204a03a1e93575bf913369cebdf76a1218b46c769a86df274", BuiltinSelectionHash(ordered))
	require.Equal(t, BuiltinSelectionHash(ordered), BuiltinSelectionHash(reversed))
	require.Equal(t, []PackageID{PackageDiagnostics, PackageCore, PackageRichOutput}, reversed)
	require.NotEqual(t, BuiltinSelectionHash(ordered), BuiltinSelectionHash([]PackageID{PackageCore, PackageConfiguration}))
}
