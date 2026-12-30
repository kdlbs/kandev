//go:build windows

package probe

import (
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

type windowsProcessTableReader struct{}

func platformProcessTableReader() processTableReader { return windowsProcessTableReader{} }

func currentProcessGroupID() (int, error) {
	return 0, errTurnProcessGroupInventoryUnavailable
}

func (windowsProcessTableReader) Resolution() time.Duration { return 100 * time.Nanosecond }

// One kernel snapshot keeps PID, parent, birth and counters consistent, even
// when a PID is recycled between enumeration and opening a process handle.
func (windowsProcessTableReader) ReadProcessTable() ([]processInfo, error) {
	var data []byte
	for size := uint32(512 << 10); ; {
		data = make([]byte, size)
		var needed uint32
		err := windows.NtQuerySystemInformation(windows.SystemProcessInformation, unsafe.Pointer(&data[0]), size, &needed)
		if err == windows.STATUS_INFO_LENGTH_MISMATCH {
			size = max(size*2, needed)
			continue
		}
		if err != nil {
			return nil, err
		}
		break
	}
	var table []processInfo
	for {
		p := (*windows.SYSTEM_PROCESS_INFORMATION)(unsafe.Pointer(&data[0]))
		if p.UniqueProcessID != 0 && p.CreateTime > 0 {
			created := windows.Filetime{LowDateTime: uint32(p.CreateTime), HighDateTime: uint32(p.CreateTime >> 32)}
			table = append(table, processInfo{
				PID: int(p.UniqueProcessID), PPID: int(p.InheritedFromUniqueProcessID),
				Name: p.ImageName.String(), StartTime: time.Unix(0, created.Nanoseconds()), StartTimeDatum: created.Nanoseconds(),
				cpuTicks: p.KernelTime + p.UserTime, workingSet: uint64(p.WorkingSetSize),
			})
		}
		if p.NextEntryOffset == 0 {
			break
		}
		data = data[p.NextEntryOffset:]
	}
	clearRecycledParents(table)
	return table, nil
}

func (windowsProcessTableReader) StartTimeDatum(pid int) (int64, error) {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return 0, err
	}
	defer func() { _ = windows.CloseHandle(h) }()
	var created, exit, kernel, user windows.Filetime
	if err := windows.GetProcessTimes(h, &created, &exit, &kernel, &user); err != nil {
		return 0, err
	}
	if exit != (windows.Filetime{}) {
		return 0, windows.ERROR_PROCESS_ABORTED
	}
	return created.Nanoseconds(), nil
}
