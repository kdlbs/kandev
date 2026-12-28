package lifecycle

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

const sshReclaimProcessCommand = `processes=$(ps -eww -o pid= -o args=) || exit 1
printf 'KANDEV_PROCESSES\n%s\nKANDEV_END\n' "$processes"`

var ErrSSHWorkspaceLiveProcess = errors.New("ssh reclaim: workspace has a live controller")

// A missing or ambiguous inventory cannot establish that removal is safe.
func (r *SSHTaskDirReclaimer) checkNoLiveController(ctx context.Context, taskDir string) error {
	output, _, err := r.runner.Run(ctx, sshReclaimProcessCommand)
	if err != nil {
		return fmt.Errorf("ssh reclaim: read controllers: %w", err)
	}
	lines := strings.Split(strings.TrimSpace(output), "\n")
	if len(lines) < 3 || lines[0] != "KANDEV_PROCESSES" || lines[len(lines)-1] != "KANDEV_END" {
		return errors.New("ssh reclaim: incomplete controller inventory")
	}
	for _, line := range lines[1 : len(lines)-1] {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			return errors.New("ssh reclaim: malformed controller inventory")
		}
		pid, err := strconv.Atoi(fields[0])
		if err != nil || pid <= 0 {
			return errors.New("ssh reclaim: malformed controller process ID")
		}
		command := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), fields[0]))
		if !strings.Contains(command, "agentctl") {
			continue
		}
		workdir, ok := remoteCommandLineFlagValue(command, "--workdir")
		key := sshWorkspaceLockKey(workdir)
		if !ok || key == "" {
			return errors.New("ssh reclaim: controller workspace is unknown")
		}
		if key == sshWorkspaceLockKey(taskDir) || strings.Contains(strings.ToLower(command), sshWorkspaceLockKey(taskDir)) {
			return ErrSSHWorkspaceLiveProcess
		}
	}
	return nil
}
