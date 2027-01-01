//go:build linux

package taskmemory

import (
	"context"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/godbus/dbus/v5"
)

const (
	systemdDestination = "org.freedesktop.systemd1"
	systemdObjectPath  = dbus.ObjectPath("/org/freedesktop/systemd1")
	systemdManager     = "org.freedesktop.systemd1.Manager"
	lingerDir          = "/var/lib/systemd/linger"
)

func platformEnv(slice string) poolEnv {
	uid := os.Getuid()
	socketPath := ""
	if runtimeDir := os.Getenv("XDG_RUNTIME_DIR"); runtimeDir != "" {
		socketPath = filepath.Join(runtimeDir, "systemd", "private")
	} else {
		socketPath = fmt.Sprintf("/run/user/%d/systemd/private", uid)
	}
	return poolEnv{
		slice:      slice,
		procRoot:   "/proc",
		cgroupRoot: "/sys/fs/cgroup",
		lingerDir:  lingerDir,
		username:   currentUsername(),
		uid:        uid,
		socketPath: socketPath,
		supported:  true,
		dial:       dialSystemd,
		ownerPID:   os.Getpid(),
	}
}

func writeOOMScoreAdj(pid, value int) {
	_ = os.WriteFile(fmt.Sprintf("/proc/%d/oom_score_adj", pid), []byte(strconv.Itoa(value)), 0o644)
}

type unitProperty struct {
	Name  string
	Value dbus.Variant
}

type auxiliaryUnit struct {
	Name       string
	Properties []unitProperty
}

type dbusUnitClient struct {
	conn   *dbus.Conn
	object dbus.BusObject
}

// dialSystemd uses the library's unix transport, which returns an error when the
// connection closes during a read. Its generic transport panics in that case.
// Canceling ctx closes the connection, so it bounds authentication too.
func dialSystemd(ctx context.Context, socketPath string) (unitClient, error) {
	address := "unix:path=" + dbus.EscapeBusAddressValue(socketPath)
	conn, err := dbus.Dial(address, dbus.WithContext(ctx))
	if err != nil {
		return nil, err
	}
	if err := conn.Auth([]dbus.Auth{dbus.AuthExternal(strconv.Itoa(os.Geteuid()))}); err != nil {
		_ = conn.Close()
		return nil, err
	}
	return &dbusUnitClient{
		conn:   conn,
		object: conn.Object(systemdDestination, systemdObjectPath),
	}, nil
}

func (c *dbusUnitClient) SetSliceLimits(ctx context.Context, slice string, limits Limits) error {
	properties := []unitProperty{
		{Name: "MemoryMax", Value: dbus.MakeVariant(limits.MemoryMax)},
		{Name: "MemorySwapMax", Value: dbus.MakeVariant(limits.MemorySwapMax)},
	}
	call := c.object.CallWithContext(ctx, systemdManager+".SetUnitProperties", 0, slice, true, properties)
	return call.Err
}

func (c *dbusUnitClient) StartScope(ctx context.Context, unit, slice string, pids []int) error {
	unitPIDs := make([]uint32, 0, len(pids))
	for _, pid := range pids {
		if pid > 0 && uint64(pid) <= math.MaxUint32 {
			unitPIDs = append(unitPIDs, uint32(pid))
		}
	}
	properties := []unitProperty{
		{Name: "PIDs", Value: dbus.MakeVariant(unitPIDs)},
		{Name: "Slice", Value: dbus.MakeVariant(slice)},
		{Name: "Delegate", Value: dbus.MakeVariant(true)},
		// A killed scope must not stay loaded and block a later one for a reused PID.
		{Name: "CollectMode", Value: dbus.MakeVariant("inactive-or-failed")},
	}
	call := c.object.CallWithContext(
		ctx,
		systemdManager+".StartTransientUnit",
		0,
		unit,
		"fail",
		properties,
		[]auxiliaryUnit{},
	)
	return call.Err
}

func (c *dbusUnitClient) StopUnit(ctx context.Context, unit string) error {
	call := c.object.CallWithContext(ctx, systemdManager+".StopUnit", 0, unit, "replace")
	return call.Err
}

func (c *dbusUnitClient) Close() error {
	return c.conn.Close()
}

func collectProcessTree(procRoot string, root int) ([]int, error) {
	entries, err := os.ReadDir(procRoot)
	if err != nil {
		return nil, fmt.Errorf("scan processes: %w", err)
	}
	children := make(map[int][]int)
	rootFound := false
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		pid, parseErr := strconv.Atoi(entry.Name())
		if parseErr != nil || pid <= 0 {
			continue
		}
		if pid == root {
			rootFound = true
		}
		parent, ok := processParentPID(procRoot, pid)
		if !ok {
			continue
		}
		children[parent] = append(children[parent], pid)
	}
	if !rootFound {
		return nil, fmt.Errorf("process %d not found", root)
	}
	for parent := range children {
		sort.Ints(children[parent])
	}
	ordered := []int{root}
	seen := map[int]bool{root: true}
	for index := 0; index < len(ordered); index++ {
		for _, child := range children[ordered[index]] {
			if seen[child] {
				continue
			}
			seen[child] = true
			ordered = append(ordered, child)
		}
	}
	return ordered, nil
}

func processParentPID(procRoot string, pid int) (int, bool) {
	data, err := os.ReadFile(filepath.Join(procRoot, strconv.Itoa(pid), "stat"))
	if err != nil {
		return 0, false
	}
	stat := string(data)
	commandEnd := strings.LastIndex(stat, ") ")
	if commandEnd < 0 {
		return 0, false
	}
	fields := strings.Fields(stat[commandEnd+2:])
	if len(fields) < 2 {
		return 0, false
	}
	parent, err := strconv.Atoi(fields[1])
	return parent, err == nil
}
