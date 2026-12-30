//go:build windows

package probe

import (
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/kandev/kandev/internal/system/metrics"
)

type windowsResourceReader struct{ windowsProcessTableReader }

func platformResourceReader() resourceReader { return windowsResourceReader{} }

func (r windowsResourceReader) readCounters(entries map[int]processInfo, now time.Time) ([]metrics.ResourceProcessCounters, error) {
	result := make([]metrics.ResourceProcessCounters, 0, len(entries))
	for _, p := range entries {
		birth, err := r.StartTimeDatum(p.PID)
		if err != nil || birth != p.StartTimeDatum {
			continue
		}
		c := baseResourceCounters(p, p.Name, now)
		seconds := float64(p.cpuTicks) / 1e7
		c.CPUSeconds = &seconds
		c.ResidentBytes = &p.workingSet
		result = append(result, c)
	}
	return result, nil
}

func (windowsResourceReader) ReadCommandLine(pid int) ([]string, error) {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return nil, err
	}
	defer func() { _ = windows.CloseHandle(h) }()
	var size uint32
	err = windows.NtQueryInformationProcess(h, windows.ProcessCommandLineInformation, nil, 0, &size)
	if size < uint32(unsafe.Sizeof(windows.NTUnicodeString{})) || size > 128<<10 {
		return nil, err
	}
	buf := make([]byte, size)
	ptr := unsafe.Pointer(&buf[0])
	if err := windows.NtQueryInformationProcess(h, windows.ProcessCommandLineInformation, ptr, size, &size); err != nil {
		return nil, err
	}
	return windows.DecomposeCommandLine((*windows.NTUnicodeString)(ptr).String())
}

// Read only same-user candidates. Inaccessible or incompatible process
// layouts leave detached attribution unknown. Ancestry still works.
func (windowsResourceReader) HasProviderWorkloadID(pid int, ownerID string) (bool, error) {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_INFORMATION|windows.PROCESS_VM_READ, false, uint32(pid))
	if err != nil {
		return false, err
	}
	defer func() { _ = windows.CloseHandle(h) }()
	var token windows.Token
	if err := windows.OpenProcessToken(h, windows.TOKEN_QUERY, &token); err != nil {
		return false, err
	}
	defer func() { _ = token.Close() }()
	owner, err := token.GetTokenUser()
	if err != nil {
		return false, err
	}
	self, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil || !self.User.Sid.Equals(owner.User.Sid) {
		return false, errProcessEnvironmentUnavailable
	}
	var info windows.PROCESS_BASIC_INFORMATION
	var size uint32
	err = windows.NtQueryInformationProcess(h, windows.ProcessBasicInformation, unsafe.Pointer(&info), uint32(unsafe.Sizeof(info)), &size)
	if err != nil || info.PebBaseAddress == nil {
		return false, errProcessEnvironmentUnavailable
	}
	params := processWord(h, uintptr(unsafe.Pointer(info.PebBaseAddress))+unsafe.Offsetof(windows.PEB{}.ProcessParameters))
	if params == 0 {
		return false, errProcessEnvironmentUnavailable
	}
	address := processWord(h, params+unsafe.Offsetof(windows.RTL_USER_PROCESS_PARAMETERS{}.Environment))
	length := processWord(h, params+unsafe.Offsetof(windows.RTL_USER_PROCESS_PARAMETERS{}.EnvironmentSize))
	if address == 0 || length < 4 || length > 128<<10 || length%2 != 0 {
		return false, errProcessEnvironmentUnavailable
	}
	block := make([]uint16, length/2)
	var read uintptr
	err = windows.ReadProcessMemory(h, address, (*byte)(unsafe.Pointer(&block[0])), length, &read)
	if err != nil || read != length {
		return false, errProcessEnvironmentUnavailable
	}
	return matchesWindowsOwner(block, ownerID)
}

func processWord(h windows.Handle, address uintptr) uintptr {
	var word, read uintptr
	err := windows.ReadProcessMemory(h, address, (*byte)(unsafe.Pointer(&word)), unsafe.Sizeof(word), &read)
	if err != nil || read != unsafe.Sizeof(word) {
		return 0
	}
	return word
}

func matchesWindowsOwner(block []uint16, ownerID string) (bool, error) {
	start := 0
	for i, u := range block {
		if u != 0 {
			continue
		}
		if i == start {
			return false, nil
		}
		name, value, ok := strings.Cut(windows.UTF16ToString(block[start:i]), "=")
		if ok && strings.EqualFold(name, ProviderWorkloadEnvKey) {
			return ownerID != "" && value == ownerID, nil
		}
		start = i + 1
	}
	return false, errProcessEnvironmentUnavailable
}
