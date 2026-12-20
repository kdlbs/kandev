package docker

import (
	"testing"

	"github.com/moby/moby/api/types/mount"
)

func TestBuildDockerMountsDistinguishesVolumeAndBind(t *testing.T) {
	mounts := buildDockerMounts([]MountConfig{
		{Source: "state-volume", Target: "/state", Volume: true, NoCopy: true},
		{Source: "/host/workspace", Target: "/workspace"},
	})
	if len(mounts) != 2 {
		t.Fatalf("mounts = %d", len(mounts))
	}
	if mounts[0].Type != mount.TypeVolume || mounts[0].VolumeOptions == nil || !mounts[0].VolumeOptions.NoCopy {
		t.Fatalf("volume mount = %#v", mounts[0])
	}
	if mounts[1].Type != mount.TypeBind || mounts[1].VolumeOptions != nil {
		t.Fatalf("bind mount = %#v", mounts[1])
	}
}
