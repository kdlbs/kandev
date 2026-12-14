package lifecycle

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"go.uber.org/zap"
	"golang.org/x/crypto/ssh"

	"github.com/kdlbs/kandev/apps/backend/internal/common/logger"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/kdlbs/kandev/apps/backend/internal/task/repository/repoerrors"
)

// sshOrphanSweepStore is the narrow read surface the orphan sweep needs to
// classify a discovered remote agentctl process. It mirrors the
// persistedSSHCleanupStore pattern: small, structurally satisfied by
// *sqlite.Repository, and independent of the repository implementation.
type sshOrphanSweepStore interface {
	GetTask(ctx context.Context, id string) (*models.Task, error)
	ListTaskSessions(ctx context.Context, taskID string) ([]*models.TaskSession, error)
	ListExecutorsRunningByTaskID(ctx context.Context, taskID string) ([]*models.ExecutorRunning, error)
	ListExecutorProfiles(ctx context.Context, executorID string) ([]*models.ExecutorProfile, error)
}

// sshOrphanProcessRecord is one remote agentctl process discovered by the
// inventory command, after Go-side parsing of its --workdir argument.
type sshOrphanProcessRecord struct {
	PID     int
	PPID    int    // reserved for a future recycled-pid pidfile tie-breaker; not read yet.
	TaskDir string // e.g. "task-<task-id>"
	TaskID  string
}

// sshOrphanInventory is the parsed result of one inventory command run.
type sshOrphanInventory struct {
	Processes []sshOrphanProcessRecord
	// pidfilesByTask maps a task dir name to the pid->sessionID claims read
	// from that task's session pidfiles.
	pidfilesByTask map[string]map[int]string
	// taintedTasks holds task dir names whose pidfile read produced
	// unparsable or missing content, so ownership for any process under
	// that task dir cannot be proven.
	taintedTasks map[string]bool
}

// sshOrphanVerdict is the sweep's decision for one discovered process.
type sshOrphanVerdict int

const (
	sshOrphanPreserve sshOrphanVerdict = iota
	sshOrphanStop
)

// sshOrphanDecision is the outcome of evaluating one process against
// AC-EXECUTORS-SSH-EXECUTOR-001.14 and .15. SessionID is set whenever a
// pidfile attributed the process to a session, even when the verdict is
// preserve, so the caller can log which claim drove the decision.
type sshOrphanDecision struct {
	Verdict   sshOrphanVerdict
	Reason    string
	SessionID string
}

// sshOrphanTaskContext is the per-task data the decision function needs,
// cached once per sweep so processes that share a task do not repeat reads.
// A nil Task means the task is unknown to this Kandev database.
type sshOrphanTaskContext struct {
	Task     *models.Task
	Sessions []*models.TaskSession
	Running  []*models.ExecutorRunning
}

// sshOrphanSweepReport summarizes one sweep run for AC-EXECUTORS-SSH-EXECUTOR-001.16's
// reporting requirement. No environment values or credentials are ever
// carried in it.
type sshOrphanSweepReport struct {
	ExecutorID string
	Found      int
	Stopped    int
	Preserved  int
	Failed     int
}

// sshOrphanWorkdirRoots returns every raw workdir root configuration the
// sweep must cover for one executor: its own config, then each of its
// profiles' overrides, plus the package default. A profile's
// ssh_workdir_root is authoritative over the executor's at launch time (see
// workdirRoot's "per-profile wins over per-executor" precedence in
// executor_ssh.go, backed by profileConfigAuthoritativeKeys in the
// orchestrator's executor state) — a session launched under such a profile
// runs agentctl under the profile's root, invisible to a sweep that only
// reads the executor's own config. The default is always included alongside
// any configured roots, never only as a fallback: profileConfigAuthoritativeKeys
// sets metadata[ssh_workdir_root] unconditionally, including empty, and
// SSHExecutor.workdirRoot falls back to the same default when a profile's
// (or the executor's) configured root is empty — a launch can land there even
// when other roots are also configured. Entries are deduplicated by their
// exact trimmed string, before any per-connection $HOME expansion.
func sshOrphanWorkdirRoots(executorConfig map[string]string, profiles []*models.ExecutorProfile) []string {
	seen := map[string]bool{}
	var roots []string
	add := func(root string) {
		root = strings.TrimSpace(root)
		if root == "" || seen[root] {
			return
		}
		seen[root] = true
		roots = append(roots, root)
	}

	add(executorConfig[MetadataKeySSHWorkdirRoot])
	for _, profile := range profiles {
		if profile == nil {
			continue
		}
		add(profile.Config[MetadataKeySSHWorkdirRoot])
	}
	add(sshDefaultWorkdir)
	return roots
}

// sweepSSHExecutorOrphans inventories remote agentctl processes under every
// workdir root the executor uses (its own config plus every profile
// override — sshOrphanWorkdirRoots), classifies each against Kandev's task
// and session state, and stops the ones that are orphaned. It never removes
// the task directory itself; only a pidfile-attributed stop reclaims the
// session runtime directory (AC-EXECUTORS-SSH-EXECUTOR-001.13-.16).
func sweepSSHExecutorOrphans(
	ctx context.Context,
	client *ssh.Client,
	store sshOrphanSweepStore,
	executorID string,
	config map[string]string,
	log *logger.Logger,
	acquireTaskFence func(taskID string) func(),
) (sshOrphanSweepReport, error) {
	report := sshOrphanSweepReport{ExecutorID: executorID}

	profiles, err := store.ListExecutorProfiles(ctx, executorID)
	if err != nil {
		return report, fmt.Errorf("ssh orphan sweep: list executor profiles: %w", err)
	}

	// Resolve $HOME for the host's own platform. A POSIX probe on a Windows host
	// with a Git Bash default shell returns a /c/... path that no task matches.
	info, err := detectRemoteInfo(ctx, client)
	if err != nil {
		return report, fmt.Errorf("ssh orphan sweep: detect remote platform: %w", err)
	}
	taskContexts := map[string]*sshOrphanTaskContext{}
	resolvedRoots := map[string]bool{}
	for _, root := range sshOrphanWorkdirRoots(config, profiles) {
		resolvedRoot, err := expandRemoteHomeForPlatform(ctx, client, root, info.Platform)
		if err != nil {
			return report, fmt.Errorf("ssh orphan sweep: resolve workdir root: %w", err)
		}
		if resolvedRoots[resolvedRoot] {
			// Two distinct raw roots (e.g. an executor-config default and a
			// profile override) can expand to the same absolute remote path
			// once $HOME is resolved; sweep it only once.
			continue
		}
		resolvedRoots[resolvedRoot] = true

		if err := sweepSSHExecutorOrphansUnderRoot(ctx, client, store, executorID, resolvedRoot, taskContexts, &report, log, acquireTaskFence); err != nil {
			return report, err
		}
	}

	log.Info("ssh orphan sweep completed",
		zap.String("executor_id", executorID),
		zap.Int("roots", len(resolvedRoots)),
		zap.Int("found", report.Found),
		zap.Int("stopped", report.Stopped),
		zap.Int("preserved", report.Preserved),
		zap.Int("failed", report.Failed))
	return report, nil
}

// sweepSSHExecutorOrphansUnderRoot runs one inventory/classify/stop pass
// under a single already-resolved workdir root, accumulating into report.
func sweepSSHExecutorOrphansUnderRoot(
	ctx context.Context,
	client *ssh.Client,
	store sshOrphanSweepStore,
	executorID string,
	resolvedRoot string,
	taskContexts map[string]*sshOrphanTaskContext,
	report *sshOrphanSweepReport,
	log *logger.Logger,
	acquireTaskFence func(taskID string) func(),
) error {
	var stdout string
	var err error
	if isWindowsRemotePath(resolvedRoot) {
		stdout, _, err = runPowerShell(ctx, client, defaultWindowsLoginShell, sshWindowsOrphanInventoryScript(resolvedRoot), false)
	} else {
		stdout, _, err = runSSHCommand(ctx, client, sshOrphanInventoryCommand(resolvedRoot))
	}
	if err != nil {
		return fmt.Errorf("ssh orphan sweep: inventory: %w", err)
	}
	inventory := parseSSHOrphanInventory(stdout, resolvedRoot)
	report.Found += len(inventory.Processes)

	for _, proc := range inventory.Processes {
		taskCtx, err := loadSSHOrphanTaskContext(ctx, store, taskContexts, proc.TaskID)
		if err != nil {
			report.Failed++
			log.Warn("ssh orphan sweep: load task context failed",
				zap.String("executor_id", executorID), zap.Error(err))
			continue
		}

		sessionID, claimed := sshOrphanAttributeSession(inventory, proc)
		tainted := inventory.taintedTasks[proc.TaskDir]
		decision := decideSSHOrphanProcess(proc.PID, sessionID, claimed, tainted, taskCtx)

		if decision.Verdict == sshOrphanPreserve {
			report.Preserved++
			continue
		}

		// The shared task fence prevents a runtime resume from reclaiming this
		// PID between the final database read and the remote identity check and
		// stop. It also makes newly created controllers visible in the running
		// rows before a later sweep can classify them.
		freshDecision, err := recheckAndStopSSHOrphanProcess(
			ctx, client, store, resolvedRoot, proc,
			sessionID, claimed, tainted, acquireTaskFence,
		)
		if err != nil {
			report.Failed++
			log.Warn("ssh orphan sweep: final recheck or remote stop failed",
				zap.String("executor_id", executorID), zap.Error(err))
			continue
		}
		if freshDecision.Verdict == sshOrphanPreserve {
			report.Preserved++
			continue
		}
		report.Stopped++
	}
	return nil
}

func recheckAndStopSSHOrphanProcess(
	ctx context.Context,
	client *ssh.Client,
	store sshOrphanSweepStore,
	resolvedRoot string,
	proc sshOrphanProcessRecord,
	sessionID string,
	claimed bool,
	tainted bool,
	acquireTaskFence func(taskID string) func(),
) (sshOrphanDecision, error) {
	if acquireTaskFence != nil {
		if release := acquireTaskFence(proc.TaskID); release != nil {
			defer release()
		}
	}

	freshTaskCtx, err := loadSSHOrphanTaskContextFresh(ctx, store, proc.TaskID)
	if err != nil {
		return sshOrphanDecision{}, fmt.Errorf("recheck task state: %w", err)
	}
	freshDecision := decideSSHOrphanProcess(proc.PID, sessionID, claimed, tainted, freshTaskCtx)
	if freshDecision.Verdict == sshOrphanPreserve {
		return freshDecision, nil
	}
	if err := stopSSHOrphanProcess(ctx, client, resolvedRoot, proc, claimed, sessionID); err != nil {
		return freshDecision, fmt.Errorf("stop remote process: %w", err)
	}
	return freshDecision, nil
}

// loadSSHOrphanTaskContext reads a task, its sessions, and its
// executors_running rows once per sweep, caching by task ID. A task unknown
// to Kandev is cached as a context with a nil Task rather than an error, so
// the decision function can preserve on unknown-task without special-casing
// the repository's not-found sentinel.
func loadSSHOrphanTaskContext(
	ctx context.Context,
	store sshOrphanSweepStore,
	cache map[string]*sshOrphanTaskContext,
	taskID string,
) (*sshOrphanTaskContext, error) {
	if cached, ok := cache[taskID]; ok {
		return cached, nil
	}
	taskCtx, err := loadSSHOrphanTaskContextFresh(ctx, store, taskID)
	if err != nil {
		return nil, err
	}
	cache[taskID] = taskCtx
	return taskCtx, nil
}

// loadSSHOrphanTaskContextFresh reads a task, its sessions, and its
// executors_running rows directly from store, bypassing any per-sweep cache.
// Used both to populate loadSSHOrphanTaskContext's cache and, uncached, for
// the immediately-pre-stop recheck in sweepSSHExecutorOrphansUnderRoot, which
// must observe state at the instant of the stop rather than the sweep's
// earlier cached snapshot.
func loadSSHOrphanTaskContextFresh(
	ctx context.Context,
	store sshOrphanSweepStore,
	taskID string,
) (*sshOrphanTaskContext, error) {
	task, err := store.GetTask(ctx, taskID)
	if err != nil {
		if errors.Is(err, repoerrors.ErrTaskNotFound) {
			return &sshOrphanTaskContext{}, nil
		}
		return nil, err
	}
	sessions, err := store.ListTaskSessions(ctx, taskID)
	if err != nil {
		return nil, err
	}
	running, err := store.ListExecutorsRunningByTaskID(ctx, taskID)
	if err != nil {
		return nil, err
	}
	return &sshOrphanTaskContext{Task: task, Sessions: sessions, Running: running}, nil
}

// decideSSHOrphanProcess implements AC-EXECUTORS-SSH-EXECUTOR-001.14 and .15.
// Every branch that cannot prove the process is safe to stop preserves it:
// an unknown task, an executors_running row for the pid, a pidfile claim
// naming a session the task does not have, a non-terminal attributed
// session, or a non-terminal session among an unclaimed process's task.
func decideSSHOrphanProcess(
	pid int,
	claimedSessionID string,
	claimed bool,
	tainted bool,
	taskCtx *sshOrphanTaskContext,
) sshOrphanDecision {
	if tainted {
		return sshOrphanDecision{
			Verdict: sshOrphanPreserve,
			Reason:  "pidfile read for this task was unreadable or invalid",
		}
	}
	if taskCtx.Task == nil {
		return sshOrphanDecision{
			Verdict: sshOrphanPreserve,
			Reason:  "task is unknown to this Kandev database",
		}
	}
	if sshOrphanRunningRowBlocksStop(pid, taskCtx.Running) {
		return sshOrphanDecision{
			Verdict: sshOrphanPreserve,
			Reason:  "an executors_running row tracks this pid",
		}
	}
	if claimed {
		session := findSSHOrphanSession(taskCtx.Sessions, claimedSessionID)
		if session == nil {
			return sshOrphanDecision{
				Verdict:   sshOrphanPreserve,
				Reason:    "pidfile names a session this task does not have",
				SessionID: claimedSessionID,
			}
		}
		if !isTerminalSSHOrphanSessionState(session.State) {
			return sshOrphanDecision{
				Verdict:   sshOrphanPreserve,
				Reason:    "attributed session is not terminal",
				SessionID: claimedSessionID,
			}
		}
		return sshOrphanDecision{
			Verdict:   sshOrphanStop,
			Reason:    "attributed session is terminal",
			SessionID: claimedSessionID,
		}
	}
	if taskCtx.Task.ArchivedAt != nil {
		return sshOrphanDecision{Verdict: sshOrphanStop, Reason: "unclaimed process's task is archived"}
	}
	if allSSHOrphanSessionsTerminal(taskCtx.Sessions) {
		return sshOrphanDecision{Verdict: sshOrphanStop, Reason: "unclaimed process's task has only terminal sessions"}
	}
	return sshOrphanDecision{Verdict: sshOrphanPreserve, Reason: "unclaimed process's task has a non-terminal session"}
}

func isTerminalSSHOrphanSessionState(state models.TaskSessionState) bool {
	switch state {
	case models.TaskSessionStateCompleted, models.TaskSessionStateFailed, models.TaskSessionStateCancelled:
		return true
	default:
		return false
	}
}

func allSSHOrphanSessionsTerminal(sessions []*models.TaskSession) bool {
	for _, session := range sessions {
		if session == nil {
			continue
		}
		if !isTerminalSSHOrphanSessionState(session.State) {
			return false
		}
	}
	return true
}

func findSSHOrphanSession(sessions []*models.TaskSession, id string) *models.TaskSession {
	for _, session := range sessions {
		if session != nil && session.ID == id {
			return session
		}
	}
	return nil
}

// sshOrphanRunningRowBlocksStop implements the executors_running safety net:
// any row claiming this pid blocks the stop. Its session can be terminal
// while the tracked runtime still provides workspace services.
func sshOrphanRunningRowBlocksStop(pid int, rows []*models.ExecutorRunning) bool {
	for _, row := range rows {
		if row == nil || row.PID != pid {
			continue
		}
		return true
	}
	return false
}

// sshOrphanAttributeSession implements the ownership rule: a pidfile that
// names the pid attributes the process to that session; otherwise the
// process is attributed to its task only.
func sshOrphanAttributeSession(inv sshOrphanInventory, proc sshOrphanProcessRecord) (sessionID string, claimed bool) {
	claims, ok := inv.pidfilesByTask[proc.TaskDir]
	if !ok {
		return "", false
	}
	sessionID, claimed = claims[proc.PID]
	return sessionID, claimed
}

// sshOrphanInventoryCommand lists every process under resolvedRoot/tasks
// whose command line names the agentctl binary and a --workdir under a
// task-<id> directory, then reads every session pidfile under the same
// root, all in one round trip so the process table and the pidfiles reflect
// roughly the same instant. It deliberately runs without `set -e`: a single
// unreadable pidfile must not abort the rest of the survey, and callers
// treat unparsable pidfile content as a tainted task rather than a script
// failure. An explicit POSIX shell keeps unmatched globs safe when the remote
// account's login shell is zsh with NOMATCH enabled.
//
//nolint:dupword // shell branches contain repeated `done` tokens.
func sshOrphanInventoryCommand(resolvedRoot string) string {
	root := strings.TrimSuffix(resolvedRoot, "/") + "/tasks"
	script := "ROOT=" + shellQuote(root) + `
ps -eo pid=,ppid=,command= 2>/dev/null | while read -r pid ppid command; do
  case "$command" in
    *agentctl*"--workdir "*"$ROOT/task-"*)
      printf 'PROC\t%s\t%s\t%s\n' "$pid" "$ppid" "$command"
      ;;
  esac
done
for taskDir in "$ROOT"/task-*/; do
  [ -d "$taskDir" ] || continue
  taskName=$(basename "$taskDir")
  for pidFile in "$taskDir".kandev/sessions/*/agentctl.pid; do
    [ -f "$pidFile" ] || continue
    sessionDir=$(dirname "$pidFile")
    sessionID=$(basename "$sessionDir")
    pidValue=$(cat "$pidFile" 2>/dev/null | tr -d '[:space:]')
    printf 'PIDFILE\t%s\t%s\t%s\n' "$taskName" "$sessionID" "$pidValue"
  done
done
`
	return "sh -c " + shellQuote(script)
}

// parseSSHOrphanInventory parses sshOrphanInventoryCommand's output. Any line
// that does not match the expected shape is skipped rather than treated as
// an error — a corrupt PROC line yields one fewer discovered process, never
// a false attribution.
func parseSSHOrphanInventory(output, resolvedRoot string) sshOrphanInventory {
	inv := sshOrphanInventory{
		pidfilesByTask: map[string]map[int]string{},
		taintedTasks:   map[string]bool{},
	}
	taskOf := sshOrphanTaskResolver(resolvedRoot)
	for _, line := range strings.Split(output, "\n") {
		fields := strings.SplitN(strings.TrimRight(line, "\r"), "\t", 4)
		switch fields[0] {
		case "PROC":
			parseSSHOrphanProcLine(&inv, taskOf, fields)
		case "PIDFILE":
			parseSSHOrphanPidfileLine(&inv, fields)
		}
	}
	return inv
}

// sshOrphanTaskResolver maps an agentctl command line to the task directory
// name and task ID its --workdir names under resolvedRoot/tasks.
func sshOrphanTaskResolver(resolvedRoot string) func(command string) (string, string, bool) {
	if isWindowsRemotePath(resolvedRoot) {
		tasksRoot := joinWindowsRemotePath(resolvedRoot, "tasks")
		return func(command string) (string, string, bool) {
			workdir, ok := windowsAgentctlWorkdir(command)
			if !ok {
				return "", "", false
			}
			return sshWindowsOrphanTaskIDFromWorkdir(tasksRoot, workdir)
		}
	}
	root := strings.TrimSuffix(resolvedRoot, "/") + "/tasks"
	return func(command string) (string, string, bool) {
		workdir, ok := remoteCommandLineFlagValue(command, "--workdir")
		if !ok {
			return "", "", false
		}
		return sshOrphanTaskIDFromWorkdir(root, workdir)
	}
}

func parseSSHOrphanProcLine(inv *sshOrphanInventory, taskOf func(string) (string, string, bool), fields []string) {
	if len(fields) != 4 {
		return
	}
	pid, err := strconv.Atoi(strings.TrimSpace(fields[1]))
	if err != nil || pid <= 0 {
		return
	}
	ppid, _ := strconv.Atoi(strings.TrimSpace(fields[2]))
	command := fields[3]
	// Re-check the "agentctl" substring here rather than trusting the remote
	// shell's own case-pattern filter alone — the same defense-in-depth this
	// package already applies in remoteAgentctlCommandLineMatches.
	if !strings.Contains(command, "agentctl") {
		return
	}
	taskDir, taskID, ok := taskOf(command)
	if !ok {
		return
	}
	inv.Processes = append(inv.Processes, sshOrphanProcessRecord{
		PID: pid, PPID: ppid, TaskDir: taskDir, TaskID: taskID,
	})
}

func parseSSHOrphanPidfileLine(inv *sshOrphanInventory, fields []string) {
	if len(fields) != 4 {
		return
	}
	taskDir := strings.TrimSpace(fields[1])
	sessionID := strings.TrimSpace(fields[2])
	if taskDir == "" || sessionID == "" {
		return
	}
	pid, err := strconv.Atoi(strings.TrimSpace(fields[3]))
	if err != nil || pid <= 0 {
		inv.taintedTasks[taskDir] = true
		return
	}
	claims := inv.pidfilesByTask[taskDir]
	if claims == nil {
		claims = map[int]string{}
		inv.pidfilesByTask[taskDir] = claims
	}
	claims[pid] = sessionID
}

// remoteCommandLineFlagValue extracts the value of flag from a `ps` command
// line, ending the value at the next whitespace. Unlike
// commandLineHasFlagValue (which only confirms a known value is present),
// this is used when the value itself is not known in advance.
func remoteCommandLineFlagValue(line, flag string) (string, bool) {
	for _, sep := range []string{" ", "="} {
		needle := flag + sep
		idx := strings.Index(line, needle)
		if idx < 0 {
			continue
		}
		rest := line[idx+len(needle):]
		end := strings.IndexAny(rest, " \t")
		if end < 0 {
			end = len(rest)
		}
		if value := rest[:end]; value != "" {
			return value, true
		}
	}
	return "", false
}

// sshOrphanTaskIDFromWorkdir requires workdir to be exactly
// "<root>/task-<id>" with no further path segments — a subdirectory of a
// task dir is not a task's own agentctl workdir and is ignored, matching
// startRemoteAgentctl's launch-time contract that --workdir is always the
// task dir itself.
func sshOrphanTaskIDFromWorkdir(root, workdir string) (taskDir, taskID string, ok bool) {
	prefix := root + "/task-"
	if !strings.HasPrefix(workdir, prefix) {
		return "", "", false
	}
	id := strings.TrimPrefix(workdir, prefix)
	if id == "" || strings.ContainsAny(id, "/ \t") {
		return "", "", false
	}
	return "task-" + id, id, true
}

// stopSSHOrphanProcess runs the stop ladder for one confirmed orphan.
// sessionDir is only populated (and only then removed) when a pidfile
// attributed the process to a session; the task directory is never touched.
// taskDirPath is the exact --workdir value the inventory observed for this
// pid, passed through so the stop script can re-check the pid's identity
// immediately before signalling it (see sshOrphanStopCommand).
func stopSSHOrphanProcess(
	ctx context.Context,
	client *ssh.Client,
	resolvedRoot string,
	proc sshOrphanProcessRecord,
	pidfileAttributed bool,
	sessionID string,
) error {
	if isWindowsRemotePath(resolvedRoot) {
		taskDirPath := joinWindowsRemotePath(resolvedRoot, "tasks", proc.TaskDir)
		var sessionDir string
		if pidfileAttributed && sessionID != "" {
			sessionDir = joinWindowsRemotePath(taskDirPath, ".kandev", "sessions", sessionID)
		}
		return runWindowsStopScript(ctx, client, remoteWindowsOrphanStopScript(proc.PID, taskDirPath, sessionDir))
	}
	taskDirPath := strings.TrimSuffix(resolvedRoot, "/") + "/tasks/" + proc.TaskDir
	var sessionDir string
	if pidfileAttributed && sessionID != "" {
		sessionDir = taskDirPath + "/.kandev/sessions/" + sessionID
	}
	_, _, err := runSSHCommand(ctx, client, sshOrphanStopCommand(proc.PID, taskDirPath, sessionDir))
	return err
}

// sshOrphanSessionDirCleanupCommand returns the shell snippet that removes
// sessionDir only when doing so cannot delete a newer claim: no live
// agentctl currently matches $TASKDIR (a resume's remote launch backgrounds
// its new agentctl, via nohup, before it writes that process's own
// agentctl.pid — see startRemoteAgentctlOnPort — so an absent or momentarily
// empty pidfile does not by itself prove nothing has claimed the directory
// since the inventory snapshot; re-checking for a live match closes that
// window), its agentctl.pid is absent (nothing has claimed the directory
// since), or the pidfile still names $TARGET_PID — the same process this
// script just stopped. A pidfile naming a different pid means a fresh
// agentctl launch has already claimed this session directory since the
// inventory snapshot was taken (Review Round 2, R2-F2 part 2); removing it
// then would delete state out from under that live, unrelated process, so
// the directory is left alone instead. Every check runs inside this same
// shell snippet, atomically with the removal it gates, so there is no
// separate round trip between checking and removing for a resume to race
// into. NEEDLE and TASKDIR are the same values sshOrphanStopCommand's own
// pre-signal identity recheck already validated, including NEEDLE's
// deliberate trailing space guarding the word boundary when --workdir is
// the last token on the command line (the common case: see the launch
// command in startRemoteAgentctlOnPort).
//
//nolint:dupword // shell branches contain repeated `fi` tokens.
func sshOrphanSessionDirCleanupCommand(sessionDir string) string {
	pidFile := strings.TrimSuffix(sessionDir, "/") + "/agentctl.pid"
	remove := removeRemoteDirCommand(sessionDir)
	return fmt.Sprintf(`SESSION_PIDFILE=%[1]s
if ps -eo command= 2>/dev/null | sed 's/$/ /' | grep -F -- "agentctl" | grep -qF -- "$NEEDLE"; then
  echo "orphan sweep: a live agentctl now matches $TASKDIR; leaving session dir" >&2
elif [ ! -f "$SESSION_PIDFILE" ]; then
  %[2]s
else
  SESSION_PID=$(cat "$SESSION_PIDFILE" 2>/dev/null | tr -d '[:space:]')
  if [ -z "$SESSION_PID" ] || [ "$SESSION_PID" = "$TARGET_PID" ]; then
    %[2]s
  else
    echo "orphan sweep: session dir now belongs to pid $SESSION_PID, not $TARGET_PID; leaving it" >&2
  fi
fi`, shellQuote(pidFile), remove)
}

// sshOrphanStopCommand implements AC-EXECUTORS-SSH-EXECUTOR-001.16: SIGTERM,
// a bounded grace period, then SIGKILL of pid together with the process
// groups of pid's direct children (captured before signalling, since
// agentctl's own children run in their own group — see procattr_unix.go —
// and a SIGKILL of agentctl alone would strand them). Children are only
// signalled when SIGKILL is actually needed, mirroring the AC's wording.
// sessionDir, when non-empty, is removed only after the pid is confirmed
// gone, and only when sshOrphanSessionDirCleanupCommand's pidfile-identity
// check still allows it. A second bounded wait permits SIGKILL delivery.
// The final liveness check treats a zombie (STAT
// starting with Z) as gone too: kill(2) still reports success for an
// unreaped zombie, and this sweep is not the process's parent, so it can
// never be the one to reap it.
//
// Before any signal, the script re-reads the pid's own command line (the
// same ps -p/proc fallback remoteProcessCommandLineCommand uses for the
// persisted-executors_running identity check) and confirms it still names
// agentctl with --workdir taskDirPath at a word boundary, mirroring
// commandLineHasFlagValue's exact-value contract. The time between the
// inventory snapshot and this stop command is a real window for the pid to
// have exited and been reused by an unrelated process on a busy host; a
// confirmed mismatch is a no-op (exit 0, nothing signalled, nothing
// cleaned up) rather than a best-effort skip, so a reused pid is never
// killed on stale evidence. A pid that cannot be read at all (already
// exited, or the identity probe itself is inconclusive) falls through to
// the existing kill ladder unchanged, since signalling an absent pid was
// always harmless.
//
//nolint:dupword // shell branches contain repeated `fi` tokens.
func sshOrphanStopCommand(pid int, taskDirPath, sessionDir string) string {
	cleanup := boolStringTrue
	if sessionDir != "" {
		cleanup = sshOrphanSessionDirCleanupCommand(sessionDir)
	}
	return fmt.Sprintf(`TARGET_PID=%[1]d
TASKDIR=%[2]s
NEEDLE="--workdir $TASKDIR "
CURRENT_CMD=$(
%[3]s
)
if [ $? -eq 0 ]; then
  # NEEDLE's trailing space is the word-boundary guard (so "$TASKDIR" can't
  # match a longer sibling path); the space appended to "$CURRENT_CMD" below
  # is a second, independent guard so that still matches when --workdir is
  # the last token on the line (the common case — see the launch command in
  # startRemoteAgentctlOnPort). Simplifying either one away silently breaks
  # the other's boundary check.
  case "$CURRENT_CMD " in
    *agentctl*"$NEEDLE"*) ;;
    *)
      echo "orphan sweep: pid $TARGET_PID no longer matches agentctl --workdir $TASKDIR; skipping" >&2
      exit 0
      ;;
  esac
fi
CHILDREN=$(ps -eo pid=,ppid= 2>/dev/null | while read -r cpid cppid; do
  [ "$cppid" = "$TARGET_PID" ] && echo "$cpid"
done)
if kill "$TARGET_PID" 2>/dev/null; then
  attempt=0
  while kill -0 "$TARGET_PID" 2>/dev/null && [ "$attempt" -lt %[4]d ]; do
    sleep 0.1
    attempt=$((attempt + 1))
  done
fi
if kill -0 "$TARGET_PID" 2>/dev/null; then
  kill -9 "$TARGET_PID" 2>/dev/null || true
  # Fed through printf+read rather than an unquoted "for cpid in $CHILDREN":
  # this script's interpreter is the remote account's login shell (see
  # WrapLoginShell / sshShellForRemote), zsh by default on macOS, and zsh
  # does not word-split an unquoted expansion the way sh/bash/dash do — a
  # multi-line $CHILDREN would collapse into a single bogus argument there,
  # leaving every child but the first process group unsignalled.
  # No "--" before "-$cpid": dash's kill builtin (the /bin/sh on most Linux
  # remotes) does not recognize "--" as an end-of-options marker and rejects
  # the whole invocation ("Illegal number: -"); cpid is always a bare digit
  # string from ps, so "-$cpid" can never be mistaken for another option.
  printf '%%s\n' "$CHILDREN" | while read -r cpid; do
    [ -n "$cpid" ] || continue
    kill -9 -$cpid 2>/dev/null || true
  done
fi
attempt=0
while kill -0 "$TARGET_PID" 2>/dev/null; do
  STATE=$(ps -o stat= -p "$TARGET_PID" 2>/dev/null | tr -d ' ')
  case "$STATE" in
    Z*|"") break ;;
  esac
  if [ "$attempt" -ge %[4]d ]; then
    echo "orphan sweep: remote agentctl pid %[1]d is still running" >&2
    exit 1
  fi
  sleep 0.1
  attempt=$((attempt + 1))
done
%[5]s`, pid, shellQuote(taskDirPath), remoteProcessCommandLineCommand(pid), sshAgentctlStopPollAttempts, cleanup)
}
