package probe

import (
	"errors"
	"path/filepath"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// ProbeProviderJob samples the exact job created before the provider was
// resumed. An incomplete list or an inaccessible member blocks retirement.
func ProbeProviderJob(handle uintptr, root int, start time.Time) (Result, error) {
	if handle == 0 || root <= 0 || start.IsZero() {
		return ResultUnknown, nil
	}
	var list struct {
		Assigned, Count uint32
		IDs             [4096]uintptr
	}
	err := windows.QueryInformationJobObject(windows.Handle(handle), windows.JobObjectBasicProcessIdList, uintptr(unsafe.Pointer(&list)), uint32(unsafe.Sizeof(list)), nil)
	if err != nil {
		return ResultUnknown, err
	}
	if list.Assigned != list.Count || int(list.Count) > len(list.IDs) {
		return ResultUnknown, errors.New("incomplete provider job")
	}
	members := make([]processInfo, 0, list.Count)
	for _, pid := range list.IDs[:list.Count] {
		p, err := providerJobMember(uint32(pid))
		if err != nil {
			return ResultUnknown, err
		}
		members = append(members, p)
	}
	return providerJobResult(members, root, start), nil
}

func providerJobMember(pid uint32) (processInfo, error) {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return processInfo{}, err
	}
	defer windows.CloseHandle(h)
	var created, exit, kernel, user windows.Filetime
	if err := windows.GetProcessTimes(h, &created, &exit, &kernel, &user); err != nil {
		return processInfo{}, err
	}
	buf := make([]uint16, 32768)
	size := uint32(len(buf))
	if err := windows.QueryFullProcessImageName(h, 0, &buf[0], &size); err != nil {
		return processInfo{}, err
	}
	return processInfo{PID: int(pid), StartTime: time.Unix(0, created.Nanoseconds()), Name: filepath.Base(windows.UTF16ToString(buf[:size]))}, nil
}
