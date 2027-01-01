package lifecycle

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
)

func TestScriptRunnerQuickFailuresRecordStoppedInParallel(t *testing.T) {
	root := t.TempDir()
	for name, content := range map[string]string{
		"common.sh":  scriptRunnerCommon,
		"runner.sh":  scriptRunnerProgram,
		"confirm.sh": scriptRunnerConfirm,
	} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(content), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	const workers, runsPerWorker = 8, 10
	var wait sync.WaitGroup
	failures := make(chan string, workers*runsPerWorker)
	for worker := 0; worker < workers; worker++ {
		wait.Add(1)
		go func(worker int) {
			defer wait.Done()
			for run := 0; run < runsPerWorker; run++ {
				stateName := fmt.Sprintf("state-%d-%d", worker, run)
				cmd := exec.Command("sh", filepath.Join(root, "runner.sh"), filepath.Join(root, stateName), "5", "sh", "-c", "exit 7")
				output, err := cmd.CombinedOutput()
				if code := exitCode(err); code != 7 {
					failures <- fmt.Sprintf("worker %d run %d exit = %d, want 7: %s", worker, run, code, output)
					continue
				}
				if _, err := os.Stat(filepath.Join(root, stateName, "stopped")); err != nil {
					failures <- fmt.Sprintf("worker %d run %d missing stopped marker: %v", worker, run, err)
				}
			}
		}(worker)
	}
	wait.Wait()
	close(failures)
	for failure := range failures {
		t.Error(failure)
	}
	assertQuickFailureGroupsStopped(t, root, workers, runsPerWorker)
}

func assertQuickFailureGroupsStopped(t *testing.T, root string, workers, runsPerWorker int) {
	t.Helper()
	groups := make(map[int]struct{}, workers*runsPerWorker)
	for worker := 0; worker < workers; worker++ {
		for run := 0; run < runsPerWorker; run++ {
			stateName := fmt.Sprintf("state-%d-%d", worker, run)
			processRecord, err := os.ReadFile(filepath.Join(root, stateName, "process"))
			if err != nil {
				t.Errorf("worker %d run %d missing process record: %v", worker, run, err)
				continue
			}
			group, err := strconv.Atoi(strings.SplitN(string(processRecord), "\n", 2)[0])
			if err != nil {
				t.Errorf("worker %d run %d invalid process group: %v", worker, run, err)
				continue
			}
			groups[group] = struct{}{}
		}
	}
	processes, err := exec.Command("ps", "-axo", "pgid=,stat=").Output()
	if err != nil {
		t.Fatalf("list processes: %v", err)
	}
	for group := range groups {
		if hasLiveProcessInGroup(string(processes), group) {
			t.Errorf("process group %d remains after its runner returned", group)
		}
	}
}
