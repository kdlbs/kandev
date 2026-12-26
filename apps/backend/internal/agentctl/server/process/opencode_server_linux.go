package process

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/kandev/kandev/internal/agent/agents"
	"github.com/kandev/kandev/internal/common/processidentity"
	"go.uber.org/zap"
	"golang.org/x/sys/unix"
)

// Only the stop path under m.mu touches the handles. Other paths check
// whether any cleanup is outstanding through the atomic pointer.
type openCodeServer struct {
	identity processidentity.Identity
	pidfd    int
}

// OpenCode starts its private server with setsid. Capture the relationship
// before closing stdin, while the managed launcher can still prove ownership.
func (m *Manager) captureOpenCodeServers() {
	if m.cfg == nil || m.cfg.AgentType != agents.OpenCodeACPAgentID || m.openCodeServers.Load() != nil {
		return
	}
	parent := m.liveAgentProcessIdentity()
	if parent == nil || parent.PID != m.agentPID() || len(m.cmd.Args) < 2 || m.cmd.Args[1] != "acp" {
		return
	}
	generation := m.ProcessGeneration()
	root := fmt.Sprintf("/proc/%d", parent.PID)
	exe, err := os.Stat(root + "/exe")
	if err != nil {
		m.logServerInspectionError(err)
		return
	}
	servers := m.findOpenCodeServers(root, exe)
	if len(servers) == 0 {
		return
	}
	if !sameAgentProcessIdentity(parent, m.liveAgentProcessIdentity()) || generation != m.ProcessGeneration() {
		for _, server := range servers {
			server.close()
		}
		return
	}
	m.openCodeServers.Store(&servers)
}

func (m *Manager) findOpenCodeServers(root string, exe os.FileInfo) []openCodeServer {
	// Linux reports children per thread, including those spawned by workers.
	threads, err := os.ReadDir(root + "/task")
	if err != nil {
		m.logServerInspectionError(err)
		return nil
	}
	var servers []openCodeServer
	for _, thread := range threads {
		path := filepath.Join(root, "task", thread.Name(), "children")
		data, err := os.ReadFile(path)
		if err != nil {
			m.logServerInspectionError(err)
			continue
		}
		for _, child := range strings.Fields(string(data)) {
			server, ok, err := pinOpenCodeServer(path, child, exe)
			if err != nil {
				m.logServerInspectionError(err)
			}
			if ok {
				servers = append(servers, server)
			}
		}
	}
	return servers
}

func (m *Manager) logServerInspectionError(err error) {
	if !errors.Is(err, os.ErrNotExist) && !errors.Is(err, unix.ESRCH) {
		m.logger.Warn("could not verify OpenCode server for cleanup", zap.Error(err))
	}
}

func pinOpenCodeServer(childrenPath, child string, launcher os.FileInfo) (openCodeServer, bool, error) {
	pid, err := strconv.Atoi(child)
	if err != nil || pid <= 1 {
		return openCodeServer{}, false, err
	}
	fd, openErr := unix.PidfdOpen(pid, 0)
	if errors.Is(openErr, unix.ESRCH) {
		return openCodeServer{}, false, nil
	}
	if openErr != nil {
		fd = -1
	}
	server := openCodeServer{pidfd: fd}
	matched, err := server.verify(pid, launcher, childrenPath)
	if !matched || err != nil {
		server.close()
		return openCodeServer{}, false, err
	}
	// Retain the verified birth identity even if the handle is temporarily unavailable.
	return server, true, openErr
}

func (s *openCodeServer) verify(pid int, launcher os.FileInfo, childrenPath string) (bool, error) {
	id, err := processidentity.Capture(pid)
	if err != nil || id.SessionID != pid || id.GroupID != pid {
		return false, err
	}
	root := fmt.Sprintf("/proc/%d", pid)
	exe, err := os.Stat(root + "/exe")
	if err != nil || !os.SameFile(launcher, exe) {
		return false, err
	}
	cmdline, err := os.ReadFile(root + "/cmdline")
	args := strings.Split(string(cmdline), "\x00")
	if err != nil || !slices.Equal(args[1:], []string{"serve", "--stdio", "--port", "0", ""}) {
		return false, err
	}
	// Recheck parentage after opening the handle. A PID from the initial
	// enumeration may already have been reused.
	children, err := os.ReadFile(childrenPath)
	if err != nil || !slices.Contains(strings.Fields(string(children)), strconv.Itoa(pid)) {
		return false, err
	}
	state, err := processidentity.Inspect(id)
	s.identity = id
	return state == processidentity.StateAlive, err
}

func (s openCodeServer) close() {
	if s.pidfd >= 0 {
		_ = unix.Close(s.pidfd)
	}
}

func (m *Manager) reapOpenCodeServers(ctx context.Context) error {
	servers := m.openCodeServers.Load()
	if servers == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, processGroupTerminateGrace)
	defer cancel()
	var pending []openCodeServer
	var failures []error
	for _, server := range *servers {
		if err := server.stop(ctx); err != nil {
			pending = append(pending, server)
			failures = append(failures, fmt.Errorf("OpenCode server %d cleanup pending: %w", server.identity.PID, err))
		} else {
			server.close()
		}
	}
	if len(pending) == 0 {
		m.openCodeServers.Store(nil)
	} else {
		m.openCodeServers.Store(&pending)
	}
	return errors.Join(failures...)
}

func (s *openCodeServer) stop(ctx context.Context) error {
	if s.pidfd < 0 {
		if err := s.repin(ctx); err != nil || s.pidfd < 0 {
			return err
		}
	}
	exited, err := s.exited(0)
	if err != nil || exited {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := unix.PidfdSendSignal(s.pidfd, unix.SIGKILL, nil, 0); err != nil && !errors.Is(err, unix.ESRCH) {
		return err
	}
	for ctx.Err() == nil {
		// Poll briefly so cancellation can interrupt the shared exit wait.
		exited, err := s.exited(20)
		if err != nil || exited {
			return err
		}
	}
	return ctx.Err()
}

// repin never infers parentage from an orphan. Only a previously verified
// server can get here. Inspect its birth identity after opening the handle
// so PID reuse cannot redirect the signal to the new occupant.
func (s *openCodeServer) repin(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	fd, openErr := unix.PidfdOpen(s.identity.PID, 0)
	state, err := processidentity.Inspect(s.identity)
	if err == nil && state == processidentity.StateAlive && openErr == nil {
		s.pidfd = fd
		return nil
	}
	if openErr == nil {
		_ = unix.Close(fd)
	}
	if err == nil && (state == processidentity.StateExited || state == processidentity.StateReused) {
		return nil
	}
	return errors.Join(errors.New("cannot verify OpenCode server for pidfd retry"), openErr, err)
}

func (s openCodeServer) exited(timeoutMillis int) (bool, error) {
	fds := []unix.PollFd{{Fd: int32(s.pidfd), Events: unix.POLLIN}}
	_, err := unix.Poll(fds, timeoutMillis)
	if errors.Is(err, unix.EINTR) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if fds[0].Revents&(unix.POLLERR|unix.POLLNVAL) != 0 {
		return false, errors.New("invalid OpenCode server pidfd")
	}
	return fds[0].Revents&unix.POLLIN != 0, nil
}
