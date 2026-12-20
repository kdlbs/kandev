//go:build linux

package metrics

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRemoteMachineFacts(t *testing.T) {
	root := t.TempDir()
	procRoot := filepath.Join(root, "proc")
	cgroupRoot := filepath.Join(root, "cgroup")
	if err := os.MkdirAll(procRoot, 0o700); err != nil {
		t.Fatal(err)
	}
	procSelfRoot := filepath.Join(procRoot, "self")
	if err := os.MkdirAll(procSelfRoot, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(cgroupRoot, 0o700); err != nil {
		t.Fatal(err)
	}
	osRelease := filepath.Join(root, "os-release")
	write := func(path, value string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(value), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(procRoot, "cpuinfo"), "processor : 0\nmodel name : Example CPU 9000\ncpu family : 25\n\nprocessor : 1\n")
	write(filepath.Join(procSelfRoot, "status"), "Name:\tagentctl\nCpus_allowed_list:\t2-3,8\n")
	write(osRelease, "NAME=\"Example Linux\"\nVERSION_ID=\"42\"\n")
	write(filepath.Join(cgroupRoot, "cpu.max"), "150000 100000\n")

	facts := readLinuxMachineFacts(procRoot, cgroupRoot, osRelease)
	if facts == nil {
		t.Fatal("machine facts = nil")
	}
	if facts.ProcessorModel != "Example CPU 9000" || facts.CPUFamily != "Family 25" {
		t.Fatalf("CPU identity = (%q, %q), want model and family", facts.ProcessorModel, facts.CPUFamily)
	}
	if facts.Architecture == "" {
		t.Fatal("architecture is empty")
	}
	if facts.OperatingSystem != "Example Linux 42" {
		t.Fatalf("operating system = %q, want Example Linux 42", facts.OperatingSystem)
	}
	if facts.LogicalCPUCount != 3 {
		t.Fatalf("logical CPU count = %d, want 3", facts.LogicalCPUCount)
	}
	if facts.CPUQuotaEquivalents == nil || *facts.CPUQuotaEquivalents != 1.5 {
		t.Fatalf("CPU quota = %v, want 1.5", facts.CPUQuotaEquivalents)
	}
}

// @covers AC-PLATFORM-REMOTE-METRICS-001.3
func TestCollectorMachineFactsReadsProcSelfStatus(t *testing.T) {
	root := t.TempDir()
	procRoot := filepath.Join(root, "proc")
	cgroupRoot := filepath.Join(root, "cgroup")
	if err := os.MkdirAll(filepath.Join(procRoot, "self"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(cgroupRoot, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(procRoot, "self", "status"), []byte("Cpus_allowed_list:\t0-7\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cgroupRoot, "cpu.max"), []byte("150000 100000\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	collector := NewCollector()
	collector.procRoot = procRoot
	collector.cgroupRoot = cgroupRoot
	facts := collector.MachineFacts()
	if facts == nil || facts.LogicalCPUCount != 8 {
		t.Fatalf("logical CPU count = %+v, want 8 from /proc/self/status", facts)
	}
	if facts.CPUQuotaEquivalents == nil || *facts.CPUQuotaEquivalents != 1.5 {
		t.Fatalf("CPU quota = %v, want tighter 1.5 CPU quota", facts.CPUQuotaEquivalents)
	}
}

func TestRemoteMachineFactsPartialARM(t *testing.T) {
	root := t.TempDir()
	procRoot := filepath.Join(root, "proc")
	procSelfRoot := filepath.Join(procRoot, "self")
	cgroupRoot := filepath.Join(root, "cgroup")
	if err := os.MkdirAll(procSelfRoot, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(cgroupRoot, 0o700); err != nil {
		t.Fatal(err)
	}
	osRelease := filepath.Join(root, "os-release")
	if err := os.WriteFile(filepath.Join(procRoot, "cpuinfo"), []byte("processor : 0\nHardware : Example ARM board\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(procSelfRoot, "status"), []byte("Cpus_allowed_list:\t0-3\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(osRelease, []byte("PRETTY_NAME=\"Example OS 1.0\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	facts := readLinuxMachineFacts(procRoot, cgroupRoot, osRelease)
	if facts == nil || facts.ProcessorModel != "Example ARM board" || facts.CPUFamily != "" {
		t.Fatalf("partial ARM facts = %+v, want model with unknown family", facts)
	}
	if facts.LogicalCPUCount != 4 || facts.CPUQuotaEquivalents != nil {
		t.Fatalf("partial CPU facts = %+v, want four CPUs and no quota", facts)
	}
}

func TestRemoteMachineFactsUsesBoundedCPUInfoPrefix(t *testing.T) {
	root := t.TempDir()
	procRoot := filepath.Join(root, "proc")
	if err := os.MkdirAll(procRoot, 0o700); err != nil {
		t.Fatal(err)
	}
	osRelease := filepath.Join(root, "os-release")
	cpuInfo := "processor : 0\nmodel name : Example CPU 9000\ncpu family : 25\n\n" + strings.Repeat("x", maxCPUInfoBytes)
	if len(cpuInfo) <= maxCPUInfoBytes {
		t.Fatal("CPU info fixture must exceed the bounded prefix")
	}
	if err := os.WriteFile(filepath.Join(procRoot, "cpuinfo"), []byte(cpuInfo), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(osRelease, []byte("PRETTY_NAME=\"Example Linux\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	facts := readLinuxMachineFacts(procRoot, filepath.Join(root, "cgroup"), osRelease)
	if facts == nil || facts.ProcessorModel != "Example CPU 9000" || facts.CPUFamily != "Family 25" {
		t.Fatalf("oversized CPU info facts = %+v, want first processor identity", facts)
	}
}

func TestLinuxCapacitySamplesPreserveBytes(t *testing.T) {
	root := t.TempDir()
	procRoot := filepath.Join(root, "proc")
	cgroupRoot := filepath.Join(root, "cgroup")
	if err := os.MkdirAll(procRoot, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(cgroupRoot, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(procRoot, "meminfo"), []byte("MemTotal: 1000 kB\nMemAvailable: 250 kB\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	collector := NewCollector()
	collector.procRoot = procRoot
	collector.cgroupRoot = cgroupRoot
	used, total, err := collector.memoryCapacity()
	if err != nil || used != 750*1024 || total != 1000*1024 {
		t.Fatalf("memory capacity = (%d, %d, %v), want (768000, 1024000, nil)", used, total, err)
	}
	metric := capacityMetric(MetricMemoryPercent, "Memory", total, used)
	if metric.Value == nil || *metric.Value != 75 || metric.TotalBytes == nil || *metric.TotalBytes != total || metric.UsedBytes == nil || *metric.UsedBytes != used {
		t.Fatalf("memory metric = %+v, want exact capacity and percentage", metric)
	}
}

func TestMachineParsersRejectInvalidLimits(t *testing.T) {
	if got := parseAllowedCPUCount([]byte("Cpus_allowed_list:\t0-999999999999999\n")); got != 0 {
		t.Fatalf("oversized cpu list count = %d, want 0", got)
	}
	if got := parseCPUQuota([]byte("max 100000")); got != 0 {
		t.Fatalf("unlimited CPU quota = %v, want 0", got)
	}
	if got := parseCPUQuota([]byte("100000 0")); got != 0 {
		t.Fatalf("zero-period CPU quota = %v, want 0", got)
	}
}
