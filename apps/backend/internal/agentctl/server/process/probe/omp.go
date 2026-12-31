package probe

import (
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"
	"unicode"
)

const (
	ompLinuxOS            = "linux"
	ompDarwinOS           = "darwin"
	ompNodeRuntime        = "node"
	ompPythonRunnerPrefix = "omp-python-runner-"
	ompPythonRunnerFile   = "runner-"
	ompJSEvalWorker       = "__omp_worker_js_eval_process"
	ompDaemonWorker       = "__omp_worker_daemon"
)

// ProbeOMPWorkloads excludes only the idle OMP helpers that match their
// launch shape. The provider marker still attributes detached session work.
func ProbeOMPWorkloads(agentPID int, turnStart time.Time, owner string) (Result, error) {
	if runtime.GOOS != ompLinuxOS && runtime.GOOS != ompDarwinOS {
		return ResultUnknown, nil
	}
	reader := platformProcessTableReader()
	commands, ok := reader.(processCommandReader)
	if !ok {
		return ResultUnknown, nil
	}
	return probeOMPWithReader(reader, commands, agentPID, turnStart, owner)
}

func probeOMPWithReader(reader processTableReader, commands processCommandReader, agentPID int, turnStart time.Time, owner string) (Result, error) {
	env, ok := reader.(providerEnvironmentReader)
	if !ok || commands == nil || agentPID <= 0 || owner == "" || turnStart.IsZero() {
		return ResultUnknown, nil
	}
	return probeOMPWithEnvironment(reader, commands, env, agentPID, turnStart, owner)
}

func probeOMPWithEnvironment(reader processTableReader, commands processCommandReader, env providerEnvironmentReader, agentPID int, turnStart time.Time, owner string) (Result, error) {
	marked, err := env.HasProviderWorkloadID(agentPID, owner)
	if err != nil || !marked {
		return ResultUnknown, err
	}
	table, err := reader.ReadProcessTable()
	if err != nil {
		return ResultUnknown, err
	}
	root, found := ompProcessByPID(table, agentPID)
	if !found {
		return ResultUnknown, nil
	}
	rootArgs, err := commands.ReadCommandLine(agentPID)
	if err != nil {
		return ResultUnknown, err
	}
	command := ompCommandPrefix(rootArgs)
	if len(command) == 0 {
		return ResultUnknown, nil
	}
	helpers, evalGroups := ompHelperProcesses(table, root, command, commands)
	for _, process := range table {
		if process.PID != agentPID && !process.Zombie && !helpers[process.PID] && evalGroups[process.PGID] {
			return ResultLive, nil
		}
	}
	matches := func(process processInfo, start time.Time) bool {
		return !helpers[process.PID] && providerWorkloadMatches(process, start)
	}
	return probeWorkloadSnapshot(providerProbeReader{processTableReader: reader, providerEnvironmentReader: env}, table, agentPID, turnStart, owner, matches, nil)
}

func ompHelperProcesses(table []processInfo, root processInfo, command []string, commands processCommandReader) (map[int]bool, map[int]bool) {
	helpers := make(map[int]bool)
	evalGroups := make(map[int]bool)
	rootName := filepath.Base(command[0])
	for _, process := range table {
		if process.PID == root.PID || process.Zombie || !ompCommandCandidate(process, root.PID, rootName) {
			continue
		}
		args, err := commands.ReadCommandLine(process.PID)
		if err != nil {
			continue
		}
		switch {
		case process.PPID == root.PID && (ompPythonRunner(args) || ompWorkerCommand(args, command, ompJSEvalWorker)):
			helpers[process.PID] = true
			if process.PGID > 0 && process.PGID != root.PGID {
				evalGroups[process.PGID] = true
			}
		case ompWorkerCommand(args, command, ompDaemonWorker):
			helpers[process.PID] = true
		}
	}
	return helpers, evalGroups
}

func ompCommandCandidate(process processInfo, rootPID int, rootName string) bool {
	if process.PPID == rootPID {
		return true
	}
	return process.Name == rootName || len(rootName) > 15 && process.Name == rootName[:15] || process.Name == "omp daemon"
}

func ompCommandPrefix(args []string) []string {
	if len(args) == 0 {
		return nil
	}
	length := 1
	switch strings.TrimSuffix(filepath.Base(args[0]), ".exe") {
	case "bun", "deno", ompNodeRuntime:
		if len(args) > 1 {
			length = 2
		}
	}
	return args[:length]
}

func ompWorkerCommand(args, command []string, worker string) bool {
	return len(command) > 0 && len(args) == len(command)+1 &&
		filepath.Base(args[0]) == filepath.Base(command[0]) &&
		slices.Equal(args[1:len(command)], command[1:]) && args[len(command)] == worker
}

func ompPythonRunner(args []string) bool {
	if len(args) != 3 || args[1] != "-u" || !ompPythonInterpreter(args[0]) || !path.IsAbs(args[2]) {
		return false
	}
	directory := filepath.Base(filepath.Dir(args[2]))
	runner := filepath.Base(args[2])
	directorySuffix, hasDirectoryPrefix := strings.CutPrefix(directory, ompPythonRunnerPrefix)
	runnerSuffix, hasRunnerPrefix := strings.CutPrefix(runner, ompPythonRunnerFile)
	fileHash, hasRunnerSuffix := strings.CutSuffix(runnerSuffix, ".py")
	return hasDirectoryPrefix && directorySuffix != "" && hasRunnerPrefix && hasRunnerSuffix && fileHash != ""
}

func ompPythonInterpreter(command string) bool {
	name := filepath.Base(command)
	version := strings.TrimPrefix(name, "python")
	if name == "python" {
		return true
	}
	if version == name || version == "" {
		return false
	}
	hasDigit := false
	for _, char := range version {
		if unicode.IsDigit(char) {
			hasDigit = true
		} else if char != '.' {
			return false
		}
	}
	return hasDigit
}

func ompProcessByPID(table []processInfo, pid int) (processInfo, bool) {
	for _, process := range table {
		if process.PID == pid {
			return process, true
		}
	}
	return processInfo{}, false
}
