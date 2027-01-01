package process

import (
	"os"
	"path/filepath"
)

func (m *Manager) terminalWorkingDirectory(requested string) string {
	m.rescanMu.Lock()
	defer m.rescanMu.Unlock()
	root := m.cfg.WorkDir
	if !filepath.IsAbs(requested) {
		return root
	}
	resolved, err := filepath.EvalSymlinks(requested)
	if err != nil {
		return root
	}
	info, err := os.Stat(resolved)
	if err != nil || !info.IsDir() {
		return root
	}
	roots := m.currentWorkspaceSourceRoots()
	if canonicalRoot, err := filepath.EvalSymlinks(root); err == nil {
		roots = append(roots, canonicalRoot)
	}
	if pathWithinSourceRoots(resolved, roots) {
		return resolved
	}
	return root
}
