package process

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/kandev/kandev/internal/profiles"
	systemmetrics "github.com/kandev/kandev/internal/system/metrics"
)

const e2eDiskCapacityFileEnv = "E2E_MOCK_AGENT_DISK_CAPACITY_FILE"

type e2eDiskCapacityFixture struct {
	TotalBytes     uint64 `json:"total_bytes"`
	AvailableBytes uint64 `json:"available_bytes"`
}

// e2eDiskCapacityReader replaces filesystem measurements only for e2e
// instances. The fixture is parsed as two capacity numbers and is never served.
func e2eDiskCapacityReader(agentEnv []string) func(context.Context, string) (systemmetrics.DiskCapacity, error) {
	if profiles.DetectEnvironment() != profiles.EnvE2E {
		return nil
	}
	fixturePath := ""
	for _, entry := range agentEnv {
		key, value, ok := strings.Cut(entry, "=")
		if ok && key == e2eDiskCapacityFileEnv {
			fixturePath = strings.TrimSpace(value)
		}
	}
	if fixturePath == "" {
		return nil
	}
	path, err := filepath.Abs(fixturePath)
	if err != nil {
		return nil
	}
	resolvedPath, err := filepath.EvalSymlinks(path)
	if err != nil {
		return nil
	}
	return func(context.Context, string) (systemmetrics.DiskCapacity, error) {
		contents, err := os.ReadFile(resolvedPath)
		if err != nil {
			return systemmetrics.DiskCapacity{}, err
		}
		var fixture e2eDiskCapacityFixture
		if err := json.Unmarshal(contents, &fixture); err != nil {
			return systemmetrics.DiskCapacity{}, err
		}
		if fixture.TotalBytes == 0 || fixture.AvailableBytes > fixture.TotalBytes {
			return systemmetrics.DiskCapacity{}, fmt.Errorf("invalid e2e disk capacity fixture")
		}
		used := fixture.TotalBytes - fixture.AvailableBytes
		return systemmetrics.DiskCapacity{
			TotalBytes: fixture.TotalBytes, AvailableBytes: fixture.AvailableBytes,
			UsedBytes: used, UsedPercent: float64(used) / float64(fixture.TotalBytes) * 100,
		}, nil
	}
}
