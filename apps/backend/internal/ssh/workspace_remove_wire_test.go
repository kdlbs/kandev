package ssh

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/sshconnections"
	"github.com/kandev/kandev/internal/sshtransport"
	"github.com/kandev/kandev/internal/task/models"
	cryptossh "golang.org/x/crypto/ssh"
)

type workspaceWireManagement struct {
	deniedManagedConnections
	client *cryptossh.Client
	stamp  string
}

func (m *workspaceWireManagement) OpenExecutorForManagementAt(_ context.Context, _ string, stamp string) (*cryptossh.Client, *sshtransport.SSHTarget, func(), error) {
	if stamp != m.stamp {
		return nil, nil, func() {}, sshconnections.ErrConflict
	}
	return m.client, &sshtransport.SSHTarget{Host: "fixture", Port: 22, User: "fixture", PinnedFingerprint: "fixture-key"}, func() {}, nil
}

type workspaceWireService struct {
	reason string
	check  func(context.Context)
}

func (*workspaceWireService) ListSSHWorkspaceProfiles(context.Context, string) ([]*models.ExecutorProfile, error) {
	return nil, nil
}
func (*workspaceWireService) AnnotateSSHWorkspaces(_ context.Context, _ models.SSHWorkspaceRemovalHost, report *models.SSHWorkspaceScan) error {
	for i := range report.Workspaces {
		report.Workspaces[i].State = "unknown"
	}
	return nil
}
func (s *workspaceWireService) CheckSSHWorkspaceRemoval(ctx context.Context, _ models.SSHWorkspaceRemovalHost, _ []models.SSHWorkspaceRoot, _ models.SSHWorkspace, ack bool) (string, error) {
	if s.check != nil {
		s.check(ctx)
	}
	if s.reason != "" {
		return s.reason, nil
	}
	if !ack {
		return "acknowledgement_required", nil
	}
	return "", nil
}

func newWorkspaceRemovalFixture(t *testing.T, beforeCommand ...func(string)) (*Handler, *workspaceWireService, *gin.Engine, string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("POSIX SSH fixture")
	}
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(base, "work root")
	directory := filepath.Join(root, "tasks", "clean workspace")
	if err = os.MkdirAll(filepath.Dir(directory), 0700); err != nil {
		t.Fatal(err)
	}
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = base
		cmd.Env = workspaceWireEnvironment(base)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	git("init", "--bare", filepath.Join(base, "origin"))
	git("clone", filepath.Join(base, "origin"), directory)
	git("-C", directory, "-c", "user.name=Fixture", "-c", "user.email=fixture@example.invalid", "commit", "--allow-empty", "-m", "fixture")
	git("-C", directory, "push", "-u", "origin", "HEAD")
	client := workspaceWireClient(t, base, beforeCommand...)
	service := &workspaceWireService{}
	config := boundSSHConfig()
	config["ssh_workdir_root"] = root
	config["ssh_shell"] = "bash"
	fetcher := &fakeReachabilityExecutorFetcher{executors: map[string]*models.Executor{"executor": sshExecutor("executor", models.ExecutorStatusActive, config)}}
	h := NewHandler(nil, fetcher, nil, nil, testHandlerLogger(), nil, nil)
	h.managedConnections = &workspaceWireManagement{client: client, stamp: "shared-route"}
	h.SetWorkspaceContext(t.Context())
	h.SetWorkspaceService(service)
	router := gin.New()
	router.Use(func(c *gin.Context) {
		authn.SetOnGin(c, authn.Identity{UserID: "admin", Role: authn.RoleAdmin})
		c.Next()
	})
	h.registerHTTP(router)
	return h, service, router, root
}

// @covers AC-EXECUTORS-SSH-WORKSPACES-002.4, AC-EXECUTORS-SSH-WORKSPACES-002.5, AC-EXECUTORS-SSH-WORKSPACES-002.8
func TestSSHWorkspaceRemovalWirePreservesThenRemovesCheckout(t *testing.T) {
	h, service, router, root := newWorkspaceRemovalFixture(t)
	directory := filepath.Join(root, "tasks", "clean workspace")
	var err error
	request := workspaceRemoveRequest{ExpectedStamp: "shared-route", Root: root, Name: "clean workspace"}
	requestCtx, cancelBrowser := context.WithCancel(t.Context())
	defer cancelBrowser()
	expectedStatus := http.StatusOK
	remove := func() workspaceRemoveResult {
		t.Helper()
		data, _ := json.Marshal(request)
		response := httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/api/v1/ssh/executors/executor/workspaces/remove", strings.NewReader(string(data))).WithContext(requestCtx))
		var result workspaceRemoveResult
		if response.Code != expectedStatus {
			t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
		}
		if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		return result
	}
	if result := remove(); result.Removed || result.Reason != "acknowledgement_required" {
		t.Fatalf("unknown without acknowledgement: %+v", result)
	}
	if _, err = os.Stat(directory); err != nil {
		t.Fatal("refusal lost directory", err)
	}
	request.AcknowledgeUnknown = true
	unlock, acquired := lifecycle.TryLockSSHWorkspaceRemoval(directory)
	if !acquired {
		t.Fatal("fixture workspace lock already held")
	}
	unlock = sync.OnceFunc(unlock)
	t.Cleanup(unlock)
	expectedStatus = http.StatusConflict
	busyResult := remove()
	unlock()
	if busyResult.Removed {
		t.Fatal("busy workspace was removed")
	}
	if _, err = os.Stat(directory); err != nil {
		t.Fatal("busy request lost directory", err)
	}
	expectedStatus = http.StatusOK
	service.reason = "active_task"
	if result := remove(); result.Removed || result.Reason != "active_task" {
		t.Fatalf("active borrower: %+v", result)
	}
	service.reason = ""
	ownerCtx, shutdown := context.WithCancel(t.Context())
	defer shutdown()
	h.SetWorkspaceContext(ownerCtx)
	service.check = func(ctx context.Context) { shutdown(); <-ctx.Done() }
	expectedStatus = http.StatusBadGateway
	if result := remove(); result.Removed {
		t.Fatal("shutdown reported removal")
	}
	if _, err = os.Stat(directory); err != nil {
		t.Fatal("shutdown lost directory", err)
	}
	h.SetWorkspaceContext(t.Context())
	expectedStatus = http.StatusOK
	service.check = func(ctx context.Context) {
		cancelBrowser()
		if ctx.Err() != nil {
			t.Fatal("browser cancellation cancelled removal")
		}
	}
	if result := remove(); !result.Removed {
		t.Fatalf("safe checkout: %+v", result)
	}
	if _, err = os.Stat(directory); !os.IsNotExist(err) {
		t.Fatalf("removed directory still present: %v", err)
	}
}

func workspaceWireEnvironment(home string) []string {
	env := []string{"HOME=" + home, "PATH=" + os.Getenv("PATH"), "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=" + os.DevNull, "LANG=C"}
	return env
}

func workspaceWireClient(t *testing.T, home string, beforeCommand ...func(string)) *cryptossh.Client {
	t.Helper()
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := cryptossh.NewSignerFromKey(key)
	if err != nil {
		t.Fatal(err)
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	var workers sync.WaitGroup
	workers.Add(1)
	config := &cryptossh.ServerConfig{NoClientAuth: true}
	config.AddHostKey(signer)
	go func() {
		defer workers.Done()
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		server, channels, requests, err := cryptossh.NewServerConn(conn, config)
		if err != nil {
			_ = conn.Close()
			return
		}
		defer func() { _ = server.Close() }()
		workers.Add(1)
		go func() { defer workers.Done(); cryptossh.DiscardRequests(requests) }()
		for incoming := range channels {
			channel, requests, err := incoming.Accept()
			if err != nil {
				continue
			}
			workers.Add(1)
			go func() {
				defer workers.Done()
				defer func() { _ = channel.Close() }()
				for request := range requests {
					if request.Type != "exec" {
						_ = request.Reply(false, nil)
						continue
					}
					var wire struct{ Command string }
					if cryptossh.Unmarshal(request.Payload, &wire) != nil {
						_ = request.Reply(false, nil)
						return
					}
					_ = request.Reply(true, nil)
					for _, before := range beforeCommand {
						before(wire.Command)
					}
					workspaceWireCommand(home, channel, wire.Command)
					return
				}
			}()
		}
	}()
	client, err := cryptossh.Dial("tcp", listener.Addr().String(), &cryptossh.ClientConfig{User: "fixture", HostKeyCallback: cryptossh.FixedHostKey(signer.PublicKey()), Timeout: 5 * time.Second})
	if err != nil {
		_ = listener.Close()
		workers.Wait()
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close(); _ = listener.Close(); workers.Wait() })
	return client
}

func workspaceWireCommand(home string, channel cryptossh.Channel, command string) {
	status := uint32(0)
	if strings.Contains(command, "KANDEV_PROCESSES") {
		_, _ = io.WriteString(channel, "KANDEV_PROCESSES\n1 /sbin/init\nKANDEV_END\n")
	} else {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, "bash", "-c", command)
		cmd.Dir = home
		cmd.Env = workspaceWireEnvironment(home)
		cmd.Stdout = channel
		cmd.Stderr = channel.Stderr()
		if err := cmd.Run(); err != nil {
			status = 1
			_, _ = fmt.Fprint(channel.Stderr(), err)
		}
	}
	_, _ = channel.SendRequest("exit-status", false, cryptossh.Marshal(struct{ Status uint32 }{status}))
}
