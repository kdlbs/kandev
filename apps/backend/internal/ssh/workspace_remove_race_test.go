package ssh

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
)

// @covers AC-EXECUTORS-SSH-WORKSPACES-002.3, AC-EXECUTORS-SSH-WORKSPACES-002.9
func TestSSHWorkspaceRemovalHoldsLaunchLockThroughDelete(t *testing.T) {
	checking, deleting := make(chan struct{}), make(chan struct{})
	allowCheck, allowDelete := make(chan struct{}), make(chan struct{})
	releaseCheck, releaseDelete := sync.OnceFunc(func() { close(allowCheck) }), sync.OnceFunc(func() { close(allowDelete) })
	defer releaseCheck()
	defer releaseDelete()
	_, service, router, root := newWorkspaceRemovalFixture(t, func(command string) {
		if strings.Contains(command, "rm -rf -- ") {
			close(deleting)
			<-allowDelete
		}
	})
	service.check = func(context.Context) { close(checking); <-allowCheck }
	directory := filepath.Join(root, "tasks", "clean workspace")
	request := workspaceRemoveRequest{ExpectedStamp: "shared-route", Root: root, Name: "clean workspace", AcknowledgeUnknown: true}
	data, err := json.Marshal(request)
	if err != nil {
		t.Fatal(err)
	}
	response := httptest.NewRecorder()
	done := make(chan struct{})
	go func() {
		defer close(done)
		router.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/api/v1/ssh/executors/executor/workspaces/remove", strings.NewReader(string(data))))
	}()
	defer func() { releaseCheck(); releaseDelete(); <-done }()
	for _, barrier := range []<-chan struct{}{checking, deleting} {
		select {
		case <-barrier:
		case <-done:
			t.Fatalf("removal ended before barrier: %s", response.Body.String())
		case <-time.After(30 * time.Second):
			t.Fatal("removal did not reach barrier")
		}
		if _, err := os.Stat(directory); err != nil {
			t.Fatal("directory changed before delete", err)
		}
		assertWorkspaceLaunchWaits(t, directory)
		releaseCheck()
	}
	releaseDelete()
	<-done
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"removed":true`) {
		t.Fatalf("removal result: %d %s", response.Code, response.Body.String())
	}
	if _, err := os.Stat(directory); !os.IsNotExist(err) {
		t.Fatalf("directory remains: %v", err)
	}
}

func assertWorkspaceLaunchWaits(t *testing.T, directory string) {
	t.Helper()
	for _, resume := range []bool{false, true} {
		synctest.Test(t, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			executor := lifecycle.NewSSHExecutor(nil, nil, nil, testHandlerLogger())
			req := &lifecycle.ExecutorCreateRequest{TaskID: "borrower", WorkspaceReuseRequired: true, Metadata: map[string]interface{}{
				lifecycle.MetadataKeySSHRemoteTaskDir:      directory,
				lifecycle.MetadataKeySSHRemoteSessionDir:   directory + "/sessions/borrower",
				lifecycle.MetadataKeySSHRemoteAgentctlPID:  "123",
				lifecycle.MetadataKeySSHRemoteAgentctlPort: "12345",
			}}
			done := make(chan error, 1)
			go func() {
				if resume {
					done <- executor.ResumeRemoteInstance(ctx, req)
					return
				}
				_, err := executor.CreateInstance(ctx, req)
				done <- err
			}()
			synctest.Wait()
			select {
			case err := <-done:
				t.Fatalf("launch bypassed manual removal: resume=%v err=%v", resume, err)
			default:
			}
			cancel()
			synctest.Wait()
			if err := <-done; !errors.Is(err, context.Canceled) {
				t.Fatalf("blocked launch: %v", err)
			}
		})
	}
}
