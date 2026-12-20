//go:build linux

package metrics

import (
	"bufio"
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"golang.org/x/sys/unix"
)

const (
	maxCPUInfoBytes    = 64 * 1024
	maxOSReleaseBytes  = 16 * 1024
	maxProcStatusBytes = 64 * 1024
	maxVisibleCPUs     = 1 << 16
)

func (c *Collector) MachineFacts() *MachineFacts {
	c.machineOnce.Do(func() {
		c.machineFacts = readLinuxMachineFacts(c.procRoot, c.cgroupRoot, "/etc/os-release")
	})
	if c.machineFacts == nil {
		return nil
	}
	copy := *c.machineFacts
	if c.machineFacts.CPUQuotaEquivalents != nil {
		quota := *c.machineFacts.CPUQuotaEquivalents
		copy.CPUQuotaEquivalents = &quota
	}
	return &copy
}

func readLinuxMachineFacts(procRoot, cgroupRoot, osReleasePath string) *MachineFacts {
	facts := &MachineFacts{}
	var uts unix.Utsname
	if unix.Uname(&uts) == nil {
		facts.Architecture = cleanMachineText(string(bytes.TrimRight(uts.Machine[:], "\x00")))
	}
	if data, err := readBoundedPrefix(filepath.Join(procRoot, "cpuinfo"), maxCPUInfoBytes); err == nil {
		facts.ProcessorModel, facts.CPUFamily = parseCPUInfo(data)
	}
	if data, err := readBounded(filepath.Join(procRoot, "self", "status"), maxProcStatusBytes); err == nil {
		facts.LogicalCPUCount = parseAllowedCPUCount(data)
	}
	if data, err := readBounded(osReleasePath, maxOSReleaseBytes); err == nil {
		facts.OperatingSystem = parseOSRelease(data)
	}
	if facts.LogicalCPUCount > 0 {
		if data, err := readBounded(filepath.Join(cgroupRoot, "cpu.max"), 128); err == nil {
			if quota := parseCPUQuota(data); quota > 0 && quota < float64(facts.LogicalCPUCount) {
				facts.CPUQuotaEquivalents = &quota
			}
		}
	}
	if facts.ProcessorModel == "" && facts.CPUFamily == "" && facts.Architecture == "" &&
		facts.OperatingSystem == "" && facts.LogicalCPUCount == 0 && facts.CPUQuotaEquivalents == nil {
		return nil
	}
	return facts
}

func readBounded(path string, limit int64) ([]byte, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = file.Close() }()
	data, err := io.ReadAll(io.LimitReader(file, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, os.ErrInvalid
	}
	return data, nil
}

func readBoundedPrefix(path string, limit int64) ([]byte, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = file.Close() }()
	return io.ReadAll(io.LimitReader(file, limit))
}

func parseCPUInfo(data []byte) (model, family string) {
	scanner := bufio.NewScanner(bytes.NewReader(data))
	scanner.Buffer(make([]byte, 1024), maxCPUInfoBytes)
	for scanner.Scan() {
		key, value, ok := strings.Cut(scanner.Text(), ":")
		if !ok {
			continue
		}
		key = strings.ToLower(strings.TrimSpace(key))
		value = cleanMachineText(value)
		if model == "" && (key == "model name" || key == "hardware" || (key == "processor" && !isDecimal(value))) {
			model = value
		}
		if family == "" && key == "cpu family" && value != "" {
			family = "Family " + value
		}
	}
	return model, family
}

func parseAllowedCPUCount(data []byte) int {
	scanner := bufio.NewScanner(bytes.NewReader(data))
	for scanner.Scan() {
		key, value, ok := strings.Cut(scanner.Text(), ":")
		if !ok || strings.TrimSpace(key) != "Cpus_allowed_list" {
			continue
		}
		return countCPUList(strings.TrimSpace(value))
	}
	return 0
}

func countCPUList(value string) int {
	if value == "" || len(value) > 4096 {
		return 0
	}
	total := 0
	for _, item := range strings.Split(value, ",") {
		startText, endText, hasRange := strings.Cut(item, "-")
		start, err := strconv.Atoi(startText)
		if err != nil || start < 0 {
			return 0
		}
		end := start
		if hasRange {
			end, err = strconv.Atoi(endText)
			if err != nil || end < start {
				return 0
			}
		}
		total += end - start + 1
		if total > maxVisibleCPUs {
			return 0
		}
	}
	return total
}

func parseCPUQuota(data []byte) float64 {
	fields := strings.Fields(string(data))
	if len(fields) != 2 || fields[0] == cgroupMaxToken {
		return 0
	}
	quota, quotaErr := strconv.ParseUint(fields[0], 10, 64)
	period, periodErr := strconv.ParseUint(fields[1], 10, 64)
	if quotaErr != nil || periodErr != nil || quota == 0 || period == 0 {
		return 0
	}
	return float64(quota) / float64(period)
}

func isDecimal(value string) bool {
	if value == "" {
		return false
	}
	for _, char := range value {
		if char < '0' || char > '9' {
			return false
		}
	}
	return true
}

func parseOSRelease(data []byte) string {
	values := make(map[string]string, 3)
	scanner := bufio.NewScanner(bytes.NewReader(data))
	scanner.Buffer(make([]byte, 256), maxOSReleaseBytes)
	for scanner.Scan() {
		key, value, ok := strings.Cut(scanner.Text(), "=")
		if !ok {
			continue
		}
		switch key {
		case "PRETTY_NAME", "NAME", "VERSION_ID":
			values[key] = cleanMachineText(unquoteOSRelease(strings.TrimSpace(value)))
		}
	}
	if pretty := values["PRETTY_NAME"]; pretty != "" {
		return pretty
	}
	return cleanMachineText(strings.TrimSpace(values["NAME"] + " " + values["VERSION_ID"]))
}

func unquoteOSRelease(value string) string {
	if len(value) >= 2 && value[0] == '"' && value[len(value)-1] == '"' {
		if unquoted, err := strconv.Unquote(value); err == nil {
			return unquoted
		}
	}
	if len(value) >= 2 && value[0] == '\'' && value[len(value)-1] == '\'' {
		return value[1 : len(value)-1]
	}
	return value
}

func cleanMachineText(value string) string {
	value = strings.Join(strings.Fields(value), " ")
	if len(value) > 160 {
		value = value[:160]
	}
	return value
}
