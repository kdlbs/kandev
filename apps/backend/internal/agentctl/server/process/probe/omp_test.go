package probe

import (
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

const ompTestOwner = "omp-provider-owner"

type ompWorkloadCase struct {
	name        string
	rootArgs    []string
	processes   []processInfo
	commandLine map[int][]string
	commandErr  map[int]error
	owners      map[int]string
	datums      map[int]int64
	want        Result
}

// @covers AC-AGENTS-MCP-APPLY-001.6 AC-AGENTS-MCP-APPLY-001.9
func TestOMPWorkloads(t *testing.T) {
	turnStart := time.Unix(1000, 0)
	for _, test := range ompWorkloadCases(turnStart) {
		t.Run(test.name, func(t *testing.T) { runOMPWorkloadCase(t, turnStart, test) })
	}
}

func ompWorkloadCases(turnStart time.Time) []ompWorkloadCase {
	pythonArgs := []string{"python3", "-u", "/tmp/omp-python-runner-a1b2/runner-c3d4.py"}
	evalArgs := []string{"/opt/omp", "__omp_worker_js_eval_process"}
	daemonArgs := []string{"/opt/omp", "__omp_worker_daemon"}
	python := ompProcess(200, testAgentPID, 200, "python3", turnStart.Add(time.Second))
	eval := ompProcess(201, testAgentPID, 201, "omp", turnStart.Add(time.Second))
	daemon := ompProcess(202, 1, 202, "omp daemon", turnStart.Add(time.Second))
	return []ompWorkloadCase{
		{name: "idle Python runner", processes: []processInfo{python}, commandLine: map[int][]string{200: pythonArgs}, want: ResultSettled},
		{name: "idle JavaScript eval", processes: []processInfo{eval}, commandLine: map[int][]string{201: evalArgs}, want: ResultSettled},
		{name: "absolute worker path for PATH-launched OMP", rootArgs: []string{"omp", "acp"}, processes: []processInfo{ompProcess(213, testAgentPID, 213, "omp", turnStart.Add(time.Second))}, commandLine: map[int][]string{213: []string{"/opt/omp", ompJSEvalWorker}}, want: ResultSettled},
		{name: "idle shared daemon", processes: []processInfo{daemon}, commandLine: map[int][]string{202: daemonArgs}, want: ResultSettled},
		{name: "runtime script eval", rootArgs: []string{"/opt/bun", "/opt/omp/index.ts", "acp"}, processes: []processInfo{ompProcess(203, testAgentPID, 203, "bun", turnStart)}, commandLine: map[int][]string{203: []string{"/opt/bun", "/opt/omp/index.ts", "__omp_worker_js_eval_process"}}, want: ResultSettled},
		{name: "lookalike Python runner", processes: []processInfo{ompProcess(204, testAgentPID, 204, "python3", turnStart)}, commandLine: map[int][]string{204: []string{"python3", "-u", "/tmp/omp-python-runner-/runner-c3d4.py"}}, want: ResultLive},
		{name: "lookalike Python runner filename", processes: []processInfo{ompProcess(214, testAgentPID, 214, "python3", turnStart)}, commandLine: map[int][]string{214: []string{"python3", "-u", "/tmp/omp-python-runner-a1b2/main.py"}}, want: ResultLive},
		{name: "lookalike eval command", processes: []processInfo{ompProcess(211, testAgentPID, 211, "omp", turnStart)}, commandLine: map[int][]string{211: []string{"/opt/other-omp", "__omp_worker_js_eval_process"}}, want: ResultLive},
		{name: "eval below another child", processes: []processInfo{ompProcess(205, testAgentPID, 30, "launcher", turnStart.Add(-time.Minute)), ompProcess(206, 205, 206, "omp", turnStart)}, commandLine: map[int][]string{206: evalArgs}, want: ResultLive},
		{name: "child of helper", processes: []processInfo{python, ompProcess(207, python.PID, 207, "sleep", turnStart)}, commandLine: map[int][]string{200: pythonArgs, 207: []string{"sleep", "90"}}, want: ResultLive},
		{name: "reparented Python process-group member", processes: []processInfo{python, ompProcess(212, 1, python.PGID, "sleep", turnStart.Add(time.Second))}, commandLine: map[int][]string{200: pythonArgs}, want: ResultLive},
		{name: "reparented eval process-group member", processes: []processInfo{eval, ompProcess(208, 1, eval.PGID, "sleep", turnStart.Add(-time.Minute))}, commandLine: map[int][]string{201: evalArgs}, want: ResultLive},
		{name: "marked daemon service", processes: []processInfo{daemon, ompProcess(209, daemon.PID, 209, "bash", turnStart)}, commandLine: map[int][]string{202: daemonArgs, 209: []string{"bash", "-lc", "sleep 90"}}, owners: map[int]string{209: ompTestOwner}, datums: map[int]int64{209: 209}, want: ResultLive},
		{name: "unreadable helper arguments", processes: []processInfo{ompProcess(210, testAgentPID, 210, "omp", turnStart)}, commandErr: map[int]error{210: errors.New("arguments unreadable")}, want: ResultLive},
	}
}

func ompProcess(pid, ppid, pgid int, name string, started time.Time) processInfo {
	return processInfo{PID: pid, PPID: ppid, PGID: pgid, Name: name, StartTime: started, StartTimeDatum: int64(pid)}
}

func runOMPWorkloadCase(t *testing.T, turnStart time.Time, test ompWorkloadCase) {
	t.Helper()
	rootArgs := test.rootArgs
	if len(rootArgs) == 0 {
		rootArgs = []string{"/opt/omp", "acp"}
	}
	owners := map[int]string{testAgentPID: ompTestOwner}
	for pid, owner := range test.owners {
		owners[pid] = owner
	}
	table := append([]processInfo{rootEntry}, test.processes...)
	reader := fakeProviderProcessReader{
		envCapableReader: &envCapableReader{fakeProcessTableReader: fakeProcessTableReader{resolution: time.Millisecond, table: table}, sessionIDs: owners, datums: test.datums},
		commandLines:     map[int][]string{testAgentPID: rootArgs}, commandErrs: test.commandErr,
	}
	for pid, args := range test.commandLine {
		reader.commandLines[pid] = args
	}
	got, err := probeOMPWithReader(reader, reader, testAgentPID, turnStart, ompTestOwner)
	require.NoError(t, err)
	require.Equal(t, test.want, got)
}
