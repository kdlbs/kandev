package backendapp

import "path/filepath"

func ssoUpgradeTestOverlayReplacements(
	sourceDir, packageDir string, testFiles []string, editorOverlaySource string,
) map[string]string {
	sourcePackageDir := filepath.Join(sourceDir, "apps/backend/internal/backendapp")
	replacements := make(map[string]string, len(testFiles)+1)
	for _, name := range testFiles {
		replacements[filepath.Join(sourcePackageDir, name)] = filepath.Join(packageDir, name)
	}
	replacements[filepath.Join(sourceDir, "apps/backend/internal/editors/store/sqlite.go")] = editorOverlaySource
	return replacements
}
