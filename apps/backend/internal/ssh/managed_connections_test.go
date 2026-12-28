package ssh

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
	"github.com/kandev/kandev/internal/sshconnections"
	cryptossh "golang.org/x/crypto/ssh"
	"net/http"
	"testing"
)

type deniedManagedConnections struct{ calls int }

func (d *deniedManagedConnections) OpenConnectionForManagement(context.Context, string, string) (*cryptossh.Client, *lifecycle.SSHTarget, func(), error) {
	d.calls++
	return nil, nil, func() {}, sshconnections.ErrForbidden
}
func (d *deniedManagedConnections) OpenExecutorForManagement(context.Context, string) (*cryptossh.Client, *lifecycle.SSHTarget, func(), error) {
	d.calls++
	return nil, nil, func() {}, sshconnections.ErrForbidden
}

func (d *deniedManagedConnections) OpenExecutorForManagementAt(context.Context, string, string) (*cryptossh.Client, *lifecycle.SSHTarget, func(), error) {
	d.calls++
	return nil, nil, func() {}, sshconnections.ErrForbidden
}

type changedWorkspaceConnection struct {
	deniedManagedConnections
	stamp string
}

func (d *changedWorkspaceConnection) OpenExecutorForManagementAt(_ context.Context, _ string, stamp string) (*cryptossh.Client, *lifecycle.SSHTarget, func(), error) {
	d.stamp = stamp
	d.calls++
	return nil, nil, func() {}, sshconnections.ErrConflict
}

// @covers AC-EXECUTORS-SSH-WORKSPACES-002.10
func TestSSHWorkspaceOpenMapsChangedConnection(t *testing.T) {
	managed := &changedWorkspaceConnection{}
	h := &Handler{managedConnections: managed}
	_, _, cleanup, status, err := h.openExecutorAt(context.Background(), "executor", "scanned")
	cleanup()
	if status != http.StatusConflict || !errors.Is(err, sshconnections.ErrConflict) || managed.stamp != "scanned" {
		t.Fatalf("changed connection: status=%d err=%v stamp=%q", status, err, managed.stamp)
	}
	_, _, cleanup, status, err = h.openExecutorAt(context.Background(), "executor", "")
	cleanup()
	if status != http.StatusBadRequest || !errors.Is(err, sshconnections.ErrInvalidRoute) || managed.calls != 1 {
		t.Fatalf("empty stamp: status=%d err=%v calls=%d", status, err, managed.calls)
	}
}
func TestManagedTestSelectorsCannotBypassAuthorityOrFallBack(t *testing.T) {
	h := &Handler{}
	req := TestRequest{ConnectionID: "connection", Stamp: "stamp"}
	if result := h.runTest(context.Background(), req); result.Success || result.Error != sshconnections.ErrDisabled.Error() {
		t.Fatalf("disabled: %+v", result)
	}
	denied := &deniedManagedConnections{}
	h.managedConnections = denied
	if result := h.runTest(context.Background(), req); result.Success || result.Error != sshconnections.ErrForbidden.Error() {
		t.Fatalf("unauthorized: %+v", result)
	}
	req.ConnectionID = ""
	if result := h.runTest(context.Background(), req); result.Success || result.Error != sshconnections.ErrInvalidRoute.Error() || denied.calls != 1 {
		t.Fatalf("empty selector: %+v", result)
	}
}

func TestCutoverRejectsInlineSSHTestPayload(t *testing.T) {
	for _, body := range []string{
		`{"host_alias":"previous"}`,
		`{"ssh_connection_id":"saved","port":0}`,
		`{"ssh_connection_id":"saved","identity_file":""}`,
		`{"ssh_connection_id":"saved","ssh_host":"override"}`,
	} {
		var req TestRequest
		if err := json.Unmarshal([]byte(body), &req); err == nil {
			t.Errorf("accepted retired payload %s", body)
		}
	}
}
