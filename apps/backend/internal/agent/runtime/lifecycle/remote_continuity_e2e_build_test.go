//go:build sprites_e2e || remote_continuity_e2e

package lifecycle

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	sprites "github.com/superfly/sprites-go"

	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	agentctltypes "github.com/kandev/kandev/internal/agentctl/types"
)

const remoteContinuityBuildProfileTest = `package buildfixture

import (
    "fmt"
    "os"
    "runtime"
    "runtime/debug"
    "testing"
)

func TestRuntimeGoProfileReadback(t *testing.T) {
    if got := os.Getenv("GOMEMLIMIT"); got != "4GiB" { t.Fatalf("GOMEMLIMIT=%q", got) }
    if got := runtime.GOMAXPROCS(0); got != 2 { t.Fatalf("GOMAXPROCS=%d", got) }
    if got := debug.SetMemoryLimit(-1); got != 4<<30 { t.Fatalf("runtime memory limit=%d", got) }
    if got := debug.SetGCPercent(-1); got != 50 { t.Fatalf("runtime GOGC=%d", got) }
    fmt.Printf("runtime-readback GOMEMLIMIT=4GiB GOMAXPROCS=2 GOGC=50\n")
}
`

const remoteContinuityBuildMakefile = `.PHONY: profile-readback
profile-readback:
	test "$(GOMEMLIMIT)" = "4GiB"
	test "$(GOMAXPROCS)" = "2"
	test "$(GOGC)" = "50"
	CONTINUITY_COMPILER_READBACK="$(CURDIR)/compiler.env" GOTOOLCHAIN=local GOWORK=off go test -trimpath -toolexec="$(CURDIR)/compiler-observer" -c -o profile.test .
	./profile.test -test.run '^TestRuntimeGoProfileReadback$$'
`

const remoteContinuityCompilerObserver = `#!/bin/sh
set -eu
tool=$1
shift
if test "${GOMEMLIMIT:-}" != "4GiB" || test "${GOMAXPROCS:-}" != "2" || test "${GOGC:-}" != "50"; then
  printf '%s\n' 'Go compiler did not inherit the selected profile' >&2
  exit 81
fi
case "$(basename "$tool")" in
  compile) printf '%s\t%s\t%s\t%s\n' "$(basename "$tool")" "$GOMEMLIMIT" "$GOMAXPROCS" "$GOGC" >> "$CONTINUITY_COMPILER_READBACK" ;;
esac
exec "$tool" "$@"
`

const remoteContinuityBuildSampleScript = `import json, os, sys

def read_int(path):
    with open(path, "r", encoding="ascii") as stream:
        return int(stream.read().strip())

def event_value(path, key):
    with open(path, "r", encoding="ascii") as stream:
        for line in stream:
            fields = line.split()
            if len(fields) == 2 and fields[0] == key:
                return int(fields[1])
    raise RuntimeError("memory.events omitted " + key)

current = read_int("/sys/fs/cgroup/memory.current")
peak = read_int("/sys/fs/cgroup/memory.peak")
oom_kill = event_value("/sys/fs/cgroup/memory.events", "oom_kill")
some_avg10 = None
try:
    with open("/proc/pressure/memory", "r", encoding="ascii") as stream:
        for line in stream:
            fields = line.split()
            if fields and fields[0] == "some":
                for field in fields[1:]:
                    if field.startswith("avg10="):
                        some_avg10 = float(field.split("=", 1)[1])
                        break
except OSError:
    pass
print(json.dumps({"memory_current_bytes": current, "memory_peak_bytes": peak,
                  "oom_kill_count": oom_kill, "memory_psi_some_avg10_percent": some_avg10,
                  "memory_psi_sampled": some_avg10 is not None}))
`

type remoteContinuityBuildSample struct {
	MemoryCurrentBytes uint64  `json:"memory_current_bytes"`
	MemoryPeakBytes    uint64  `json:"memory_peak_bytes"`
	OOMKillCount       uint64  `json:"oom_kill_count"`
	MemoryPSISomeAvg10 float64 `json:"memory_psi_some_avg10_percent"`
	MemoryPSISampled   bool    `json:"memory_psi_sampled"`
	ControllerRSSBytes uint64  `json:"controller_rss_bytes"`
	ControllerHWMBytes uint64  `json:"controller_high_water_bytes"`
}

type remoteContinuityGoBuildReport struct {
	Elapsed                  time.Duration `json:"elapsed"`
	SampleCount              int           `json:"sample_count"`
	StatusProbeCount         int           `json:"status_probe_count"`
	MemoryPSISampleCount     int           `json:"memory_psi_sample_count"`
	MemoryCurrentPeakBytes   uint64        `json:"memory_current_peak_bytes"`
	MemoryPeakBytes          uint64        `json:"memory_peak_bytes"`
	OOMKillDelta             uint64        `json:"oom_kill_delta"`
	MemoryPSISomeAvg10Max    float64       `json:"memory_psi_some_avg10_max_percent"`
	ControllerRSSPeakBytes   uint64        `json:"controller_rss_peak_bytes"`
	ControllerHighWaterBytes uint64        `json:"controller_high_water_bytes"`
	StatusLatencyMax         time.Duration `json:"status_latency_max"`
}

func parseRemoteContinuityBuildSample(data []byte) (remoteContinuityBuildSample, error) {
	var required struct {
		OOMKillCount *uint64 `json:"oom_kill_count"`
	}
	if err := json.Unmarshal(data, &required); err != nil {
		return remoteContinuityBuildSample{}, fmt.Errorf("decode Sprite build OOM sample: %w", err)
	}
	if required.OOMKillCount == nil {
		return remoteContinuityBuildSample{}, fmt.Errorf("Sprite cgroup OOM kill counter is unavailable")
	}
	var sample remoteContinuityBuildSample
	if err := json.Unmarshal(data, &sample); err != nil {
		return sample, fmt.Errorf("decode Sprite build memory sample: %w", err)
	}
	if sample.MemoryCurrentBytes == 0 || sample.MemoryPeakBytes == 0 {
		return sample, fmt.Errorf("Sprite cgroup memory sample is incomplete")
	}
	return sample, nil
}

func observeRemoteContinuityGoBuild(
	ctx context.Context,
	interval time.Duration,
	buildStarted <-chan struct{},
	runBuild func(context.Context) error,
	sampleHost func(context.Context) (remoteContinuityBuildSample, error),
	probeStatus func(context.Context) error,
	cleanup func(context.Context) error,
) (remoteContinuityGoBuildReport, error) {
	if ctx == nil || interval <= 0 || buildStarted == nil || runBuild == nil || sampleHost == nil || probeStatus == nil || cleanup == nil {
		return remoteContinuityGoBuildReport{}, fmt.Errorf("Go build observation prerequisites are incomplete")
	}
	runCtx, cancel := context.WithCancel(ctx)
	buildDone := make(chan error, 1)
	startedAt := time.Now()
	go func() { buildDone <- runBuild(runCtx) }()
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	var report remoteContinuityGoBuildReport
	var failures []error
	var baselineOOM, finalOOM uint64

	select {
	case <-buildStarted:
	case buildErr := <-buildDone:

		if buildErr != nil {
			failures = append(failures, fmt.Errorf("run Sprite Make/compiler fixture: %w", buildErr))
		}
		goto finished
	case <-runCtx.Done():
		failures = append(failures, runCtx.Err())
		goto stopBuild
	}
	for {
		measurement, err := sampleHost(runCtx)
		if err != nil {
			failures = append(failures, fmt.Errorf("sample Go build resource use: %w", err))
			cancel()
			break
		}
		if measurement.MemoryCurrentBytes == 0 || measurement.MemoryPeakBytes == 0 {
			failures = append(failures, fmt.Errorf("Sprite cgroup memory sample is incomplete"))
			cancel()
			break
		}
		if measurement.ControllerRSSBytes == 0 || measurement.ControllerHWMBytes < measurement.ControllerRSSBytes {
			failures = append(failures, fmt.Errorf("controller RSS/HWM sample is incomplete"))
			cancel()
			break
		}
		if report.SampleCount == 0 {
			baselineOOM = measurement.OOMKillCount
		}
		if measurement.OOMKillCount < finalOOM && report.SampleCount > 0 {
			failures = append(failures, fmt.Errorf("Sprite OOM kill counter decreased during the build window"))
			cancel()
			break
		}
		finalOOM = measurement.OOMKillCount
		report.SampleCount++
		report.MemoryCurrentPeakBytes = max(report.MemoryCurrentPeakBytes, measurement.MemoryCurrentBytes)
		report.MemoryPeakBytes = max(report.MemoryPeakBytes, measurement.MemoryPeakBytes)
		if measurement.MemoryPSISampled {
			report.MemoryPSISampleCount++
			report.MemoryPSISomeAvg10Max = max(report.MemoryPSISomeAvg10Max, measurement.MemoryPSISomeAvg10)
		}
		report.ControllerRSSPeakBytes = max(report.ControllerRSSPeakBytes, measurement.ControllerRSSBytes)
		report.ControllerHighWaterBytes = max(report.ControllerHighWaterBytes, measurement.ControllerHWMBytes)
		statusStarted := time.Now()
		if err := probeStatus(runCtx); err != nil {
			failures = append(failures, fmt.Errorf("probe session status during Go build: %w", err))
			cancel()
			break
		}
		report.StatusProbeCount++
		report.StatusLatencyMax = max(report.StatusLatencyMax, time.Since(statusStarted))
		select {
		case buildErr := <-buildDone:

			if buildErr != nil {
				failures = append(failures, fmt.Errorf("run Sprite Make/compiler fixture: %w", buildErr))
			}
			goto finished
		case <-runCtx.Done():
			failures = append(failures, runCtx.Err())
			goto stopBuild
		case <-ticker.C:
		}
	}
stopBuild:
	select {
	case buildErr := <-buildDone:

		if buildErr != nil && !errors.Is(buildErr, context.Canceled) {
			failures = append(failures, fmt.Errorf("run Sprite Make/compiler fixture: %w", buildErr))
		}
	case <-time.After(remoteContinuityRequestTimeout):
		failures = append(failures, fmt.Errorf("Sprite build process did not stop after observation cancellation"))
	}
finished:
	report.Elapsed = time.Since(startedAt)
	if report.SampleCount >= 1 && finalOOM >= baselineOOM {
		report.OOMKillDelta = finalOOM - baselineOOM
	}
	if report.SampleCount < 2 || report.StatusProbeCount < 2 {
		failures = append(failures, fmt.Errorf("Go build ended before two in-build resource and status samples were recorded"))
	}
	cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), remoteContinuityRequestTimeout)
	if err := cleanup(cleanupCtx); err != nil {
		failures = append(failures, fmt.Errorf("clean up Sprite Go build fixture: %w", err))
	}
	cleanupCancel()
	cancel()
	return report, errors.Join(failures...)
}

func remoteContinuityGoBuildFixtureArchive() ([]byte, error) {
	var compressed bytes.Buffer
	zipper := gzip.NewWriter(&compressed)
	archive := tar.NewWriter(zipper)
	files := []struct {
		name string
		data []byte
		mode int64
	}{
		{name: "go.mod", data: []byte("module continuity.test/buildfixture\n\ngo 1.24\n"), mode: 0o600},
		{name: "profile_test.go", data: []byte(remoteContinuityBuildProfileTest), mode: 0o600},
		{name: "Makefile", data: []byte(remoteContinuityBuildMakefile), mode: 0o600},
		{name: "compiler-observer", data: []byte(remoteContinuityCompilerObserver), mode: 0o700},
	}
	for _, file := range files {
		if err := archive.WriteHeader(&tar.Header{Name: file.name, Mode: file.mode, Size: int64(len(file.data)), Typeflag: tar.TypeReg, Format: tar.FormatUSTAR}); err != nil {
			return nil, err
		}
		if _, err := archive.Write(file.data); err != nil {
			return nil, err
		}
	}
	if err := archive.Close(); err != nil {
		return nil, err
	}
	if err := zipper.Close(); err != nil {
		return nil, err
	}
	return compressed.Bytes(), nil
}

func runRemoteContinuitySpritesGoBuildScenario(t *testing.T, cfg *remoteContinuityHarnessConfig, controller *remoteContinuityController, resources remoteContinuityFixtureResources) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Minute)
	defer cancel()
	backend, err := readSpriteBackend(ctx, cfg.SpritesToken, resources.SpriteName, defaultSpritesAPIBaseURL)
	require.NoError(t, err)
	require.Equal(t, spriteBackendV2, backend, "Go compiler measurement uses the fresh Sprite 2 scenario resource")
	client := sprites.New(cfg.SpritesToken, sprites.WithDisableControl())
	sprite := client.Sprite(resources.SpriteName)
	require.NoError(t, waitForRemoteContinuitySpritesOwnerMarker(ctx, cfg.SpritesToken, sprite, backend, resources.SpriteOwnerMarker))
	runtime := &SpritesExecutor{logger: newTestLogger(), agentctlPort: spritesAgentctlPort}
	executionID := controller.queryString(t, `SELECT agent_execution_id FROM executors_running WHERE session_id = ?`, resources.SessionID)
	require.NotEmpty(t, executionID)
	instanceInfo, err := runtime.getExistingInstanceInfo(ctx, cfg.SpritesToken, sprite, backend, executionID)
	require.NoError(t, err)
	requireGoBuildProfileValues(t, instanceInfo.Env, map[string]string{"GOMEMLIMIT": "4GiB", "GOMAXPROCS": "2", "GOGC": "50"})

	fixtureDir := path.Join(spritesWorkspacePath, ".kandev-go-profile-"+cfg.Prefix)
	archivePath := fixtureDir + ".tar.gz"
	fixtureBytes, err := remoteContinuityGoBuildFixtureArchive()
	require.NoError(t, err)
	if _, err := runtime.runSpriteCommandOutput(ctx, cfg.SpritesToken, sprite, backend, "test", "!", "-e", fixtureDir); err != nil {
		t.Fatalf("refusing to use an existing Sprite Go build directory: %v", err)
	}
	if _, err := readRemoteContinuitySpritesFile(ctx, cfg.SpritesToken, sprite, backend, spritesWorkspacePath, archivePath); err == nil {
		t.Fatalf("refusing to overwrite an existing Sprite Go build fixture path")
	} else if !isSpritesNotFound(err) {
		t.Fatalf("check Sprite Go build fixture path before upload: %v", err)
	}
	var proxy *SpritesProxySession
	var processClient *agentctl.Client
	var process *agentctl.ProcessInfo
	var processOutput string
	fixtureOwned := true
	cleanupComplete := false
	cleanup := func(cleanupCtx context.Context) error {
		if !fixtureOwned || cleanupComplete {
			return nil
		}
		marker, markerErr := readRemoteContinuitySpritesFile(cleanupCtx, cfg.SpritesToken, sprite, backend, "/tmp", remoteContinuitySpriteOwnerMarkerPath)
		if markerErr != nil || strings.TrimSpace(string(marker)) != resources.SpriteOwnerMarker {
			return fmt.Errorf("Sprite owner marker no longer matches the current run")
		}
		if err := stopRemoteContinuityGoBuildProcess(cleanupCtx, processClient, process); err != nil {
			return err
		}
		if _, removeErr := runtime.runSpriteCommandOutput(cleanupCtx, cfg.SpritesToken, sprite, backend, "rm", "-rf", "--", fixtureDir, archivePath); removeErr != nil {
			return removeErr
		}
		cleanupComplete = true
		return nil
	}
	t.Cleanup(func() {
		if processClient != nil {
			processClient.Close()
		}
		if proxy != nil {
			runtime.closeProxySession(proxy)
		}
	})
	t.Cleanup(func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), remoteContinuityRequestTimeout)
		defer cleanupCancel()
		if err := cleanup(cleanupCtx); err != nil {
			t.Errorf("clean up owned Sprite Go build fixture: %v", err)
		}
	})
	require.NoError(t, runtime.writeFileWithRetry(ctx, cfg.SpritesToken, sprite, backend, spritesWorkspacePath, archivePath, fixtureBytes, 0o600))
	_, err = runtime.runSpriteCommandOutput(ctx, cfg.SpritesToken, sprite, backend, "mkdir", "-m", "700", "--", fixtureDir)
	require.NoError(t, err)
	_, err = runtime.runSpriteCommandOutput(ctx, cfg.SpritesToken, sprite, backend, "tar", "-xzf", archivePath, "-C", fixtureDir)
	require.NoError(t, err)
	_, err = runtime.runSpriteCommandOutput(ctx, cfg.SpritesToken, sprite, backend, "rm", "-f", "--", archivePath)
	require.NoError(t, err)

	proxy, err = runtime.createPortForwardingSession(ctx, cfg.SpritesToken, sprite, backend, resources.SpriteName, instanceInfo.Port)
	require.NoError(t, err)
	processClient = agentctl.NewClient("127.0.0.1", proxy.localPort, newTestLogger(), agentctl.WithExecutionID(executionID))
	buildStarted := make(chan struct{})
	runBuild := func(buildCtx context.Context) error {
		started, startErr := processClient.StartProcess(buildCtx, agentctl.StartProcessRequest{
			SessionID:  resources.SessionID,
			Kind:       agentctltypes.ProcessKindCustom,
			Command:    "make profile-readback > build.log 2>&1 && mv build.log build.passed",
			WorkingDir: fixtureDir,
		})
		if startErr != nil {
			return startErr
		}
		process = started
		close(buildStarted)
		for {
			if buildCtx.Err() != nil {
				stopCtx, stopCancel := context.WithTimeout(context.Background(), remoteContinuityRequestTimeout)
				_ = processClient.StopProcess(stopCtx, process.ID)
				stopCancel()
				return buildCtx.Err()
			}
			active, statusErr := remoteContinuityGoBuildProcessActive(buildCtx, processClient, process)
			if statusErr != nil {
				return statusErr
			}
			if !active {
				// Agentctl reaps finished processes. Only a successful Make invocation publishes this file.
				output, err := readRemoteContinuitySpritesFile(buildCtx, cfg.SpritesToken, sprite, backend, spritesWorkspacePath, path.Join(fixtureDir, "build.passed"))
				if err != nil {
					return fmt.Errorf("Make did not publish its success log: %w", err)
				}
				processOutput = string(output)
				// The observer removes the fixture directory before it returns.
				data, readErr := readRemoteContinuitySpritesFile(buildCtx, cfg.SpritesToken, sprite, backend, spritesWorkspacePath, path.Join(fixtureDir, "compiler.env"))
				if readErr != nil {
					return fmt.Errorf("read compiler environment: %w", readErr)
				}
				return verifyRemoteContinuityCompilerReadback(data)
			}
			select {
			case <-buildCtx.Done():
			case <-time.After(300 * time.Millisecond):
			}
		}
	}
	measurement := func(sampleCtx context.Context) (remoteContinuityBuildSample, error) {
		out, sampleErr := runtime.runSpriteCommandOutput(sampleCtx, cfg.SpritesToken, sprite, backend, "python3", "-c", remoteContinuityBuildSampleScript)
		if sampleErr != nil {
			return remoteContinuityBuildSample{}, sampleErr
		}
		sample, parseErr := parseRemoteContinuityBuildSample(out)
		if parseErr != nil {
			return remoteContinuityBuildSample{}, parseErr
		}
		sample.ControllerRSSBytes, sample.ControllerHWMBytes, parseErr = readRemoteContinuityControllerMemory(controller.cmd.Process.Pid)
		return sample, parseErr
	}
	probeStatus := func(statusCtx context.Context) error {
		call, requestErr := controller.openWSRequest(statusCtx, "task.session.status", map[string]any{
			"task_id": resources.TaskID, "session_id": resources.SessionID,
		})
		if requestErr != nil {
			return requestErr
		}
		defer func() { _ = call.Close() }()
		payload, responseErr := call.ReadResponse(statusCtx)
		if responseErr != nil {
			return responseErr
		}
		var response map[string]any
		if json.Unmarshal(payload, &response) != nil || len(response) == 0 {
			return fmt.Errorf("task status response was empty or malformed")
		}
		return nil
	}
	report, err := observeRemoteContinuityGoBuild(ctx, 300*time.Millisecond, buildStarted, runBuild, measurement, probeStatus, cleanup)
	require.NoError(t, err)
	require.Contains(t, processOutput, "runtime-readback GOMEMLIMIT=4GiB GOMAXPROCS=2 GOGC=50")
	require.GreaterOrEqual(t, report.StatusProbeCount, 2)
	require.GreaterOrEqual(t, report.SampleCount, 2)
	encoded, err := json.Marshal(report)
	require.NoError(t, err)
	t.Logf("continuity Go build readback sprite=%s compiler=go-test-c Make=profile-readback go_profile=4GiB/2/50 measurements=%s", resources.SpriteName, encoded)
}

func stopRemoteContinuityGoBuildProcess(ctx context.Context, client *agentctl.Client, process *agentctl.ProcessInfo) error {
	if process == nil {
		return nil
	}
	if client == nil {
		return fmt.Errorf("owned Go build process has no control client")
	}
	active, err := remoteContinuityGoBuildProcessActive(ctx, client, process)
	if err != nil {
		return fmt.Errorf("verify owned Go build process before cleanup: %w", err)
	}
	if !active {
		return nil
	}
	if err := client.StopProcess(ctx, process.ID); err != nil {
		return fmt.Errorf("stop owned Go build process: %w", err)
	}
	active, err = remoteContinuityGoBuildProcessActive(ctx, client, process)
	if err != nil {
		return fmt.Errorf("verify stopped Go build process: %w", err)
	}
	if active {
		return fmt.Errorf("owned Go build process remained active after Stop")
	}
	return nil
}

func remoteContinuityGoBuildProcessActive(ctx context.Context, client *agentctl.Client, process *agentctl.ProcessInfo) (bool, error) {
	latest, err := client.GetProcess(ctx, process.ID, false)
	if err == nil {
		return latest.Status == agentctltypes.ProcessStatusRunning || latest.Status == agentctltypes.ProcessStatusStarting, nil
	}
	if process.SessionID == "" {
		return false, err
	}
	processes, listErr := client.ListProcesses(ctx, process.SessionID)
	if listErr != nil {
		return false, errors.Join(err, listErr)
	}
	for _, candidate := range processes {
		if candidate.ID == process.ID {
			return candidate.Status == agentctltypes.ProcessStatusRunning || candidate.Status == agentctltypes.ProcessStatusStarting, nil
		}
	}
	return false, nil
}

func verifyRemoteContinuityCompilerReadback(data []byte) error {
	for _, line := range bytes.Split(data, []byte("\n")) {
		fields := strings.Split(string(line), "\t")
		if len(fields) == 4 && fields[0] == "compile" && fields[1] == "4GiB" && fields[2] == "2" && fields[3] == "50" {
			return nil
		}
	}
	return fmt.Errorf("Go compiler readback did not contain the three selected profile values")
}

func readRemoteContinuityControllerMemory(pid int) (uint64, uint64, error) {
	if pid <= 0 {
		return 0, 0, fmt.Errorf("controller process identity is unavailable")
	}
	data, err := os.ReadFile(fmt.Sprintf("/proc/%d/status", pid))
	if err != nil {
		return 0, 0, err
	}
	var rss, highWater uint64
	for _, line := range strings.Split(string(data), "\n") {
		key, value, ok := strings.Cut(line, ":")
		if !ok || (key != "VmRSS" && key != "VmHWM") {
			continue
		}
		fields := strings.Fields(value)
		if len(fields) < 2 {
			continue
		}
		kib, parseErr := strconv.ParseUint(fields[0], 10, 64)
		if parseErr != nil {
			return 0, 0, parseErr
		}
		if key == "VmRSS" {
			rss = kib * 1024
		} else {
			highWater = kib * 1024
		}
	}
	if rss == 0 || highWater == 0 {
		return 0, 0, fmt.Errorf("controller RSS sample is incomplete")
	}
	return rss, highWater, nil
}
