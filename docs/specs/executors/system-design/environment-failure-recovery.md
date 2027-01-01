---
status: draft
system: executors
requirements:
  - REQ-EXECUTORS-ENVIRONMENT-RECOVERY-001
  - REQ-EXECUTORS-ENVIRONMENT-RECOVERY-002
  - REQ-EXECUTORS-ENVIRONMENT-RECOVERY-003
---

# Environment failure recovery System Design

## Purpose and boundaries

This design extends the launch and proposal paths in
[Remote environment setup](environment-setup.md). That document keeps ownership
of revisions, approval, clean checks and activation.

## Requirement mapping

| Requirement | Design section |
| --- | --- |
| `REQ-EXECUTORS-ENVIRONMENT-RECOVERY-001` | [Required steps](#required-steps), [Script termination](#script-termination), [Kubernetes first-launch rollback and reset](#kubernetes-first-launch-rollback-and-reset), [Setup stage](#setup-stage) |
| `REQ-EXECUTORS-ENVIRONMENT-RECOVERY-002` | [Step result](#step-result), [Frontend](#frontend), [Script links](#script-links), [Kubernetes first-launch rollback and reset](#kubernetes-first-launch-rollback-and-reset) |
| `REQ-EXECUTORS-ENVIRONMENT-RECOVERY-003` | [Agent context](#agent-context), [Proposals from ordinary tasks](#proposals-from-ordinary-tasks), [Prepare script proposals](#prepare-script-proposals) |

## Components and responsibilities

| Component | Responsibility |
| --- | --- |
| Lifecycle prepare paths (`executor_sprites_operations.go`, `executor_ssh_scripts.go`, `executor_kubernetes_bootstrap.go`, `container.go`) | Run the script, then the required steps after a failure |
| `executor_kubernetes_environment.go`, `executor_kubernetes.go` | Clear only provisional Kubernetes inventory after confirmed first-launch rollback |
| `default_scripts.go` | **New** required-steps script for each executor type |
| `environment_setup_stage.go` | Warn after a shared script failure unless checks are strict |
| `manager_startup.go` | Add the failure note to the first prompt |
| `internal/environmentsetup` | Authorize, merge and store proposals from ordinary tasks |
| `mcp/server`, `mcp/handlers` | **New** read tool; existing proposal tool |
| `prepare-progress.tsx`, `last-agent-error-notice.tsx` | Present one result |

## Control flow

### Required steps

`RequiredPrepareScript(executorType)` returns the current default script without
`repository.setup_script` and optional tool installation. It resolves through
the same script engine and providers as the prepare script, followed by the
existing branch checkout postlude. Docker required steps first verify that the
workspace has a valid `HEAD`; an incomplete `.git` directory fails instead of
being treated as a reusable checkout.

1. Run the profile's prepare script as today.
2. On success, continue. No extra command runs.
3. On a nonzero exit or script timeout, record the failure and confirm
   [termination](#script-termination). Then run the required steps with a separate three-minute limit, inside the five-minute launch
   allowance that `AgentLaunchTimeout` adds to the script limit.
4. If they pass, record a warning on the prepare step and continue.
5. If they fail, return their error and roll the environment back as today.

Cancellation of the launch context and transport errors are not script failures.
They stop the script as described below and never run the required steps. Recovery uses the exit result, never output matching.

Agent installation runs in a subshell from `$HOME`, both in the defaults and in
the required steps. Repository tool configuration therefore does not apply.
Stored copies of a default script keep their text and reach the same result
through step 3. The controller start checks agentctl health first, because the
failed script may have started it.

Shell error handling remains executor-specific. The generic runner uses `-c`
without adding errexit for Sprites and Kubernetes; Docker keeps `sh -c` for its
prepare, required and durable scripts. Their default managed scripts retain
their explicit errexit settings, while saved custom scripts keep the behavior
they had before the runner was added. POSIX SSH passes `-e -c` to its child
shell because the login-shell wrapper enables errexit. Windows SSH uses its
PowerShell runner.

Shared and repository setup-stage scripts run with `sh -e -c`. They previously
ran inline inside a `set -eu` wrapper, so a failed command still fails the
step. Ordinary launches record the warning and continue; strict candidate
checks fail. Docker required setup reuses a workspace only when Git can verify
`HEAD`; it fails when an existing `.git` directory has no valid `HEAD`.
Nonstandard Docker checkout options continue through the generated default
prepare script.

| Executor | Failure today | Change |
| --- | --- | --- |
| Sprites 1 and 2 | Launch stops | Second command over the same transport |
| SSH, POSIX and Windows | Launch stops | Second command; checkout verification and agent preflight remain |
| Kubernetes | Launch stops | Second exec; `/opt/kandev/prepared` is written after either path |
| Docker, Remote Docker | Continues without required steps or a visible warning | Entrypoint runs the required steps and writes the result |
| Plugin | No prepare script | Setup stage only |

The Docker entrypoint writes the exit status and bounded output to a file that
only the container user can read. The lifecycle manager reads it through agentctl
after the health check. Failed required steps exit the container, also when
durable state is required. A successful recovery then runs the unchanged durable
state script.

### Script termination

A returned timeout does not prove that a remote script stopped. Today a cancelled
SSH command only sends `SIGTERM`, and a closed exec stream can leave the process
running. Two small shell programs, shared by all POSIX transports, own this:

**Runner.** It receives a private state directory, a time limit and the script
command.

1. It installs its cancel handler, then starts the command as the leader of a new
   process group with `setsid`, or `perl` with `POSIX::setsid`, or shell job
   control, in that order.
2. It checks that the process leads its own group before it trusts the group. If
   not, it stops the process and exits before the script runs. For shell job
   control it first proves with a short probe process that `set -m` gives each job
   its own group. The script waits at a start gate until the group is verified.
3. It records the group and the leader's start identity in the state directory.
4. On a nonzero exit, its time limit or a cancel, it sends `TERM` to the group,
   waits two seconds, then sends `KILL` until no live member remains. Only then it
   writes `stopped`. A child can still write before that point, never after it.
5. It exits with the script's status. On success it stops nothing, so services
   that the script started keep running, and it removes the state directory.

**Confirm command.** After every result other than success, the backend runs it as
a new command with a 15-second limit. It accepts `stopped`, or stops the recorded
group itself when the start identity still matches. Exit zero means confirmed. Its
output says whether the script timed out, as a whole line
`kandev-script-timeout`. Text around that line, such as a login banner, is ignored.
The launch never reads this from script output. The backend waits 15 seconds longer than the script limit before it gives
up on the runner.

Signals use the form `kill -s KILL -- -<group>`, because `dash` rejects
`kill -KILL -- -<group>`.

| Transport | Mechanism |
| --- | --- |
| Sprites 1 and 2, Kubernetes, SSH on Linux and macOS | Runner and confirm command over separate commands |
| Docker, Remote Docker | Entrypoint calls both in place of plain `timeout` |
| Setup stage | Both run through agentctl, whose own limit is 15 seconds longer |
| SSH on Windows | A runner holds a Job Object that ends its members when the handle closes. It clears that limit on success. The confirm command ends the runner when its start identity matches, which closes the handle |

An agent controller that a failed script started in the group stops too, and the
required steps start it again. A process that the script moved to its own session,
such as a database service, is not tracked.

If the confirm command does not return zero, the launch fails with
`environment_script_not_stopped` and no required step runs. The error also keeps the
safe form of the failure that came before it, so the user sees the first cause.
Rollback removes the sandbox, container or pod. On SSH it keeps the task directory, because a process
can still write there, and retains a cleanup error. See
[SSH task directory marker](#ssh-task-directory-marker). Cancellation by the user uses
the confirm command on a context that survives the cancellation. The added time
stays inside the five-minute launch allowance.

#### Sprites command delivery

Sprites 2 rejects a command argument of about 8 KiB or more with HTTP 400
`invalid_argv`, before the command starts. The runner and a resolved prepare
script exceed that together. For both Sprites generations the backend therefore
uploads each runner command as a private launcher file, described in
[Private launcher files](sprite-runtime.md#private-launcher-files), and executes
a short command that reads it. The confirm command stays inline because its size
is fixed and it carries no environment values. The required-steps file is
uploaded only after a script failure.

A failed upload means that the script never started. The launch stops with the
transfer error, without a confirm command and without required steps.

### Kubernetes first-launch rollback and reset

The first task launch may persist provisional Kubernetes inventory before it
creates its Pod and managed PVC. If the launch then fails, the release callback
clears only that launch's provisional metadata after rollback confirms the
created Pod and managed PVC are gone. It is not installed for a record with
prior metadata, secret references, a prior execution, a recorded Pod, Sandbox
mode, or an externally supplied claim. If a delete or confirmation fails, the
record remains so cleanup cannot be mistaken for success. A later launch can
then provision a fresh Pod instead of rejecting an incomplete retained record.

An existing failed task environment with Kubernetes workload metadata exposes
Reset Environment. The reset path refuses while an owning task session is
starting or running, validates the recorded environment owner and resource
identity, and retains the record when teardown is refused or fails. Missing
control-secret references do not bypass workload identity checks or prevent
deletion of the exact recorded failed Pod and managed PVC. Externally supplied
claims and Sandbox volumes follow their existing retention rules.

### SSH task directory marker

An SSH task directory outlives a failed launch, so a retry must not reuse it while
an old script can write there. Before each script, the backend creates a marker
beside the directory, `<task directory>.kandev-environment-script-stop-unconfirmed`,
with the state directory of every runner that the launch can start. It removes the
marker only after each script is confirmed stopped.

A launch that finds a marker recovers it:

1. If this backend still runs a listed runner, the launch fails as still running.
2. Otherwise it runs the confirm command for each listed state directory. A missing
   state directory counts as stopped, because the runner removes it on success.
3. When all are confirmed, it removes the marker and continues. Otherwise it keeps
   the directory and refuses the retry.

State directories must match the exact generated name before they are used. An
empty or changed marker blocks the retry.

### Setup stage

Each script must be confirmed stopped before the next one or the agent starts. A
failed or timed-out shared script becomes a step warning, and repository
scripts still run while time remains. `RunChecks` keeps repository scripts and
repository checks strict. A failed prepare script appears as a warning for
ordinary launches and Verify again. Only a candidate check that carries the
proposed prepare script fails on its prepare warning.

### Step result

`PrepareStep` gains `exit_code` (optional integer). The prepare step sets `kind`
to `prepare_script`. Setup steps keep `environment_setup_kind` and
`environment_setup_repository_id`, which already reach events and metadata.
Together these fields identify the script. `warning` marks a script failure that did
not stop the launch, and `warning_detail` holds its output. Launches keep the
last 32 KiB after `SanitizeCredentialsUnbounded`, and events and session metadata
carry the same value. A stopped launch copies the failed step's output into the
existing launch error details. Older records without these fields still render.

### Agent context

When the launch that created the environment has script warnings, the first prompt
receives one system block. It states the number of failed steps and names them
with their exit status, up to 50 names. A line states how many are omitted. The
first five also carry 2 KiB of output each. Output is stripped of system tags
and labelled as untrusted command output. When the session has the setup
capability, the block names the tools below and states that the read tool
returns the output of all failed steps. It also states that every change,
including one to `prepare_script`, needs user approval. Resumed and joined
sessions receive no block.

### Proposals from ordinary tasks

`EnvironmentSetupSessionAuthorized` also returns true for a session of a
non-ephemeral board task whose environment uses an eligible remote profile.
`resolveTaskSessionMCPProfile` then grants `CapabilityEnvironmentSetup`. Other
surfaces return before this point. Every call repeats the check and takes the
profile from the task environment, never from tool input.

The launch that creates an environment selects its tools before the environment
record exists. For that launch only, the grant uses the executor profile that the
backend selected for the session, with the same eligibility rules. A session that
joins or inherits an environment never uses this rule. Tool calls always need the
saved environment record, so an early grant alone gives no access.

`get_environment_setup_kandev` has no input. It returns the shared script, the
entries of the task's repositories, required secret names, a count of other
entries, every failed step of this environment with 2 KiB of output, and the profile's prepare script
with its placeholders unresolved.

`propose_environment_setup_kandev` gains an optional `prepare_script` and otherwise
keeps its input. For an ordinary task the
service:

1. Refuses with `run_active`, `check_running` or `proposal_open` when a setup
   run, a check or another session's open revision exists. A session may replace
   its own proposal.
2. Requires an entry for every task repository and rejects others. A proposal
   with only `prepare_script` keeps all saved entries.
3. Copies the saved entries, secret names and bindings of other repositories into
   the new revision, so approval shows and activates a complete setup.
4. Applies the existing secret-value check with the session's variables.

The service records the active revision ID used for this merge. The insert
transaction first locks the profile row and compares that ID with the current
active revision before it writes anything. If it changed, the service reads the
new revision, rebuilds the merge, and retries up to three times. If all attempts
conflict, it returns `revision_changed` and saves nothing. A missing active
revision is compared as an empty ID, so a revision activated between the read and
the insert also triggers a retry. The setup-run prepare-script-only proposal
uses the same compare-and-retry rule because it copies saved setup entries and
bindings into its candidate. Creating a run or a check takes the profile lock,
so these checks share the same serialization boundary on SQLite and PostgreSQL.

An open proposal does not block a user who starts a setup run. The proposal stays
open until the run submits its own, which replaces it. A proposal whose check is
running is not replaced.

The capability belongs to one session. Subtasks and copied tasks do not inherit
it. Each qualifies only through its own environment and the rule above.

### Prepare script proposals

Setup tasks and ordinary tasks use the same path:

1. The proposal stores the new text and the profile's current text as its base.
   An omitted field means no change. An empty script is refused, because the
   agent has no need to clear it. Existing script size and secret-value checks
   apply. The revision digest covers both texts.
2. The review shows a diff between base and proposal. It is the first tab, or the
   only content when nothing else changes.
   Approval requires the existing permission to edit the profile.
3. The candidate check launches with the proposed text instead of the profile's.
   The script must exit with zero. Required steps do not hide its failure.
   Active launches, Verify again and agents-only checks use the profile's current
   prepare script. Only a candidate plan carries the revision's proposed text.
   A failed prepare script in Verify again is a warning; the proposed candidate
   remains strict.
4. `ActivateEnvironmentSetupRevision` compares the profile's text with the base
   and writes the new text in the transaction that activates the revision. A
   difference returns `prepare_script_changed` and activates nothing. The locked
   profile read includes `prepare_script`. A profile edit therefore commits
   before the comparison or waits for the activation. An error after either write
   rolls back the profile and the revision together. Approval makes the same
   comparison first, so a stale proposal does not start a check. The revision
   becomes `failed`, because its base cannot match again. The session is told to
   read the current script and propose again.

If the current prepare script contains a literal secret value, or text that
credential redaction would change, the read tool withholds the whole script and
says so. A replacement is refused with that reason. The tool never returns a
partly redacted script, because an agent could propose the redacted text back. Manual revisions and
proposals started from an earlier version never carry a prepare script. The
revision history keeps the base text, so a user can compare and restore it by
hand. The profile page sends `prepare_script` only when the user edited it, so an
open page cannot undo an approved change. New environments use the new script;
existing ones do not run it.

## Persistence

`executor_environment_setup_revisions` gains `source_task_id` and
`source_session_id`, both `TEXT NOT NULL DEFAULT ''`, on SQLite and PostgreSQL.
Request changes and check failures use the run's session when `run_id` is set and
the source session otherwise. The table also gains nullable `prepare_script` and
`base_prepare_script`, where null means no change.
`initEnvironmentSetupSchema` owns all four columns as named migrations for both
databases. Existing rows read as null and empty values. When that session is gone, the text stays on the
revision, as today.

## Frontend

`PrepareProgress` stays the only list of steps and opens the failed one. A script
warning adds one composer notice. Ask the agent to fix it queues a localized
user message through the existing message path, so the user sees what was sent. A
stopped launch renders its actions in the same block and suppresses the duplicate
startup notice. When that block covers every failed step, the header of the step
list is neutral ("Preparation steps"). Any other failed step keeps the error header. Retry setup uses the existing retry path. A new preparation result
replaces the earlier one.
The repair message asks the agent to change only the script identified by the
failed step, including shared and repository scripts.
The profile editor keeps the script text in its local save-contributor revision
after a successful save, while the API request omits `prepare_script` when that
text matches the current profile. This keeps the Save state settled without
allowing a stale page to overwrite a later script change.

### Script links

One helper builds the link from the step fields:

| Failed script | Destination on the profile page |
| --- | --- |
| Prepare | Existing discovery target `prepare-script` |
| Shared | New target `setup-script` with `setup_script=shared` |
| Repository | New target `setup-script` with `setup_script=<repository ID>` |

The page reads the parameter, opens the existing `SetupScriptEditor` on the active
revision and selects that script's tab. Closing the editor removes the parameter.
An ID that is absent from the active revision leaves the editor closed and shows a
notice at the saved setup. Two failed repositories give two links with their
names. The target map of the [profile tabs](profile-layout.md#profile-tabs)
assigns both targets to Environment. Before the tabs exist, the same links scroll
to their section.

A task with an open proposal shows the existing Environment setup tab through a
lookup by `source_task_id`. Phones use the existing panel destination.
The SSH profile editor requests its built-in default using the configured shell,
so Windows SSH shows its PowerShell template instead of the POSIX template.

## Failure and recovery

| Event | Outcome |
| --- | --- |
| Script fails, required steps pass | Warning, agent starts |
| Script and required steps fail | Launch stops with the required step's output |
| Script uses its whole time limit | Same rule; required steps have their own limit |
| Script cannot be confirmed stopped | `environment_script_not_stopped` with the earlier safe cause, launch stops |
| Sprites script upload fails | Transfer error, launch stops; the script never ran |
| User stops the task | Script stopped, launch cancelled, no required steps |
| Docker result file cannot be read | Agent starts; a warning says the result is unknown |
| Proposed prepare script fails its check | Profile unchanged, output returned to the session |
| Prepare script edited during review | `prepare_script_changed`; the agent can propose again |
| Proposal races a setup run | The run always starts; a proposal that commits after it is refused |

## Security

Output can contain text from a repository. It is bounded, sanitized and labelled
before an agent reads it. The new capability widens who can propose, not who can
approve: no MCP tool approves, checks or saves. This also holds for
`prepare_script`. Reading the setup never returns
secret values, bindings or scripts of repositories outside the task.

## Observability

Structured logs record the executor type, script kind, exit status, stop result, whether
required steps ran and their result. They omit script text and output.
A rejected Sprites command also logs its HTTP status, provider code and request ID.

The completed-preparation result of a stopped launch takes its duration from the
start time of the preparation, like a successful one. The time of the last
rollback step is not used.

## Related decisions

- [Start the agent when an environment script fails](../../../decisions/2026-12-30-continue-after-environment-script-failure.md)
- [Separate environment setup from executor bootstrap](../../../decisions/2026-12-22-remote-environment-setup-stage.md)

## Implementation plans

- [Resilient executor setup](../../../plans/resilient-executor-setup/plan.md)
- [Sprites hardening](../../../plans/sprites-hardening/plan.md)
