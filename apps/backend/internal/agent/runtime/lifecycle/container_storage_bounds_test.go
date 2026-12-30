package lifecycle

import (
	"strings"
	"testing"
)

// @covers AC-EXECUTORS-STORAGE-001.4
// @covers AC-EXECUTORS-STORAGE-001.6
// @covers AC-EXECUTORS-STORAGE-001.9
func TestBuildDockerContainerConfigCarriesStorageBounds(t *testing.T) {
	if !persistentMetadataKeys[MetadataKeyDockerMemoryLimit] {
		t.Fatalf("%s is not in persistentMetadataKeys", MetadataKeyDockerMemoryLimit)
	}
	for _, executorType := range []string{"local_docker", "remote_docker"} {
		t.Run(executorType, func(t *testing.T) {
			cfg, err := buildDockerContainerConfig(&ExecutorCreateRequest{
				Metadata: map[string]interface{}{
					"docker_memory_limit":  " 10g ",
					"docker_tmp_size":      " 2g ",
					"docker_log_max_size":  " 100m ",
					"docker_log_max_files": " 3 ",
				},
			}, executorType)
			if err != nil {
				t.Fatalf("buildDockerContainerConfig() error = %v", err)
			}
			if cfg.DockerMemoryBytes != 10*1024*1024*1024 {
				t.Errorf("DockerMemoryBytes = %d, want %d", cfg.DockerMemoryBytes, int64(10*1024*1024*1024))
			}
			if cfg.DockerTmpSizeBytes != 2*1024*1024*1024 {
				t.Errorf("DockerTmpSizeBytes = %d, want %d", cfg.DockerTmpSizeBytes, 2*1024*1024*1024)
			}
			if cfg.DockerLogMaxSize != "100m" || cfg.DockerLogMaxFiles != "3" {
				t.Errorf("Docker log overrides = (%q, %q), want trimmed profile values", cfg.DockerLogMaxSize, cfg.DockerLogMaxFiles)
			}
		})
	}

	t.Run("blank values leave Docker defaults", func(t *testing.T) {
		cfg, err := buildDockerContainerConfig(&ExecutorCreateRequest{
			Metadata: map[string]interface{}{
				"docker_memory_limit":  "  ",
				"docker_tmp_size":      "  ",
				"docker_log_max_size":  "  ",
				"docker_log_max_files": "",
			},
		}, "local_docker")
		if err != nil {
			t.Fatalf("buildDockerContainerConfig() error = %v", err)
		}
		if cfg.DockerMemoryBytes != 0 || cfg.DockerTmpSizeBytes != 0 || cfg.DockerLogMaxSize != "" || cfg.DockerLogMaxFiles != "" {
			t.Fatalf("blank values produced storage overrides: %+v", cfg)
		}
	})
}

// @covers AC-EXECUTORS-STORAGE-001.7
// @covers AC-EXECUTORS-STORAGE-001.9
func TestBuildDockerContainerConfigRejectsInvalidSizes(t *testing.T) {
	for _, key := range []string{"docker_memory_limit", "docker_tmp_size"} {
		for _, executorType := range []string{"local_docker", "remote_docker"} {
			for _, size := range []string{"not-a-size", "0", "-1"} {
				t.Run(key+"/"+executorType+"/"+size, func(t *testing.T) {
					_, err := buildDockerContainerConfig(&ExecutorCreateRequest{
						Metadata: map[string]interface{}{key: size},
					}, executorType)
					if err == nil {
						t.Fatal("buildDockerContainerConfig() error = nil, want an invalid-size error")
					}
					if !strings.Contains(err.Error(), key) {
						t.Fatalf("error = %q, want it to identify %s", err, key)
					}
				})
			}
		}
	}
}

// @covers AC-EXECUTORS-STORAGE-001.6
func TestBuildContainerConfigCarriesStorageBounds(t *testing.T) {
	cm := newCMTest(t)
	got, err := cm.buildContainerConfig(ContainerConfig{
		AgentConfig:        newConfigStubAgent(),
		InstanceID:         "0123456789abcdef",
		TaskID:             "task-1",
		DockerTmpSizeBytes: 2 * 1024 * 1024 * 1024,
		DockerLogMaxSize:   "100m",
		DockerLogMaxFiles:  "3",
	})
	if err != nil {
		t.Fatalf("buildContainerConfig() error = %v", err)
	}
	if got.TmpfsSizeBytes != 2*1024*1024*1024 || got.LogMaxSize != "100m" || got.LogMaxFiles != "3" {
		t.Fatalf("Docker storage overrides = (%d, %q, %q), want configured values", got.TmpfsSizeBytes, got.LogMaxSize, got.LogMaxFiles)
	}
}

// @covers AC-EXECUTORS-STORAGE-001.4
// @covers AC-EXECUTORS-STORAGE-001.9
func TestBuildContainerConfigMemoryLimit(t *testing.T) {
	for _, tc := range []struct {
		name     string
		override int64
		want     int64
	}{
		{name: "profile limit replaces agent default", override: 10 * 1024 * 1024 * 1024, want: 10 * 1024 * 1024 * 1024},
		{name: "zero keeps agent default", override: 0, want: 256 * 1024 * 1024},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cm := newCMTest(t)
			got, err := cm.buildContainerConfig(ContainerConfig{
				AgentConfig:       newConfigStubAgent(),
				InstanceID:        "0123456789abcdef",
				TaskID:            "task-1",
				DockerMemoryBytes: tc.override,
			})
			if err != nil {
				t.Fatalf("buildContainerConfig() error = %v", err)
			}
			if got.Memory != tc.want {
				t.Fatalf("Memory = %d, want %d", got.Memory, tc.want)
			}
		})
	}
}
