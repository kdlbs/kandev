package docker

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/containerd/errdefs"
	"github.com/moby/moby/api/types/volume"
	"github.com/moby/moby/client"
)

// VolumeInfo is the subset of Docker volume metadata Kandev reads.
type VolumeInfo struct {
	Name       string            `json:"name"`
	Driver     string            `json:"driver"`
	Mountpoint string            `json:"mountpoint"`
	Labels     map[string]string `json:"labels,omitempty"`
	UsageBytes int64             `json:"usage_bytes"`
	RefCount   int64             `json:"ref_count"`
	CreatedAt  time.Time         `json:"created_at"`
}

// EnsureVolume creates a daemon-owned named volume or returns the existing
// one. Labels are verified on reuse so a foreign volume with the same name is
// never adopted as Kandev state.
func (c *Client) EnsureVolume(ctx context.Context, name string, labels map[string]string) (VolumeInfo, error) {
	if name == "" {
		return VolumeInfo{}, fmt.Errorf("docker volume name is required")
	}
	existing, found, err := c.InspectVolume(ctx, name)
	if err != nil {
		return VolumeInfo{}, err
	}
	if found {
		for key, value := range labels {
			if existing.Labels[key] != value {
				return VolumeInfo{}, fmt.Errorf("docker volume %s is not owned by this environment", name)
			}
		}
		return existing, nil
	}
	created, err := c.cli.VolumeCreate(ctx, client.VolumeCreateOptions{Name: name, Labels: labels})
	if err != nil {
		// A concurrent launch may have created the same environment volume.
		if concurrent, ok, inspectErr := c.InspectVolume(ctx, name); inspectErr == nil && ok {
			if !labelsMatch(concurrent.Labels, labels) {
				return VolumeInfo{}, fmt.Errorf("docker volume %s is not owned by this environment", name)
			}
			return concurrent, nil
		}
		return VolumeInfo{}, fmt.Errorf("create docker volume %s: %w", name, err)
	}
	return volumeInfoFromMoby(created.Volume), nil
}

// InspectVolume reports one daemon volume. A missing volume is not an error.
func (c *Client) InspectVolume(ctx context.Context, name string) (VolumeInfo, bool, error) {
	result, err := c.cli.VolumeInspect(ctx, name, client.VolumeInspectOptions{})
	if err != nil {
		if errdefs.IsNotFound(err) {
			return VolumeInfo{}, false, nil
		}
		return VolumeInfo{}, false, fmt.Errorf("inspect docker volume %s: %w", name, err)
	}
	return volumeInfoFromMoby(result.Volume), true, nil
}

// LocalDaemon reports whether this client talks to a daemon on the backend
// host, where the volume mountpoint is a local filesystem path.
func (c *Client) LocalDaemon() bool {
	host := strings.TrimSpace(c.config.Host)
	return host == "" || strings.HasPrefix(host, "unix://") || strings.HasPrefix(host, "npipe://")
}

// RemoveVolumeSubdir removes one direct child directory from a local daemon
// volume. Remote daemons return an error because their mountpoint is not a
// backend-host path; those sweeps belong to the authenticated agentctl
// reconciliation boundary instead.
func (c *Client) RemoveVolumeSubdir(
	ctx context.Context,
	volumeName, child string,
	requiredLabels ...map[string]string,
) error {
	if !c.LocalDaemon() {
		return fmt.Errorf("docker volume %s is on a remote daemon", volumeName)
	}
	if child == "" || filepath.Base(child) != child || strings.ContainsAny(child, `/\`) || child == "." || child == ".." {
		return fmt.Errorf("invalid volume child %q", child)
	}
	info, found, err := c.InspectVolume(ctx, volumeName)
	if err != nil {
		return err
	}
	if !found {
		return nil
	}
	for _, labels := range requiredLabels {
		if !labelsMatch(info.Labels, labels) {
			return fmt.Errorf("docker volume %s is not owned by this session", volumeName)
		}
	}
	target := filepath.Join(info.Mountpoint, child)
	if err := os.RemoveAll(target); err != nil {
		return fmt.Errorf("remove %s from volume %s: %w", child, volumeName, err)
	}
	return nil
}

// RemoveVolume removes a daemon volume. A missing volume is success.
func (c *Client) RemoveVolume(ctx context.Context, name string) error {
	if name == "" {
		return nil
	}
	_, err := c.cli.VolumeRemove(ctx, name, client.VolumeRemoveOptions{Force: false})
	if err != nil && !errdefs.IsNotFound(err) {
		return fmt.Errorf("remove docker volume %s: %w", name, err)
	}
	return nil
}

// ListVolumes lists volumes matching every label selector.
func (c *Client) ListVolumes(ctx context.Context, labels map[string]string) ([]VolumeInfo, error) {
	filters := make(client.Filters)
	for key, value := range labels {
		filters = filters.Add("label", key+"="+value)
	}
	result, err := c.cli.VolumeList(ctx, client.VolumeListOptions{Filters: filters})
	if err != nil {
		return nil, fmt.Errorf("list docker volumes: %w", err)
	}
	volumes := make([]VolumeInfo, 0, len(result.Items))
	for _, item := range result.Items {
		volumes = append(volumes, volumeInfoFromMoby(item))
	}
	sort.Slice(volumes, func(i, j int) bool { return volumes[i].Name < volumes[j].Name })
	return volumes, nil
}

// VolumeUsage reports Kandev-managed volume bytes per the daemon's disk usage
// account. Each volume appears once, whether or not a container references it.
func (c *Client) VolumeUsage(ctx context.Context, labels map[string]string) ([]VolumeInfo, error) {
	usage, err := c.storageClient().DiskUsage(ctx, client.DiskUsageOptions{
		Containers: true,
		Images:     false,
		BuildCache: false,
		Volumes:    true,
		Verbose:    true,
	})
	if err != nil {
		return nil, fmt.Errorf("read Docker volume usage: %w", err)
	}
	volumes := make([]VolumeInfo, 0, len(usage.Volumes.Items))
	for _, item := range usage.Volumes.Items {
		if !labelsMatch(item.Labels, labels) {
			continue
		}
		info := volumeInfoFromMoby(item)
		if item.UsageData != nil && item.UsageData.Size > 0 {
			info.UsageBytes = item.UsageData.Size
		}
		if item.UsageData != nil {
			info.RefCount = item.UsageData.RefCount
		}
		volumes = append(volumes, info)
	}
	sort.Slice(volumes, func(i, j int) bool { return volumes[i].Name < volumes[j].Name })
	return volumes, nil
}

func volumeInfoFromMoby(item volume.Volume) VolumeInfo {
	info := VolumeInfo{
		Name:       item.Name,
		Driver:     item.Driver,
		Mountpoint: item.Mountpoint,
		Labels:     item.Labels,
	}
	if created, err := time.Parse(time.RFC3339Nano, item.CreatedAt); err == nil {
		info.CreatedAt = created.UTC()
	}
	if item.UsageData != nil {
		info.UsageBytes = item.UsageData.Size
		info.RefCount = item.UsageData.RefCount
	}
	return info
}

func labelsMatch(candidate, required map[string]string) bool {
	for key, value := range required {
		if candidate[key] != value {
			return false
		}
	}
	return true
}
