package agents

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestOmpNativeRuntimeVersionProbe(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell fixture is not available on Windows")
	}
	dir := t.TempDir()
	binary := filepath.Join(dir, "omp")
	require.NoError(t, os.WriteFile(binary, []byte("#!/bin/sh\nprintf 'omp/19.4.7\\n'\n"), 0o700))
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))

	version, err := NewOmpACP().ProbeNativeRuntimeVersion(context.Background())
	require.NoError(t, err)
	require.Equal(t, "19.4.7", version)
}

func TestOmpNativeRuntimeVersionProbeRejectsMalformedOutput(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell fixture is not available on Windows")
	}
	dir := t.TempDir()
	binary := filepath.Join(dir, "omp")
	require.NoError(t, os.WriteFile(binary, []byte("#!/bin/sh\nprintf 'not-a-version\\n'\n"), 0o700))
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))

	_, err := NewOmpACP().ProbeNativeRuntimeVersion(context.Background())
	require.Error(t, err)
}

func TestOmpNativeRuntimeVersionProbeStripsCredentials(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell fixture is not available on Windows")
	}
	dir := t.TempDir()
	binary := filepath.Join(dir, "omp")
	require.NoError(t, os.WriteFile(binary, []byte("#!/bin/sh\nif [ -n \"$OPENAI_API_KEY\" ]; then printf 'credential-visible\\n'; else printf 'omp/19.4.7\\n'; fi\n"), 0o700))
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("OPENAI_API_KEY", "sk-qualification-leak")

	version, err := NewOmpACP().ProbeNativeRuntimeVersion(context.Background())
	require.NoError(t, err)
	require.Equal(t, "19.4.7", version)
}

func TestOmpNativeRuntimeVersionProbeRejectsPrerelease(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell fixture is not available on Windows")
	}
	dir := t.TempDir()
	binary := filepath.Join(dir, "omp")
	require.NoError(t, os.WriteFile(binary, []byte("#!/bin/sh\nprintf 'omp/19.4.7-beta.1\\n'\n"), 0o700))
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))

	_, err := NewOmpACP().ProbeNativeRuntimeVersion(context.Background())
	require.Error(t, err)
	require.Contains(t, err.Error(), "not a stable semver")
}
