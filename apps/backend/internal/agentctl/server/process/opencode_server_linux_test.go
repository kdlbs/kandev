package process

import (
	"context"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"strconv"
	"syscall"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/agent/agents"
	"github.com/kandev/kandev/internal/common/processidentity"
	"github.com/stretchr/testify/require"
)

const serverFixtureEnv = "KANDEV_TEST_OPENCODE_SERVER"

// Run the same executable with OpenCode's real argv before Go parses test flags.
func init() {
	mode := os.Getenv(serverFixtureEnv)
	if mode == "" || len(os.Args) < 2 {
		return
	}
	switch os.Args[1] {
	case "acp":
		if mode == "fallback" {
			// The replacement must not start while the preview server is alive.
			if data, err := os.ReadFile("preview.pid"); err == nil {
				pid, err := strconv.Atoi(string(data))
				if err != nil || processAlive(pid) {
					panic("preview server still alive at fallback")
				}
			}
			startDetachedHelper("0", false)
			os.Args = []string{os.Args[0], "-test.run=^TestACPPreviewProcessPeer$"}
			return
		}
		port := "0"
		if mode == "different" {
			port = "1234"
		}
		if mode == "mixed" {
			startDetachedHelper("1234", false)
		}
		startDetachedHelper(port, mode == "natural")
		_, _ = io.Copy(io.Discard, os.Stdin)
		os.Exit(0)
	case "serve":
		signal.Ignore(syscall.SIGTERM)
		conn, err := net.Dial("unix", "ready-"+os.Args[4]+".sock")
		if err != nil {
			panic(err)
		}
		_ = conn.SetDeadline(time.Now().Add(time.Minute))
		_, _ = fmt.Fprintln(conn, os.Getpid())
		_, _ = io.Copy(conn, conn)
		os.Exit(0)
	}
}

func startDetachedHelper(port string, natural bool) {
	cmd := exec.Command(os.Args[0], "serve", "--stdio", "--port", port)
	cmd.Stderr = os.Stderr
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if natural {
		cmd.SysProcAttr.Pdeathsig = syscall.SIGKILL
	}
	if err := cmd.Start(); err != nil {
		panic(err)
	}
}

type serverFixture struct {
	mgr   *Manager
	conn  net.Conn
	pid   int
	other net.Conn
}

func startServerFixture(t *testing.T, mode string) serverFixture {
	t.Helper()
	dir := t.TempDir()
	port := "0"
	if mode == "different" {
		port = "1234"
	}
	listener := listenServerFixture(t, dir, port)
	var other *net.UnixListener
	if mode == "mixed" {
		other = listenServerFixture(t, dir, "1234")
	}
	cfg := persistentRestartConfig(dir)
	cfg.AgentType = agents.OpenCodeACPAgentID
	if mode == "other" {
		cfg.AgentType = "other-acp"
	}
	cfg.AgentArgs = append(fixtureArgs(), "acp", "--print-logs")
	cfg.AgentEnv = append(os.Environ(), serverFixtureEnv+"="+mode)
	cfg.RequiresProcessKill = true
	if mode == "fallback" {
		cfg.PreferACPV2 = true
		cfg.AgentEnv = append(cfg.AgentEnv, "KANDEV_ACP_PREVIEW_PEER=v1 selection", "KANDEV_ACP_PREVIEW_TRANSITIONS=launches.txt")
	}
	mgr := newRestartManager(t, cfg)
	startRestartManager(t, mgr)
	f := acceptServerFixture(t, listener)
	f.mgr = mgr
	if mode == "fallback" {
		require.NoError(t, os.WriteFile(dir+"/preview.pid", []byte(strconv.Itoa(f.pid)), 0o600))
		generation := mgr.ProcessGeneration()
		_, next, err := mgr.InitializeAdapter(t.Context(), mgr.GetAdapter(), generation)
		require.NoError(t, err)
		require.Greater(t, next, generation)
		require.False(t, processAlive(f.pid))
		f = acceptServerFixture(t, listener)
		f.mgr = mgr
	}
	if other != nil {
		f.other = acceptServerFixture(t, other).conn
	}
	return f
}

func listenServerFixture(t *testing.T, dir, port string) *net.UnixListener {
	t.Helper()
	listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: dir + "/ready-" + port + ".sock", Net: "unix"})
	require.NoError(t, err)
	t.Cleanup(func() { _ = listener.Close() })
	return listener
}

func acceptServerFixture(t *testing.T, listener *net.UnixListener) serverFixture {
	t.Helper()
	require.NoError(t, listener.SetDeadline(time.Now().Add(10*time.Second)))
	conn, err := listener.Accept()
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })
	require.NoError(t, conn.SetDeadline(time.Now().Add(15*time.Second)))
	var pid int
	_, err = fmt.Fscanln(conn, &pid)
	require.NoError(t, err)
	require.True(t, processAlive(pid))
	return serverFixture{conn: conn, pid: pid}
}

// @covers AC-PLATFORM-AGENTCTL-INSTANCE-STOP-001.11
func TestOpenCodeServerStop(t *testing.T) {
	for _, mode := range []string{"stalled", "provider", "natural", "preview", "fallback"} {
		t.Run(mode, func(t *testing.T) {
			f := startServerFixture(t, mode)
			launcher := f.mgr.agentPID()
			stop := f.mgr.StopForTeardown
			if mode == "preview" {
				stop = f.mgr.retireACPPreviewProcess
			}
			var workspacePID int
			if mode == "provider" {
				terminal := startProviderTestTerminal(t, f.mgr, "workspace")
				workspacePID = terminal.Status().Pid
				require.Positive(t, workspacePID)
				stop = f.mgr.StopAgentProcess
			}
			require.NoError(t, stop(context.Background()))
			if workspacePID > 0 {
				require.True(t, processAlive(workspacePID), "workspace process stopped")
			}
			require.False(t, processAlive(launcher))
			require.False(t, processAlive(f.pid), "detached server %d survived successful stop", f.pid)
		})
	}
}

func (f serverFixture) assertResponsive(t *testing.T) {
	t.Helper()
	_, err := f.conn.Write([]byte("ping"))
	require.NoError(t, err)
	buf := make([]byte, 4)
	_, err = io.ReadFull(f.conn, buf)
	require.NoError(t, err)
	require.Equal(t, "ping", string(buf))
}

// @covers AC-PLATFORM-AGENTCTL-INSTANCE-STOP-001.12
func TestOpenCodeServerOwnership(t *testing.T) {
	control := startServerFixture(t, "stalled")
	t.Run("no pidfd", func(t *testing.T) {
		id, err := processidentity.Capture(control.pid)
		require.NoError(t, err)
		server := openCodeServer{identity: id, pidfd: -1}
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		require.ErrorIs(t, server.stop(ctx), context.Canceled)
		control.assertResponsive(t)
		server.identity.BirthToken += "0"
		require.NoError(t, server.stop(t.Context()))
		control.assertResponsive(t)
	})
	for _, mode := range []string{"mixed", "different", "other", "stale"} {
		t.Run(mode, func(t *testing.T) {
			f := startServerFixture(t, mode)
			if mode == "stale" {
				id := f.mgr.AgentProcessIdentity()
				require.NotNil(t, id)
				id.BirthToken += "0"
				f.mgr.agentProcessIdentity.Store(id)
			}
			require.NoError(t, f.mgr.StopAgentProcess(context.Background()))
			control.assertResponsive(t)
			if mode == "mixed" {
				serverFixture{conn: f.other}.assertResponsive(t)
				require.False(t, processAlive(f.pid))
			} else {
				f.assertResponsive(t)
			}
		})
	}
}

// @covers AC-PLATFORM-AGENTCTL-INSTANCE-STOP-001.12
func TestOpenCodeServerRetry(t *testing.T) {
	t.Run("replacement", func(t *testing.T) {
		f := startServerFixture(t, "stalled")
		source, err := f.mgr.ProviderReplacementSource()
		require.NoError(t, err)
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		require.ErrorIs(t, f.mgr.RetireProviderReplacement(ctx, source), context.Canceled)
		stale := source
		stale.ProcessGeneration++
		require.Error(t, f.mgr.RetireProviderReplacement(t.Context(), stale))
		f.assertResponsive(t)
		require.NoError(t, f.mgr.RetireProviderReplacement(t.Context(), source))
		require.False(t, processAlive(f.pid))
		require.True(t, f.mgr.ProviderTerminationConfirmed())
	})
	t.Run("reclaim", func(t *testing.T) {
		f := startServerFixture(t, "stalled")
		_, release, err := f.mgr.BeginAgentStream(t.Context())
		require.NoError(t, err)
		defer release()
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		require.ErrorIs(t, f.mgr.StopAgentProcess(ctx), context.Canceled)
		require.True(t, f.mgr.CloseAdmissionIfIdle())
	})

	f := startServerFixture(t, "stalled")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	require.ErrorIs(t, f.mgr.StopAgentProcess(ctx), context.Canceled)
	require.Nil(t, f.mgr.AgentProcessIdentity())
	f.assertResponsive(t)
	require.False(t, f.mgr.ProviderTerminationConfirmed())
	require.Error(t, f.mgr.closePreparedRuntimeOwnersAfterTeardown())
	require.ErrorContains(t, f.mgr.Start(context.Background()), "OpenCode server cleanup is pending")
	// Model a temporary failure to acquire the handle at capture time.
	servers := f.mgr.openCodeServers.Load()
	require.NotNil(t, servers)
	require.Len(t, *servers, 1)
	(*servers)[0].close()
	(*servers)[0].pidfd = -1
	require.NoError(t, f.mgr.StopAgentProcess(context.Background()))
	require.False(t, processAlive(f.pid))
	require.True(t, f.mgr.ProviderTerminationConfirmed())
	require.NoError(t, f.mgr.StopAgentProcess(context.Background()))
	require.NoError(t, f.mgr.closePreparedRuntimeOwnersAfterTeardown())
}
