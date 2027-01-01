package lifecycle

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/kandev/kandev/internal/task/models"
	"golang.org/x/crypto/ssh"
)

type sshWorkspaceCommand func(context.Context, string) (string, string, error)

// ScanSSHWorkspaces reads the configured roots without running Git or changing directories.
func ScanSSHWorkspaces(ctx context.Context, client *ssh.Client, config map[string]string, profiles []*models.ExecutorProfile) (models.SSHWorkspaceScan, error) {
	info, err := detectRemoteInfo(ctx, client)
	if err != nil {
		return models.SSHWorkspaceScan{}, err
	}
	windows := isWindowsRemotePlatform(info.Platform)
	run := sshWorkspaceCommand(func(ctx context.Context, command string) (string, string, error) {
		return runSSHCommand(ctx, client, command)
	})
	if windows {
		run = func(ctx context.Context, script string) (string, string, error) {
			return runPowerShell(ctx, client, defaultWindowsLoginShell, script, false)
		}
	}
	var roots []string
	var failed []models.SSHWorkspaceRoot
	for _, root := range sshOrphanWorkdirRoots(config, profiles) {
		expanded, expandErr := expandRemoteHomeForPlatform(ctx, client, root, info.Platform)
		if expandErr != nil {
			failed = append(failed, models.SSHWorkspaceRoot{Path: root, Error: "ssh_workspace_scan_failed"})
			continue
		}
		roots = append(roots, expanded)
	}
	report := scanSSHWorkspaceRoots(ctx, run, roots, windows)
	report.Roots = append(report.Roots, failed...)
	return report, ctx.Err()
}

func scanSSHWorkspaceRoots(ctx context.Context, run sshWorkspaceCommand, roots []string, windows bool) models.SSHWorkspaceScan {
	report := models.SSHWorkspaceScan{ScannedAt: time.Now().UTC(), Roots: []models.SSHWorkspaceRoot{}, Workspaces: []models.SSHWorkspace{}}
	seen := map[string]int{}
	for _, root := range roots {
		physical, rows, err := readSSHWorkspaceRoot(ctx, run, root, windows)
		if err != nil {
			report.Roots = append(report.Roots, models.SSHWorkspaceRoot{Path: root, Error: "ssh_workspace_scan_failed"})
			continue
		}
		key := physical
		if windows {
			key = strings.ToLower(key)
		}
		if index, ok := seen[key]; ok {
			report.Roots[index].Aliases = append(report.Roots[index].Aliases, root)
			continue
		}
		seen[key] = len(report.Roots)
		report.Roots = append(report.Roots, models.SSHWorkspaceRoot{Path: physical, Aliases: []string{root}})
		for i := range rows {
			rows[i].SizeBytes = measureSSHWorkspace(ctx, run, rows[i], windows)
		}
		report.Workspaces = append(report.Workspaces, rows...)
	}
	return report
}

func readSSHWorkspaceRoot(ctx context.Context, run sshWorkspaceCommand, root string, windows bool) (string, []models.SSHWorkspace, error) {
	command := sshWorkspacePOSIXInventory(root)
	if windows {
		command = sshWorkspaceWindowsInventory(root)
	}
	bounded, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	output, _, err := run(bounded, command)
	if err != nil {
		return "", nil, err
	}
	if windows {
		return parseSSHWorkspaceWindows(output)
	}
	return parseSSHWorkspacePOSIX(output)
}

func sshWorkspacePOSIXInventory(root string) string {
	return `set -eu
root=` + shellQuote(root) + `
case "$root" in '~') root="$HOME";; '~/'*) root="$HOME/${root#??}";; esac
cd -- "$root"
physical=$(pwd -P; printf '.')
physical=${physical%??}
printf '%s\000' "$physical"
[ ! -L "$physical/tasks" ] || exit 1
[ -e "$physical/tasks" ] || exit 0
[ -d "$physical/tasks" ] || exit 1
find "$physical/tasks" -mindepth 1 -maxdepth 1 -type d -exec sh -c '
for dir do
 [ ! -L "$dir" ] || continue
 modified=$(stat -c %Y -- "$dir" 2>/dev/null || stat -f %m "$dir") || exit 1
 printf "%s\000%s\000" "${dir##*/}" "$modified"
done' sh {} +`
}

func parseSSHWorkspacePOSIX(output string) (string, []models.SSHWorkspace, error) {
	fields := strings.Split(output, "\x00")
	if len(fields) < 2 || fields[len(fields)-1] != "" || len(fields)%2 != 0 || !path.IsAbs(fields[0]) {
		return "", nil, errors.New("invalid SSH workspace inventory")
	}
	root := fields[0]
	rows := []models.SSHWorkspace{}
	for i := 1; i < len(fields)-1; i += 2 {
		modified, err := strconv.ParseInt(fields[i+1], 10, 64)
		if err != nil || !validSSHWorkspaceName(fields[i], false) {
			return "", nil, errors.New("invalid SSH workspace entry")
		}
		rows = append(rows, models.SSHWorkspace{Root: root, Name: fields[i], ModifiedAt: time.Unix(modified, 0).UTC(), State: "unknown"})
	}
	return root, rows, nil
}

func validSSHWorkspaceName(name string, windows bool) bool {
	return name != "" && name != "." && name != ".." && !strings.ContainsAny(name, "/\x00") && (!windows || !strings.ContainsAny(name, `\:`))
}

func measureSSHWorkspace(ctx context.Context, run sshWorkspaceCommand, row models.SSHWorkspace, windows bool) *int64 {
	directory := path.Join(row.Root, "tasks", row.Name)
	command := "test ! -L " + shellQuote(directory) + " && du -sk -- " + shellQuote(directory)
	if windows {
		command = sshWorkspaceWindowsSize(joinWindowsRemotePath(row.Root, "tasks", row.Name))
	}
	bounded, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	output, _, err := run(bounded, command)
	if err != nil {
		return nil
	}
	value := strings.TrimSpace(output)
	multiplier := int64(1)
	if !windows {
		value, _, _ = strings.Cut(output, "\t")
		value = strings.TrimSpace(value)
		multiplier = 1024
	}
	size, err := strconv.ParseInt(value, 10, 64)
	if err != nil || size < 0 || size > (1<<63-1)/multiplier {
		return nil
	}
	size *= multiplier
	return &size
}

func parseSSHWorkspaceWindows(output string) (string, []models.SSHWorkspace, error) {
	var wire struct {
		Root    string `json:"root"`
		Entries []struct {
			Name       string    `json:"name"`
			ModifiedAt time.Time `json:"modified_at"`
		} `json:"entries"`
	}
	if err := json.Unmarshal([]byte(output), &wire); err != nil {
		return "", nil, err
	}
	if !isWindowsRemotePath(wire.Root) || wire.Entries == nil {
		return "", nil, errors.New("invalid Windows workspace inventory")
	}
	rows := []models.SSHWorkspace{}
	for _, entry := range wire.Entries {
		if !validSSHWorkspaceName(entry.Name, true) || entry.ModifiedAt.IsZero() {
			return "", nil, fmt.Errorf("invalid Windows workspace entry")
		}
		rows = append(rows, models.SSHWorkspace{Root: wire.Root, Name: entry.Name, ModifiedAt: entry.ModifiedAt.UTC(), State: "unknown"})
	}
	return wire.Root, rows, nil
}
