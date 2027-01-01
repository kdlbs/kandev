package lifecycle

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/kandev/kandev/internal/task/models"
)

// @covers AC-EXECUTORS-SSH-WORKSPACES-001.1, AC-EXECUTORS-SSH-WORKSPACES-001.4, AC-EXECUTORS-SSH-WORKSPACES-001.6
func TestSSHWorkspaceInventory(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("real POSIX shell fixture")
	}
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(base, "first root")
	second := filepath.Join(base, "second root")
	names := []string{"task with spaces", "task-with\nnewline", ".hidden", "task.kandev-removing-arbitrary"}
	for _, name := range names {
		if err := os.MkdirAll(filepath.Join(root, "tasks", name), 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(filepath.Join(second, "tasks", "other"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "tasks", names[0], "payload"), []byte("workspace content"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(second, filepath.Join(root, "tasks", "link")); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(base, "alias")
	if err := os.Symlink(root, alias); err != nil {
		t.Fatal(err)
	}
	runner := &localReclaimSSHRunner{workingDir: base, home: base}
	runner.intercept = func(cmd string) (string, string, error, bool) {
		if strings.Contains(cmd, "du -sk") && strings.Contains(cmd, "task-with") {
			return "", "", context.DeadlineExceeded, true
		}
		return "", "", nil, false
	}
	report := scanSSHWorkspaceRoots(context.Background(), runner.Run, []string{root, alias, second, filepath.Join(base, "missing")}, false)
	if len(report.Roots) != 3 || len(report.Workspaces) != 5 {
		t.Fatalf("physical roots and direct directories: %+v", report)
	}
	if report.Roots[2].Error == "" {
		t.Fatal("missing root has no error")
	}
	found := map[string]models.SSHWorkspace{}
	for _, row := range report.Workspaces {
		found[row.Name] = row
	}
	if _, ok := found["link"]; ok {
		t.Fatal("followed symlink")
	}
	for _, name := range names {
		row, ok := found[name]
		if !ok || row.Root != root || row.ModifiedAt.IsZero() {
			t.Fatalf("lost directory metadata for %q: %+v", name, row)
		}
	}
	if found[names[0]].SizeBytes == nil || *found[names[0]].SizeBytes <= 0 {
		t.Fatal("real size unavailable")
	}
	if found[names[1]].SizeBytes != nil {
		t.Fatal("size timeout must preserve row with null size")
	}
}

func TestSSHWorkspaceInventoryRejectsMalformedOutput(t *testing.T) {
	for _, output := range []string{"", "root\x00name", "root\x00../escape\x0010\x00", "root\x00name\x00invalid\x00"} {
		report := scanSSHWorkspaceRoots(context.Background(), func(context.Context, string) (string, string, error) { return output, "", nil }, []string{"/work"}, false)
		if len(report.Roots) != 1 || report.Roots[0].Error == "" || len(report.Workspaces) != 0 {
			t.Fatalf("accepted malformed inventory %q: %+v", output, report)
		}
	}
	report := scanSSHWorkspaceRoots(context.Background(), func(context.Context, string) (string, string, error) {
		return "", "private diagnostic", errors.New("offline")
	}, []string{"/work"}, false)
	if len(report.Roots) != 1 || report.Roots[0].Error == "" {
		t.Fatal("command failure lost")
	}
}

func TestSSHWorkspaceInventoryWindowsWire(t *testing.T) {
	calls := 0
	runner := func(ctx context.Context, command string) (string, string, error) {
		calls++
		if calls == 1 {
			if !strings.Contains(command, "GetFinalPathNameByHandle") || !strings.Contains(command, "ReparsePoint") || !strings.Contains(command, "ConvertTo-Json") {
				t.Fatal("Windows inventory must resolve physical roots, exclude links and frame names as JSON")
			}
			return `{"root":"C:\\physical root","entries":[{"name":"task's directory","modified_at":"2026-12-27T12:00:00Z"}]}`, "", nil
		}
		if !strings.Contains(command, "task''s directory") {
			t.Fatal("size command did not quote the literal name")
		}
		if _, ok := ctx.Deadline(); !ok {
			t.Fatal("size measurement is unbounded")
		}
		return "4096", "", nil
	}
	report := scanSSHWorkspaceRoots(t.Context(), runner, []string{`C:\alias`}, true)
	if len(report.Workspaces) != 1 || report.Workspaces[0].Name != "task's directory" || report.Workspaces[0].SizeBytes == nil || *report.Workspaces[0].SizeBytes != 4096 {
		t.Fatalf("Windows wire data lost: %+v", report)
	}
	for _, output := range []string{`{}`, `{"root":"C:\\work"}`, `{"root":"C:\\work","entries":[{"name":"..\\elsewhere","modified_at":"2026-12-27T12:00:00Z"}]}`} {
		if _, _, err := parseSSHWorkspaceWindows(output); err == nil {
			t.Fatalf("accepted malformed Windows inventory %s", output)
		}
	}
}
