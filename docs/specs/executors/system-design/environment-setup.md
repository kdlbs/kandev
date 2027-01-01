---
status: current
system: executors
requirements:
  - REQ-EXECUTORS-ENVIRONMENT-SETUP-001
  - REQ-EXECUTORS-ENVIRONMENT-SETUP-002
  - REQ-EXECUTORS-ENVIRONMENT-SETUP-003
  - REQ-EXECUTORS-ENVIRONMENT-SETUP-004
  - REQ-EXECUTORS-ENVIRONMENT-SETUP-005
  - REQ-EXECUTORS-ENVIRONMENT-SETUP-006
  - REQ-EXECUTORS-ENVIRONMENT-SETUP-007
  - REQ-EXECUTORS-ENVIRONMENT-SETUP-008
---

# Remote environment setup System Design

## Purpose and boundaries

The executor system owns the environment setup record, its execution during
launch, and the evidence that it works. It uses these contracts without owning
them: task and session launch, the message queue, agent profiles, workflow steps,
the MCP profile resolver and secret storage.

`prepare_script` stays executor bootstrap. An approved proposal can replace it, as
[failure recovery](environment-failure-recovery.md#prepare-script-proposals)
defines. See the
[stage decision](../../../decisions/2026-12-22-remote-environment-setup-stage.md).

## Requirement mapping

| Requirement | Design section |
| --- | --- |
| `REQ-EXECUTORS-ENVIRONMENT-SETUP-001` | [Launch stage](#launch-stage), [Persistence](#persistence) |
| `REQ-EXECUTORS-ENVIRONMENT-SETUP-002` | [Setup run](#setup-run), [Frontend](#frontend), [Failure and recovery](#failure-and-recovery), [Security](#security) |
| `REQ-EXECUTORS-ENVIRONMENT-SETUP-003` | [Proposal and approval](#proposal-and-approval) |
| `REQ-EXECUTORS-ENVIRONMENT-SETUP-004` | [Clean check](#clean-check), [Failure and recovery](#failure-and-recovery) |
| `REQ-EXECUTORS-ENVIRONMENT-SETUP-005` | [Agent checks](#agent-checks) |
| `REQ-EXECUTORS-ENVIRONMENT-SETUP-006` | [Workflow readiness](#workflow-readiness) |
| `REQ-EXECUTORS-ENVIRONMENT-SETUP-007` | [Frontend](#frontend) |
| `REQ-EXECUTORS-ENVIRONMENT-SETUP-008` | [Capability availability](#capability-availability) |

## Components and responsibilities

New code is marked **new**. Other names exist today.

| Component | Responsibility |
| --- | --- |
| **new** `internal/environmentsetup` | Service, state transitions, check runner, HTTP handlers and events |
| Task SQLite/PostgreSQL repository | Tables below, and the transaction that also updates `executor_profiles` |
| `lifecycle.Manager` | **new** setup stage in `launchInternal`; **new** agent check on an execution |
| `orchestrator/executor` | Resolves the applicable setup into the launch request |
| `resolveTaskSessionMCPProfile` | Grants the setup capability |
| `mcp/server`, `mcp/handlers` | Registers and handles the proposal tool |
| Orchestrator `LaunchSession` | Starts setup tasks and prepares check environments |
| `DeleteTaskWithLifecycle` | Removes check tasks and their environments |
| Web settings, task and task-create components | Rendering through store hooks |

`environmentsetup` depends on small interfaces for launch, deletion, queueing
and checks. Backend composition supplies them. Lifecycle and orchestrator
packages do not import it.

Eligible profiles are those for which `models.IsRemoteExecutorType` is true,
except SSH hosts whose recorded operating system is Windows.

## Data and contracts

### Records

**Revision:** `id`, `executor_profile_id`, `run_id` (empty for manual edits),
`source` (`agent` or `manual`), `status`, `shared_script`, `repositories`,
`required_secrets`, `secret_bindings`, `summary`, `digest`, `approved_by`,
timestamps.

- `repositories` is a list of `{repository_id, base_branch, script,
  check_command}`.
- `required_secrets` is a list of `{key, purpose}`. `secret_bindings` holds
  `{key, secret_id}` and is set only by approval.
- `digest` is SHA-256 over a canonical encoding of scripts, repositories, checks
  and required secrets.
- `status` is `proposed`, `checking`, `failed`, `active`, `superseded` or
  `discarded`.

```text
proposed -> checking -> active -> superseded
   ^           |
   |           +-> failed      script or repository check failed
   +-----------+               stopped or interrupted
proposed | failed -> discarded  replaced by a newer proposal
```

A partial unique index permits one `active` revision and one open revision
(`proposed`, `checking`, `failed`) per profile. A retry of a `failed` revision
needs no edit and re-enters `checking` through a new approval.

**Run:** `id`, `executor_profile_id`, `workspace_id`, `task_id`, `session_id`,
`agent_profile_ids`, `created_by`, `status` (`starting`, `active`, `failed`,
`finished`, `cancelled`), `launch_error`, `cleanup_error`, timestamps. One
starting or active run per profile. The run is the only authority that links a
task to a profile for proposals. A session belonging to the exact ephemeral
setup task may submit while its run is starting and has no recorded session ID;
after a session ID is recorded, only that session may submit. Cancelled or
failed runs grant no proposal capability.

**Check:** `id`, `executor_profile_id`, `revision_id` (nullable), `kind`
(`candidate`, `verify`, `agents`), `status` (`running`, `passed`, `failed`,
`cancelled`, `interrupted`), `task_id`, `steps`, `cleanup_error`, timestamps. One
running check per profile. Step output keeps the last 32 KiB.

**Agent result:** key `(executor_profile_id, agent_profile_id)`; `installed`,
`signed_in`, `prompted` (each `passed`, `failed` or `not_run`), `unsupported`,
`message`, `config_fingerprint`, `checked_at`. The fingerprint covers the
credential-relevant agent and executor profile fields and secret identifiers,
never secret values.

### HTTP

`GET /api/v1/workspaces/:id/environment-setup-tasks` lists the workspace's
starting and active setup tasks for navigation: task ID, profile ID, title,
stage and whether its last check failed. It uses the run's workspace and
repository read rules. All other paths are under
`/api/v1/executor-profiles/:profileId`.

| Method and path | Purpose |
| --- | --- |
| `GET /environment-setup` | Active and open revisions, active run, latest check, agent results |
| `DELETE /environment-setup` | Remove the active setup |
| `GET /environment-setup/revisions` | History |
| `POST /environment-setup/revisions` | Manual proposal; accepts a source revision |
| `POST /environment-setup/runs` | Create a starting run and return 201 before remote launch finishes |
| `POST /environment-setup/runs/:id/cancel` | Stop the run and its task |
| `POST /environment-setup/runs/:id/retry-cleanup` | Retry cleanup of a finished, failed or cancelled setup run |
| `POST /environment-setup/revisions/:id/approve` | `{digest, secret_bindings}` |
| `POST /environment-setup/revisions/:id/request-changes` | `{message}` |
| `POST /environment-setup/checks` | `{kind: verify or agents, agent_profile_ids}` |
| `POST /environment-setup/checks/:id/cancel` | Stop a check |
| `POST /agent-readiness` | Evaluate a draft task selection |

Conflicts return 409 with a stable code: `run_active`, `check_running`,
`revision_changed`. One WebSocket event, `executor.environment_setup.updated`,
carries the profile ID and is delivered only to users who may read the profile.
Clients refetch the read model. The event does not invalidate the executor
catalogue, because that hides the open profile page while access is rechecked.

### MCP

`environment-setup` is a new capability in `internal/mcp/profile`.
`propose_environment_setup_kandev` is in `PackageCore` and registers only with
that capability. Input: `summary`, `shared_script`, `repositories[]`
(`repository_id`, `script`, `check_command`), `required_secrets[]` (`key`,
`purpose`). Output: `revision_id` and `status: "awaiting_review"`. It never waits
for the user. Limits are 64 KiB per script, 4 KiB per check and 50 secrets.
Every run repository needs one entry with a check command, and unknown
repositories are rejected.

### Capability availability

Environment setup is an unconditional capability for supported remote executor
profiles. Startup constructs the service, registers its HTTP routes, and exposes
the MCP proposal tool without a `features.environmentSetup` check. Task launch
and readiness evaluation keep their existing executor-eligibility and
authorization checks. Local, Worktree, and unsupported remote profiles remain
ineligible through those checks.

Retire the `features.environmentSetup` runtime-flag identity and its
`KANDEV_FEATURES_ENVIRONMENT_SETUP` environment variable. Remove the profile
default, typed config field, active registry entry, backend feature conditionals,
and frontend feature declaration and surface gates. Add the retired key and
environment variable to `retiredRuntimeFlagIdentities`. Existing
`runtime_flag_overrides` rows remain stored and inert, and an environment
variable with the old name has no effect. This prevents stale operator settings
from disabling the capability or activating a future flag that reuses either
identity. Setup records and other domain data require no migration.

## Control flow

### Launch stage

`orchestrator/executor` asks a narrow setup reader for the applicable setup while
it resolves the executor profile. The reader returns:

- nothing for a setup task, so the agent starts from the plain sandbox and
  receives the current scripts in its prompt;
- the candidate revision and its bindings for a check task;
- the active revision for every other task on an eligible profile.

The resolved value travels in the launch request as scripts and an identity. It
is not stored in session metadata.

In `launchInternal`, the stage follows `reconcileLaunchWorkspace` and
`shipRemoteCopyfilesForLaunch`, and precedes `buildExecutionFromInstance`. All
repositories exist and agentctl is available. The stage runs only when:

- `shouldPrepareEnvironment(req)` is true;
- `WorkspaceReuseRequired` and `instance.ReusedWorkspace` are both false;
- `instance.Client` is present.

The shared script runs at the workspace root. Each repository script then runs in
request order in its directory, located through the same projection that
materialized the repository. Scripts run sequentially because they often share
package-manager locks.

Agentctl removes a process when it exits, so polling cannot read its exit code
reliably. `agentctlFileUploader.run` already solves this with an exit marker and
a short idle period. The stage extracts that command runner into one shared
helper with streaming output, working directory and timeout, and the uploader
uses it too. Environment values, including secret bindings, travel in the process
environment and not in command text. The helper stops the owned process on
success, failure and cancellation.

Agentctl starts commands with `sh -lc`. Tools must therefore be reachable on the
default login `PATH`. The setup prompt states this, and the clean check proves it
because repository checks use the same helper.

The stage shares the existing `SetupScriptTimeout` budget with bootstrap. Its
limit is that value minus time elapsed since instance creation started, so the
enclosing `AgentLaunchTimeout` stays valid. A timeout message names
`tasks.preparationTimeout`.

Progress uses `beginStep`, `completeStepSuccess`, `completeStepError` and the
existing recorder, so current preparation UI renders it. A script failure in an
ordinary launch records a step warning and continues. Strict check launches roll
back. See [failure recovery](environment-failure-recovery.md#setup-stage).

### Setup run

1. Authorize the profile and repositories. Reject an ineligible profile, a
   passthrough setup agent or a starting or active run.
2. Validate the setup agent through `ValidateAgentProfileForExecutor`.
3. Create an ephemeral task without a workflow, with the new origin
   `environment_setup`, the repositories and the executor profile. Persist a
   `starting` run before returning HTTP 201. Task origin is never accepted from
   request bodies.
4. A service-owned worker launches with `IntentStart` and a built-in English prompt. It lists
   repositories, current scripts, extra instructions, the `PATH` and
   noninteractive rules, and the requirement that scripts can run repeatedly.
   On success it records the session ID and moves the run to `active`. It then
   publishes the setup update. The HTTP request owns no launch work. The
   starting run authorizes a session only through the exact ephemeral setup
   task, so the first proposal tool call is available before launch records the
   session ID.

The worker context belongs to the service. Graceful shutdown cancels and joins
launch workers before persistence closes. Startup runs recovery before accepting
new setup requests: any `starting` or `active` row without a session is marked
`failed`, keeps its bounded error, and has only its recorded task deleted. A
launch failure is stored on the run, then the task's environment is reset. The
task stays so the user can read its conversation, and starting the next setup
deletes it. Reads omit the task ID of a finished run whose task is gone. Board,
quick-chat restore and history queries exclude the new origin. Deleting the task or profile cancels the run, and deleting the
profile also deletes the task of a failed launch.

Cancellation first conditionally records `cancelled`, then cancels the worker
and deletes the task with a detached bounded cleanup context. A worker can record
failure only while its run still owns `starting`; it cannot overwrite a stop.
Task-not-found during cancellation is already stopped. A delayed launch result
after cancellation is discarded and its exact task is cleaned up.

When a candidate activates, the service stops the setup session synchronously
and resets the setup task's environment to release its sandbox while keeping
the task and conversation. After reset succeeds or its cleanup error is
persisted, the run becomes `finished`. A finished run without `cleanup_error`
is the release signal for the task page's Files panel. Show the ended state
only when no tree is loaded and no workspace restoration is ready, pending or
failed. Keep a loaded tree visible and gate its mutating actions on workspace
readiness. The task page therefore keeps its Saved stage and links to the
profile after reload. Manual script edits and manual revisions are refused
while a run is starting or active; the user stops the setup first. If reset
fails, persist a sanitized, bounded `cleanup_error` on the finished run and
publish the update. The same task and environment identity remains available
for retry.

### Proposal and approval

The tool handler resolves the calling session from the MCP principal, loads its
active run, and takes the profile from that run. A script
that contains a resolved secret value of eight or more characters is rejected
with the secret's key only. A valid proposal discards the previous open
revision unless that revision is `checking`, which returns `check_running`.

Approval reauthorizes the user, compares the digest, validates bindings with the
profile's existing secret reference rules, stores them on the revision, and
moves it to `checking` in one transaction. Keys already present in the profile's
environment need no binding.

Request changes and check failures reach the agent through the existing message
queue for the setup session. If that session is gone, the text stays on the
revision and the user can start another run or edit by hand.

### Clean check

One runner in `environmentsetup` owns a check from claim to cleanup. Its context
retains the approving caller's identity while detaching from the HTTP request's
cancellation and deadline. The service owns cancellation and joining: shutdown
closes check admission, cancels active runners and waits for them before the
store closes. Startup recovery runs before new checks are accepted and returns
interrupted candidate revisions to review.

1. Create an ephemeral task with origin `environment_check` and the revision's
   repositories.
2. Call `LaunchSession` with `IntentPrepare`, `LaunchWorkspace` and
   `NoAgentLaunch`. The launch stage applies the candidate. No agent starts.
3. Wait for the preparation result, bounded by `AgentLaunchTimeout`.
4. For `candidate` and `verify`, require every repository script step to have
   passed, although an ordinary launch only warns. Run each `check_command` in
   its repository directory with a ten-minute limit.
5. For a passing candidate, activate it.
6. Run agent checks.
7. Delete the task with `DeleteTaskWithLifecycle` using a context detached from
   cancellation, and record a cleanup error for retry.

Activation is one repository transaction: verify the revision is still
`checking`, merge its bindings into `executor_profiles.env_vars` with the
existing expected-credential fence, supersede the old revision, and mark the new
one `active`. A fence conflict leaves the old setup active and returns the
proposal to review. The service publishes the normal profile update and the setup
event after commit.

Activation precedes agent checks because agents cannot affect it, and a slow
provider must not delay it.

On SSH the new environment is a new task directory on the same host. Host tools
remain between runs. The UI states this limit.

### Agent checks

A **new** lifecycle method checks one agent profile on a prepared execution. It
reuses the request construction in `ExecuteInferenceProfilePrompt`, extracted
into a shared builder, and calls agentctl's existing `Probe` and
`InferencePrompt`:

1. **Installed:** the agent process starts and completes its handshake.
2. **Signed in:** a session opens without an authentication failure.
3. **Answered:** a fixed short prompt returns text within two minutes.

`ExecuteInferenceProfilePrompt` resolves agent profile variables but not the
executor profile's selected authentication methods for a different agent. The new
method must resolve these with the same rules as a launch of that agent.
Credential files for all selected methods are already uploaded by the executor.

Agents without inference support, passthrough profiles, dynamic profiles and
agents bound to the LLM proxy return `unsupported` with a reason. Checks run one
at a time in the check environment. Each result is stored when it finishes.

### Workflow readiness

`POST /agent-readiness` accepts `workspace_id`, `workflow_id`,
`agent_profile_id`, `workflow_agent_overrides`, and the selected
`executor_profile_id` or `executor_id`. An explicit profile is used directly. If
only an executor ID is supplied, the evaluator uses that executor's sole profile
when exactly one exists. The workspace default executor is consulted only when
neither selection ID is supplied. It lists steps, selects fixed step agents
with `fixedWorkflowAgentOverrideSteps`, applies replacements, adds the starting
agent, and evaluates each distinct profile:

| State | Condition | Effect |
| --- | --- | --- |
| `missing_credentials` | `ValidateAgentProfileForExecutor` fails | Block |
| `failed` | Latest result has a failed level | Warn |
| `changed` | Fingerprint differs | Warn |
| `stale` | Older than 30 days | Warn |
| `untested` | No result, and an active setup exists | Warn |
| `ready` | None of these | None |

The response carries agent and step names plus the state, without credential
detail. Interactive HTTP and WebSocket task creation that requests an immediate
start calls the same evaluator before inserting the task and returns a typed
error for a block. Creation without a start, automations, and MCP creation keep
their existing admission.

### Frontend

A store slice keyed by profile ID holds the read model. Hooks own fetching, event
subscription and mutations, and components only read. Request identity guards
discard late responses after a selection change.

- **Profile page:** a section component with status, repositories, agents and
  scripts. It follows the connection cards and precedes provider resource lists,
  whose length is unbounded. It is extracted because the page is near its file
  limit. Starting and launch-failed run states come from the persisted
  snapshot; failure offers Retry and links to the retained task. A saved setup
  is a short summary whose scripts and history open on request. A finished, failed or cancelled run with `cleanup_error`
  shows one short line and one Retry removal button. A launch-failed run can
  show both its launch reason and a cleanup error.
- **Setup dialog:** the existing responsive dialog pattern, full height on
  phone, in one column: repositories with branches, setup agent, agents to
  test, then a closed More options group with workspace and instructions. The
  setup agent uses the shared agent selector with its credential state and
  separate groups for workflow agents and other agents.
- **Script editor:** one tab for the shared script and one per repository.
- **Task page:** an Environment setup tab in the center group next to the agent
  session on desktop and a panel destination on phone, present for tasks with a
  run, including the Saved stage after the run finishes. The tab opens in the
  background and shows a dot while a proposal waits for review and the panel is
  hidden. The panel renders the stage from the read model, so reload and other
  devices agree. Starting follows run updates without waiting on the launch
  request. The Saved stage shows the same one-line cleanup error and Retry
  action as the profile page. After confirmed release, Files shows the ended
  state only when it has no loaded tree or workspace restoration.
- **Task navigation:** setup tasks have no workflow, so they are not board cards
  or sidebar page rows. `SetupTaskLinks` renders active ones as links above the
  sidebar task list, the phone task list and the board. The surfaces share one
  list per workspace in the store, which is read again after a setup update or
  a return to the foreground.
- **Quick Chat:** setup and check tasks are ephemeral but never become Quick
  Chat tabs, in both the session list and live task events.
- **Task creation:** readiness rows feed the existing blocked-reason and submit
  guards.

Diffs use the existing diff renderer. Status changes use a polite live region.
All copy is in every locale catalog.

## Failure and recovery

| Event | Outcome |
| --- | --- |
| Setup task launch fails | Run becomes `failed` and its environment is released; its reason, a Retry action and a link to the task remain on the profile card |
| Setup launch is still running | Persisted `starting` state on the profile and task; the HTTP request is already complete |
| Backend restarts before a setup session is recorded | Run becomes `failed`, its exact task is cleaned up, and the profile offers Retry |
| Shared or repository script fails in an ordinary launch | Warning, agent starts |
| Script or repository check fails in a candidate | Revision `failed`, active setup unchanged, agent notified |
| User stops a check | Runner context cancelled, owned process stopped, task deleted, revision `proposed` |
| Backend restarts during a check | Startup marks it `interrupted`, returns the revision to `proposed`, deletes the check task |
| Check environment cannot be removed | `cleanup_error` stored with a retry that deletes the same task |
| Setup task environment cannot be released after save | Finished run retains `cleanup_error`; profile and Saved panel offer one retry of the same task environment |
| Failed launch cannot release its environment, or cancellation cannot delete its task | Failed or cancelled run retains `cleanup_error`; the profile offers Retry removal for that exact task |
| Agent check fails or times out | Result stored, setup unaffected |
| Two approvals race | One claims `checking`; the other receives `check_running` |
| Profile changes during a check | Env fence decides; conflict returns to review |
| Repository is deleted | Its entry is skipped at launch and shown as removed |

Startup recovery runs before new checks are accepted. It uses stored task IDs and
never searches for environments by name.

## Persistence

The task repository owns four tables:
`executor_environment_setup_revisions`, `executor_environment_setup_runs`,
`executor_environment_setup_checks` and `executor_environment_agent_results`.
They are created through the existing schema and migration path on SQLite and
PostgreSQL. Run status and error fields use the same schema migration path. An
existing active run with no session is reconciled as failed before setup routes
accept new work.

Rows are deleted with their executor profile. Agent results are deleted with
their agent profile. History keeps the active revision, the open revision and the
last 20 others. Checks keep the last 20 per profile. Resume and restart never
re-run setup because the launch conditions exclude reused environments.

## Security

- **Authority:** service methods use `GetExecutorProfile` authorization and the
  same executor-type admin gate as profile updates. Run status requires read
  authorization for its workspace, including when its task is gone. Repository
  access is checked while the task exists, and the read model replaces
  inaccessible entries with a count.
- **Capability:** only `resolveTaskSessionMCPProfile` grants it, for a persisted
  setup task with an active run or an ordinary task that meets the
  [recovery rules](environment-failure-recovery.md#proposals-from-ordinary-tasks). The handler repeats that check on
  each call. Subtasks and copied tasks do not inherit it;
  each must meet the rule itself.
- **Separation:** no MCP tool approves, checks or saves. The setup task has no
  profile configuration tools.
- **Upgrade trust:** an active saved setup runs automatically in every new
  eligible environment after upgrade, with the profile's ordinary credentials
  and isolation. The authorized profile manager is responsible for reviewing
  scripts and secret bindings before upgrade. Removing the active setup stops
  future runs; the retired feature toggle is not a kill switch. Existing
  environments do not rerun solely because of the upgrade.
- **Execution:** an approved script runs with the same credentials and isolation
  as an ordinary task on that profile. Approval authorizes that, not more.
- **Secrets:** only identifiers are stored. Step output passes through
  `securityutil.SanitizeCredentialsUnbounded` before storage or events.
- **Audit:** revisions keep the approving user, digest and time.

## Observability

Structured logs cover run, proposal, approval, activation, check and cleanup
transitions with profile, revision, check and task IDs. They omit script text,
output and secret names. Existing launch preparation timing includes the new
steps. No new metric label contains an identifier.

## Related decisions

- [Separate environment setup from executor bootstrap](../../../decisions/2026-12-22-remote-environment-setup-stage.md)
- [Decouple setup task launch from the HTTP response](../../../decisions/2026-12-23-decouple-setup-run-launch.md)
- [Use resource-bound credentials for Sprites destruction](../../../decisions/2026-12-23-sprites-destroy-token-provenance.md)
- [Private executor admission](../../../decisions/2026-10-15-private-executor-admission.md)
- [Built-in MCP tool policy](../../../decisions/2026-10-22-builtin-mcp-tool-policy.md)

## Implementation plans

- [Remote environment setup](../../../plans/remote-environment-setup/plan.md)
- [Remote environment setup review fixes](../../../plans/remote-environment-setup-review-fixes/plan.md)
- [Environment setup flag retirement](../../../plans/environment-setup-flag-retirement/plan.md)
- [Resilient executor setup](../../../plans/resilient-executor-setup/plan.md)
