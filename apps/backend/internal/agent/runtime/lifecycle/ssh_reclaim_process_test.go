package lifecycle

import (
	"errors"
	"testing"
)

const reclaimProcessCommand = `processes=$(ps -eww -o pid= -o args=) || exit 1
printf 'KANDEV_PROCESSES\n%s\nKANDEV_END\n' "$processes"`

// @covers AC-EXECUTORS-SSH-WORKSPACES-002.4
func TestSSHTaskDirReclaimPreservesLiveOrUnknownProcesses(t *testing.T) {
	for _, tc := range []struct {
		name, output string
		err          error
	}{
		{name: "live", output: "KANDEV_PROCESSES\n123 /opt/agentctl --workdir /alias/tasks/task-abc123\nKANDEV_END\n"},
		{name: "unknown workdir", output: "KANDEV_PROCESSES\n123 /opt/agentctl\nKANDEV_END\n"},
		{name: "truncated", output: "KANDEV_PROCESSES\n123 /bin/sh\n"},
		{name: "malformed", output: "KANDEV_PROCESSES\nnot-a-process\nKANDEV_END\n"},
		{name: "probe error", err: errors.New("ps denied")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := safeSingleRepoRunner()
			f.responses[reclaimProcessCommand] = fakeSSHResponse{stdout: tc.output, err: tc.err}
			f.on(sshReclaimRemoveCmd(testTaskDir), "")
			f.on(sshReclaimExistsCmd(testTaskDir), sshReclaimGoneMarker)
			outcome, _, err := newTestReclaimer(f).Reclaim(t.Context(), testWorkdirRoot, testTaskDir)
			if err == nil || outcome != SSHReclaimOutcomeFailed || f.ranAny("rm -rf") {
				t.Fatalf("must preserve and retry: outcome=%s err=%v calls=%v", outcome, err, f.calls)
			}
		})
	}
}
