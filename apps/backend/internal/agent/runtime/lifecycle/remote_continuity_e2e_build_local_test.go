//go:build sprites_e2e || remote_continuity_e2e

package lifecycle

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
)

func TestRemoteContinuityGoBuildFixtureRunsMakeAndCompilerReadbackLocally(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("the remote continuity build fixture measures Linux process memory")
	}
	archive, err := remoteContinuityGoBuildFixtureArchive()
	if err != nil {
		t.Fatalf("build isolated Go fixture archive: %v", err)
	}
	fixtureDir := t.TempDir()
	if err := extractRemoteContinuityGoBuildFixture(archive, fixtureDir); err != nil {
		t.Fatalf("extract isolated Go fixture: %v", err)
	}
	command := exec.Command("make", "profile-readback")
	command.Dir = fixtureDir
	command.Env = remoteContinuityGoProfileEnvironment(os.Environ())
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("Make/Go profile readback: %v\n%s", err, output)
	}
	if !bytes.Contains(output, []byte("runtime-readback GOMEMLIMIT=4GiB GOMAXPROCS=2 GOGC=50")) {
		t.Fatalf("Make target output omitted runtime environment readback:\n%s", output)
	}
	compilerReadback, err := os.ReadFile(filepath.Join(fixtureDir, "compiler.env"))
	if err != nil {
		t.Fatalf("read Go compiler environment record: %v", err)
	}
	if err := verifyRemoteContinuityCompilerReadback(compilerReadback); err != nil {
		t.Fatalf("Go compiler environment readback: %v", err)
	}
	rss, hwm, err := readRemoteContinuityControllerMemory(os.Getpid())
	if err != nil {
		t.Fatalf("read backend controller process measurements: %v", err)
	}
	if rss == 0 || hwm < rss {
		t.Fatalf("backend controller RSS/HWM = %d/%d, want positive RSS and HWM >= RSS", rss, hwm)
	}
	t.Logf("local Go build fixture Make=pass compiler=4GiB/2/50 runtime=4GiB/2/50 controller_rss_bytes=%d controller_hwm_bytes=%d", rss, hwm)
}

func TestRemoteContinuityBuildSampleScriptKeepsUnreadablePSIUnknown(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("the remote continuity build sampler reads Linux cgroup files")
	}
	root := t.TempDir()
	for name, contents := range map[string]string{
		"memory.current": "123\n",
		"memory.peak":    "456\n",
		"memory.events":  "low 0\nhigh 0\nmax 0\noom 0\noom_kill 2\n",
	} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(contents), 0o600); err != nil {
			t.Fatalf("write fake cgroup sample %s: %v", name, err)
		}
	}
	unreadablePSI := filepath.Join(root, "pressure")
	if err := os.Mkdir(unreadablePSI, 0o700); err != nil {
		t.Fatalf("create unreadable PSI fixture: %v", err)
	}
	script := strings.NewReplacer(
		"/sys/fs/cgroup", filepath.ToSlash(root),
		"/proc/pressure/memory", filepath.ToSlash(unreadablePSI),
	).Replace(remoteContinuityBuildSampleScript)
	output, err := exec.Command("python3", "-c", script).CombinedOutput()
	if err != nil {
		t.Fatalf("run fake cgroup/PSI sample: %v\n%s", err, output)
	}
	sample, err := parseRemoteContinuityBuildSample(output)
	if err != nil {
		t.Fatalf("parse cgroup sample with unreadable PSI: %v", err)
	}
	if sample.MemoryCurrentBytes != 123 || sample.MemoryPeakBytes != 456 || sample.OOMKillCount != 2 || sample.MemoryPSISampled {
		t.Fatalf("cgroup sample with unreadable PSI = %+v, want required counters and unknown PSI", sample)
	}
}

func TestRemoteContinuityGoBuildProcessCleanupChecksStopAndReadback(t *testing.T) {
	var status atomic.Value
	status.Store("running")
	var stopCalls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/processes/build-1":
			if status.Load() == "missing" {
				http.NotFound(w, r)
				return
			}
			_, _ = fmt.Fprintf(w, `{"id":"build-1","status":%q}`, status.Load().(string))
		case "/api/v1/processes":
			if status.Load() == "running" {
				_, _ = io.WriteString(w, `[{"id":"build-1","session_id":"session-1","status":"running"}]`)
				return
			}
			_, _ = io.WriteString(w, `[]`)
		case "/api/v1/processes/stop":
			if stopCalls.Add(1) == 1 {
				status.Store("missing")
			}
			_, _ = io.WriteString(w, `{"success":true}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	host, portText, err := net.SplitHostPort(strings.TrimPrefix(server.URL, "http://"))
	if err != nil {
		t.Fatalf("parse fake agentctl endpoint: %v", err)
	}
	port, err := strconv.Atoi(portText)
	if err != nil {
		t.Fatalf("parse fake agentctl port: %v", err)
	}
	client := agentctl.NewClient(host, port, newTestLogger())
	defer client.Close()
	process := &agentctl.ProcessInfo{ID: "build-1", SessionID: "session-1"}
	if err := stopRemoteContinuityGoBuildProcess(t.Context(), client, process); err != nil {
		t.Fatalf("stop and verify owned build process: %v", err)
	}
	if stopCalls.Load() != 1 || status.Load() != "missing" {
		t.Fatalf("owned process cleanup stop calls=%d status=%q", stopCalls.Load(), status.Load())
	}
	status.Store("exited")
	if err := stopRemoteContinuityGoBuildProcess(t.Context(), client, process); err != nil || stopCalls.Load() != 1 {
		t.Fatalf("completed process cleanup err=%v stop calls=%d", err, stopCalls.Load())
	}
	status.Store("running")
	if err := stopRemoteContinuityGoBuildProcess(t.Context(), client, process); err == nil || !strings.Contains(err.Error(), "remained active") {
		t.Fatalf("unconfirmed process stop error = %v", err)
	}
}

func extractRemoteContinuityGoBuildFixture(data []byte, root string) error {
	reader, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return err
	}
	defer func() { _ = reader.Close() }()
	archive := tar.NewReader(reader)
	for {
		header, err := archive.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		if !filepath.IsLocal(header.Name) || header.Typeflag != tar.TypeReg {
			return fmt.Errorf("fixture archive contains an unsafe entry")
		}
		target := filepath.Join(root, header.Name)
		if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
			return err
		}
		contents, err := io.ReadAll(archive)
		if err != nil {
			return err
		}
		if err := os.WriteFile(target, contents, os.FileMode(header.Mode)); err != nil {
			return err
		}
	}
}

func remoteContinuityGoProfileEnvironment(parent []string) []string {
	const (
		memoryLimit = "GOMEMLIMIT=4GiB"
		procs       = "GOMAXPROCS=2"
		gcPercent   = "GOGC=50"
	)
	environment := make([]string, 0, len(parent)+3)
	for _, entry := range parent {
		key, _, _ := strings.Cut(entry, "=")
		if key != "GOMEMLIMIT" && key != "GOMAXPROCS" && key != "GOGC" {
			environment = append(environment, entry)
		}
	}
	return append(environment, memoryLimit, procs, gcPercent)
}
