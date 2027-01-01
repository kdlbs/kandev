// Package antigravityruntime resolves the Antigravity CLI and validates existing standalone bundles.
package antigravityruntime

import (
	"errors"
	"fmt"
)

// Bundle version and archive identity reviewed for this release.
const (
	Version = "1.4.5"

	windowsOS = "windows"
)

var (
	// ErrUnavailable means no complete managed or manual runtime exists.
	ErrUnavailable = errors.New("antigravity ACP runtime is not installed")
	// ErrUnsupportedPlatform means the host has no reviewed artifact.
	ErrUnsupportedPlatform = errors.New("antigravity ACP runtime is unsupported on this platform")
	// ErrInvalidManagedBundle means a managed destination exists but is incomplete
	// or inconsistent. It must fail visibly instead of falling back to PATH.
	ErrInvalidManagedBundle = errors.New("antigravity ACP managed bundle is invalid")
	// ErrInvalidHarnessOverride means ANTIGRAVITY_HARNESS_PATH does not name a
	// usable regular executable.
	ErrInvalidHarnessOverride = errors.New("ANTIGRAVITY_HARNESS_PATH is invalid")
)

// Artifact is one reviewed, immutable platform bundle.
type Artifact struct {
	Version      string
	OS           string
	Arch         string
	SHA256       string
	ServerName   string
	HarnessNames []string
}

// Artifacts returns the identities used to validate existing bundle manifests.
func Artifacts() []Artifact {
	return []Artifact{
		artifact("darwin", "arm64",
			"886fff7767d08994ca39eb02c3d01a7532c7325a94aa33aaf52d52068733284f"),
		artifact("darwin", "amd64",
			"b39f3573c03b9acb9df028853f647527f1f3133f32bd77e78b796e48a205114a"),
		artifact("linux", "amd64",
			"923923a0d7dc8073f66cc6f78647a3107e3a7ee2b7e1a24df8b3927b5188013b"),
		artifact("linux", "arm64",
			"7d64246633ae094f67e3bbcd2d679e89048f91346d5339313336e7483f40f056"),
		artifact(windowsOS, "amd64",
			"d24f4c73c9f96d4f44384e281c855a56c72d8eaa9c5b0fad7ccb1635c6b63f50"),
		artifact(windowsOS, "arm64",
			"ab0a9aac8349e08ef289be6d16da8f89e3abe60eba5158032ef78c4a1220261c"),
	}
}

func artifact(osName, arch, digest string) Artifact {
	server := "agy_acp_server.par"
	harness := "localharness_external"
	if osName == windowsOS {
		server = "agy_acp_server.exe"
		harness = "localharness_external.exe"
	}
	return Artifact{
		Version:      Version,
		OS:           osName,
		Arch:         arch,
		SHA256:       digest,
		ServerName:   server,
		HarnessNames: []string{harness},
	}
}

// ArtifactFor selects the reviewed artifact for a platform.
func ArtifactFor(goos, goarch string) (Artifact, error) {
	for _, item := range Artifacts() {
		if item.OS == goos && item.Arch == goarch {
			return item, nil
		}
	}
	return Artifact{}, fmt.Errorf("%w: %s/%s", ErrUnsupportedPlatform, goos, goarch)
}
