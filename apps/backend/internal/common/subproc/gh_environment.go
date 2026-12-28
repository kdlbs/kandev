package subproc

import (
	"os"
	"os/exec"
	"path"
	"runtime"
	"strconv"
	"strings"
)

const (
	ghSessionBusAddressEnv        = "DBUS_SESSION_BUS_ADDRESS"
	ghAutolaunchSessionBusAddress = "autolaunch:"
	ghSessionBusAssignmentPrefix  = ghSessionBusAddressEnv + "="
)

// suppliedSessionBusAddress is the address PreventSessionBusAutolaunch chose
// without an explicit setting. It is written once, before any child starts.
var suppliedSessionBusAddress string

// PreventSessionBusAutolaunch gives this process an explicit session bus address.
// Every child it starts inherits the address, so an agent's own D-Bus clients
// cannot launch a daemon that outlives them. Call it before starting children.
func PreventSessionBusAutolaunch() error {
	if runtime.GOOS != "linux" {
		return nil
	}
	current := os.Getenv(ghSessionBusAddressEnv)
	address := selectGHSessionBusAddress(os.Environ(), ghRuntimeDirectory())
	if address == current {
		return nil
	}
	if err := os.Setenv(ghSessionBusAddressEnv, address); err != nil {
		return err
	}
	suppliedSessionBusAddress = address
	return nil
}

// prepareGHCommand keeps managed GitHub CLI requests from launching a session bus.
func prepareGHCommand(cmd *exec.Cmd) {
	if cmd == nil || runtime.GOOS != "linux" {
		return
	}

	env := cmd.Environ()
	address := managedGHSessionBusAddress(env, ghRuntimeDirectory())
	cmd.Env = replaceEnvironmentAssignment(env, ghSessionBusAddressEnv+"="+address)
}

// managedGHSessionBusAddress repeats discovery when the inherited address is only
// this process's own default, so a bus that appears later is still found.
func managedGHSessionBusAddress(env []string, runtimeDir string) string {
	if address, ok := environmentValue(env, ghSessionBusAddressEnv); ok &&
		address != "" && address == suppliedSessionBusAddress {
		env = nil
	}
	return selectGHSessionBusAddress(env, runtimeDir)
}

func ghRuntimeDirectory() string {
	return path.Join("/run/user", strconv.Itoa(os.Getuid()))
}

func selectGHSessionBusAddress(env []string, runtimeDir string) string {
	if address, ok := environmentValue(env, ghSessionBusAddressEnv); ok &&
		address != "" && address != ghAutolaunchSessionBusAddress {
		return address
	}

	busPath := path.Join(runtimeDir, "bus")
	if _, err := os.Stat(busPath); !os.IsNotExist(err) {
		return "unix:path=" + busPath
	}

	legacyPath := path.Join(runtimeDir, "dbus-session")
	contents, err := os.ReadFile(legacyPath)
	if err == nil && strings.HasPrefix(string(contents), ghSessionBusAssignmentPrefix) {
		address := strings.TrimRight(strings.TrimPrefix(string(contents), ghSessionBusAssignmentPrefix), "\r\n")
		if strings.TrimSpace(address) != "" && address != ghAutolaunchSessionBusAddress {
			return address
		}
	}

	return "unix:path=" + busPath
}
