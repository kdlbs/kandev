---
status: current
system: executors
requirements:
  - REQ-EXECUTORS-REPOSITORY-BRANCH-001
  - REQ-EXECUTORS-REPOSITORY-BRANCH-002
  - REQ-EXECUTORS-REPOSITORY-BRANCH-003
  - REQ-EXECUTORS-REPOSITORY-BRANCH-004
---

# Repository branch resolution

## Purpose and boundaries

`internal/scriptengine.RepositoryProvider` owns the repository branch placeholder.
Sprites, SSH, Docker, Kubernetes, and local setup scripts use this provider.
SSH preparation on a Windows host uses `windowsRepositoryProvider`, which applies the same branch conversion.
The existing URL resolver reads `origin`; this correction does not introduce remote discovery.

## Requirement mapping

| Criteria | Design section |
| --- | --- |
| AC-EXECUTORS-REPOSITORY-BRANCH-001.1, .2 | Branch conversion; Template expansion |
| AC-EXECUTORS-REPOSITORY-BRANCH-001.3 | Preserved state |
| AC-EXECUTORS-REPOSITORY-BRANCH-001.4 | Script integration; Template expansion |
| AC-EXECUTORS-REPOSITORY-BRANCH-001.5 | Failure behavior |
| AC-EXECUTORS-REPOSITORY-BRANCH-002.6, .7, .8 | Remote materialization request budget |
| AC-EXECUTORS-REPOSITORY-BRANCH-002.9 | Best-effort history expansion |
| AC-EXECUTORS-REPOSITORY-BRANCH-004.1, .2, .3 | Sprite task branch push |

## Branch conversion

The provider retains its current precedence: nonempty `base_branch`, then `repository_branch`.
The pure helper `RepositoryBranchName` converts that value before `shellQuote`.
`windowsRepositoryProvider` calls the same helper before `powerShellQuote`, so a Windows host receives the same branch name.
It removes at most one recognized prefix, in this order:

1. `refs/heads/`
2. `refs/remotes/origin/`
3. `origin/`

All other values remain unchanged. Conversion does not remove arbitrary slash components or repeatedly remove prefixes.
Thus `refs/heads/origin/topic` becomes `origin/topic`, and `origin/origin/topic` also becomes `origin/topic`.
Empty values retain existing behavior. Invalid values do not acquire a default branch.

The worktree package has a similar private normalizer. This change does not import that package or broaden its behavior.
The helper is exported only so the Windows SSH placeholder provider shares the conversion; it adds no architectural boundary.

## Preserved state

Conversion operates on a local string. It does not mutate the metadata map or task records.
`WorktreeProvider` continues to receive the original base reference and task branch.
Local checkout and diff operations retain their existing inputs.
Custom setup and cleanup scripts receive a branch name through `repository.branch`; raw worktree references remain available through `worktree.base_branch`.

## Script integration

`SpritesExecutor.resolvePrepareScript` combines `RepositoryProvider` and `WorktreeProvider` before it resolves scripts.
The same provider supplies the other executor script resolvers.
The correction applies to saved templates without a stored-script migration.
Current Sprites defaults use fetch; older saved scripts use `git clone --branch`.
Both paths require the converted branch name.

Normalization precedes shell quoting. Existing quoting and command-injection regression tests remain mandatory.
Tests must include a quoted branch value and prove that shell evaluation preserves literal data.

## Template expansion

`scriptengine.Resolver.Resolve` expands placeholders from the original assembled
template once. Inserted values are opaque to that expansion, including values
that contain the exact spelling of another registered placeholder. For example,
the plain branch `topic/{{workspace.path}}` remains that literal branch after
`repository.branch` is inserted, regardless of the workspace path or map order.
Shell quoting protects shell evaluation; it does not protect data from a later
text-replacement pass.

Keep `mergedVars` and registration semantics unchanged: providers override
static values, later providers override earlier providers, and later static
registrations replace earlier static values. Providers are evaluated once per
nonempty resolution, in registration order. Empty input bypasses providers;
an empty merged map returns the input unchanged. Each exact registered
`{{key}}` occurrence in the original template is replaced, including repeated
occurrences and empty values. Unknown placeholders remain literal. Do not add
a key grammar, whitespace normalization, or a recursive expansion mode.

Build literal pattern/value pairs from the merged map and perform one
`strings.NewReplacer(...).Replace(script)` operation. The replacement operation
does not scan inserted values. Repeated `ReplaceAll` calls over evolving output,
sorting those calls, and expansion to a fixed point do not implement this contract.
No provider, quoting helper, branch converter, storage format, or executor
lifecycle change is needed.

### Script fragments and caller compatibility

`RepositoryProvider` supplies `repository.setup_script` as verbatim shell text.
`AgentInstallProvider` supplies its already-trimmed and deduplicated install
fragment; agentctl, Git identity, and GitHub authentication providers construct
their commands before resolution. These fragments remain executable shell text
when inserted, without additional quoting, trimming, or placeholder expansion.
Test byte equality against each provider's returned value, including an embedded
known placeholder, a newline, quotes, and shell parameter syntax.

The production callers in `docker_launch.go`, `executor_sprites_operations.go`,
`executor_sprites_lifecycle.go`, `executor_ssh_scripts.go`,
`executor_kubernetes_bootstrap.go`, `executor_kubernetes_cleanup.go`, and
`preparer_script.go` assemble templates and then resolve once. Their generated
checkout fragments are appended to the template before resolution; they are
distinct from provider values inserted during resolution.
The placeholder registry, fragment tests, and public executor documentation
do not establish nested interpolation inside provider-returned script text.
Custom fragments that depended on accidental map-order expansion will instead
retain their bytes. This correction does not promise recursive interpolation.

SSH's existing `resolveSSHScript` rejects any remaining `{{` sequence after
resolution, including a literal sequence inside data or a fragment. That
caller validation remains an independent limitation; resolver coverage does
not establish successful SSH launch for such values. Local native Git tests
establish command construction and checkout without claiming live executor coverage.

## Failure behavior

The change performs no network lookup and adds no retry.
Git retains authority to reject missing branches. The existing launch error path records that failure.
This design does not repair unrelated credential, provisioning, or agent-start failures.

## Best-effort history expansion

For `AC-EXECUTORS-REPOSITORY-BRANCH-002.9`, the shared POSIX generated-branch
postlude handles `git fetch --unshallow` explicitly. On failure it emits a
fixed warning on stderr and continues with the existing branch checkout order.
The warning contains no Git output or repository URL. Kubernetes surfaces only
the recognized warning through its existing preparation progress on success.
Other POSIX consumers can see the same warning in prepare output. Fully cloned
repositories and successful history fetches produce no warning.

Explicit selections still use their strict preparation path. Contribution
source checkout uses the [task launch error contract](../../tasks/system-design/task-launch-failure-recovery.md#contribution-source-fetch).
See the [fix package](../../../plans/contribution-fetch-diagnostics-6531/plan.md).

## Validation

Provider tests cover precedence, the conversion table, unchanged metadata, and shell quoting.
A lifecycle integration test resolves a Sprites script and executes repository preparation against a temporary Git remote.
It covers the current fetch template and a saved clone template, then checks HEAD and the task branch.
A missing branch case proves that preparation does not select the default branch.
These tests use isolated directories and require no Sprites account or user workspace.

Resolver regression coverage uses the actual repository and workspace providers,
with a temporary native Git remote containing distinct `main` and
`topic/{{workspace.path}}` commits and sentinel bytes. Execute current fetch-style
and saved clone-style templates and verify branch, HEAD, and exact sentinel
bytes. A missing literal branch must fail without selecting `main`.
A bounded render assertion checks every result against independently constructed
literal command text; a detected mutation is executed once to expose the Git
failure. A separate literal-command control proves fixture validity.
Compatibility tests cover ordinary branches, repeated and unknown tokens,
empty inputs/maps/values, precedence, and opaque script fragments. The complete
`internal/scriptengine` package runs with the race detector after correction.

## Implementation plans

- [Remote clone branch correction](../../../plans/remote-clone-branch/plan.md)
- [Remote PR review checkout](../../../plans/remote-pr-review-checkout/plan.md)
- [Literal executor placeholder expansion](../../../plans/executor-literal-placeholder-expansion/plan.md)
- [Repository materialization timeout](../../../plans/repository-materialization-timeout/plan.md)

## Selected remote checkout

This section extends preparation for fresh non-worktree remote environments.
It does not change host worktree checkout or the editable remote-contribution contract.
The earlier branch-placeholder correction remains implemented.

### Selection and propagation

For a fresh environment, `nonWorktreeTaskBranch` shall prefer `CheckoutBranch` over a generated task branch.
An existing `WorktreeBranch` remains authoritative for resume.
`buildLaunchMetadata` shall project typed launch checkout fields into executor metadata.
Caller metadata and executor profile defaults must not override the typed selection.
The projection derives an exact source ref from the typed PR number or checkout branch.
These transient keys are rebuilt at launch, not added to persisted executor metadata.
Keep `BaseBranch` separate for comparison and initial repository materialization.
This implements AC-002.1 and AC-002.5.

### Preparation

The managed checkout fragment shall distinguish explicit selection from generated-branch preparation.
All script-based remote executors must resolve this fragment consistently, including saved custom prepare scripts.
For a selected GitHub PR, fetch `refs/pull/<number>/head` from the base repository's `origin` into a private local ref.
Use a validated positive integer from the typed launch request, not interpolated caller text.
Create the selected local branch at the fetched commit, then verify that HEAD identifies that commit.
Do not fetch the fork branch from `origin` as a normal branch: it need not exist there.
For a selected branch without a PR number, fetch the exact origin head ref and check it out.
Branch names remain shell-quoted data and must pass Git ref validation.
This implements AC-002.1, AC-002.2, and AC-002.4.

Explicit checkout errors must escape the current best-effort generated-branch postlude.
No selected-checkout path may use its `|| true` fallback or create a branch from an unrelated HEAD.
Ensure completion precedes agent startup and that the existing launch failure path carries the error.
Existing remote workspaces must not be reset during resume.
For built-in remote prepare templates, materialize the selected checkout immediately before `repository.setup_script` so dependency installation and generated files use the selected revision.
The shared `withBranchCheckout` wrapper records whether HEAD exists before the prepare template runs, using an exact `safe.directory` override so retained workspaces owned by another UID are still detected.
A recorded branch plus a pre-existing checkout selects resume preservation.
A recorded branch without a pre-existing checkout still requires strict materialization for recreated compute.
If fresh preparation encounters conflicting branch state, fail without overwriting it.
The trusted clone and selected-ref fetch may use the resolved GitHub credential, but the checkout metadata is persisted so a changed branch or PR cannot reuse the previous checkout.
For a selected PR, remove GitHub token, broker lease, and CLI-helper environment values before repository setup completes and before starting agentctl; remove the temporary Kubernetes auth file as well.
Long-lived agent instance requests for Sprites, Docker, Kubernetes, and SSH must receive the sanitized environment, so code running from a fork PR cannot read the contribution credential.

### Read-only PR source

Reuse the PR-ref mechanism already used by host worktree preparation.
Do not introduce `RemoteContribution` merely to review a selected PR.
That separate contract includes edit permission, pinned contribution identity, and push routing.
This extension does not grant push rights, add a fork credential scope, or configure a fork push destination.
When a validated contribution binding is already present, retain its existing preparation path without competing checkout fragments.
This implements AC-002.3 and preserves the task system's existing contribution boundary.

### Regression coverage

Use a temporary bare base repository with different commits on `main` and `refs/pull/3527/head`.
Do not create the fork's named branch in that repository.
Pass a real typed launch request through metadata construction and the Sprites script resolver.
Execute both current and saved clone-based prepare templates, then assert branch, HEAD, and unchanged comparison base.
Also cover same-repository PRs, plain explicit branches, missing PR refs, conflicting local branch state, shell metacharacters, no selection, and resume.
Shared resolver tests must cover Docker, SSH, and Kubernetes so selection propagation does not diverge by executor.
Abbreviated AC references in this section belong to `AC-EXECUTORS-REPOSITORY-BRANCH-002`.

## Remote materialization request budget

The executor system owns this contract because repository preparation must finish before the remote agent starts.
The [task attachment design](../../tasks/system-design/attach-workspace-sources.md) also consumes the same materialization client for live source attachment.

`lifecycle.reconcileLaunchWorkspace` selects the repository projection before agent startup.
Plugin remote executors include the primary repository because they have no built-in repository prepare script.
Other clone-based executors prepare the primary repository separately and materialize additional repositories through agentctl.
The shared path reaches `client.Client.MaterializeRepository` in `internal/agent/runtime/agentctl/client_workspace_sources.go`.

`MaterializeRepository` must send its existing JSON request through `longRunningHTTPClient`.
`newClient` initializes that client with a five-minute total timeout.
The ordinary `httpClient` retains its 60-second timeout for other operations.
`http.NewRequestWithContext` retains the supplied context, so earlier deadlines and cancellation still stop this request.
The timeout covers the whole HTTP operation, including the response body.
This design adds no retry or detached clone request.

Both clients receive authentication, instance identity, and runtime binding transports during construction.
`NewEndpointClient` also configures both clients with the same provider connection transport and redirect policy.
The correction must reuse that wiring without a new transport or credential path.
Request fields, response decoding, and `WorkspaceMaterializationError` retain their existing behavior.
`RemoveMaterializedRepository`, lifecycle rollback, reconciliation, and rescan retain their current clients and contexts.

The server handler passes the request context to `materializeGitRunner`.
`materializeGitTimeout` independently limits clone commands to five minutes and fetch commands to 30 seconds after admission.
Several Git operations and admission waits can consume one HTTP request budget.
This correction therefore removes the premature one-minute limit without guaranteeing success for every large repository.
Script-based primary clones and caller launch budgets retain their existing limits.

### Regression coverage for request budgets

Use `testing/synctest` and a context-aware in-memory HTTP transport to advance time without a network clone.
Exercise the real client constructor and materialization method.
A response after 61 simulated seconds must succeed, while an earlier caller deadline or cancellation must remain observable through `errors.Is`.
A response beyond five simulated minutes must produce a timeout error.
The existing typed-error test must initialize both clients and retain its authentication and checkout-identity assertions.
Existing loopback HTTP tests cover wire behavior. Lifecycle projection tests cover primary and additional repository selection and batch rollback.
These checks establish the shared client contract. They do not claim live cloud-provider or multi-gigabyte clone coverage.

## SSH clone head observation

REQ-EXECUTORS-REPOSITORY-BRANCH-003 extends the executor's handoff of the
prepared checkout to session consumers. The executor owns this observation
because only the bound runtime can read Git in the remote workspace.

### Observation and recovery (.1, .3)

Keep the slot-only projection in `environmentReposForLaunch`. After environment
persistence, reuse the successful Git read in `captureBaseCommit` independently
of merge-base availability. Bind the read to the originating execution, task,
session, environment and sole repository slot before observing Git. Accept a
successful named local branch from the primary checkout, excluding submodules,
detached HEAD, incomplete or mismatched responses. A fresh Git observation
must come from Git; never substitute a base, slot slug, requested name or
running-executor metadata for it.

Expose the same operation through a narrow host callback for an empty branch
after task, session and repository authorization in `verifyTaskSessionAction`
and before title binding in `RenameGeneratedBranchesForTaskTitle`. On this
path use a bounded, caller-cancellable `GetGitStatusFresh` on the same live
execution. Initial capture may finish after the executor row enters `prepared`,
so `prepared` is eligible only with the same exact task, session, environment,
execution and sole repository slot checks as other live states. Re-read
canonical data after recovery, including both title projections. Do not retry
plugin calls or change launch readiness. Once saved, the ordinary session
projection works without a runtime.

When fresh Git recovery is unavailable, the create action may read the stored
executor branch only when the task has one repository and the session has one
pathless slot for it, and task, session, environment, runtime and execution
identities all match. Accept a `starting`, `running`, `ready` or `prepared`
row, or a suspended row that is resumable. Validate the stored branch before
dispatch. A detached, unready, changed or unverified Git observation prevents
this fallback because it may conflict with the stored value. Never use the
fallback for a multi-repository task, multiple slots, a physical checkout, or
a replaced execution. Return a stable recovery reason for detached,
unavailable, unready, changed and unverified checkouts so callers can explain
recovery and retry.

Under the session environment availability guard, conditionally update only
`worktree_branch` and the update timestamp. Recheck the execution and session
binding, SSH environment ownership, exact active row identity and revision,
empty branch, absent physical ID and path, and exactly one matching task
and environment slot. Reject replaced or conflicting bindings and multiple
slots under the [multi-branch model](../../../decisions/0013-multi-branch-tasks.md).
Serialize with inventory changes and keep the empty condition in the write.
A lost race requires fresh readback of the same binding. Never use a stale
observation for dispatch. Preserve normal branch-switch and rename writes,
repair receipts and checkout admission. No schema change or offline backfill.

### Title ownership (.2)

For a pathless SSH clone, `titleBranchGeneratedSnapshot` cannot prove ownership
by comparing two views of the same mutable row. Carry the generated branch
candidate privately into fresh SSH preparation, and retain ownership on the
live execution only when the Kandev postlude reports that its `git checkout -b`
created the local branch. Reusing an existing local branch or checking out
an origin branch supplies no such proof. Compare the immutable candidate with
the observed head before rename and keep the runtime expected-old-branch check.
Missing provenance after reconnection, or a mismatch, preserves the branch.
This does not restrict change requests on a verified user-selected head.

After the runtime rename succeeds, persist the environment repository snapshot
with a compare-and-swap on row ID, expected branch and update timestamp under
the environment availability guard. A concurrent user branch switch or row
replacement must fail the write. If the runtime returns a successful operation
with a post-operation error, still attempt the environment snapshot write so
the durable views can converge.

## Sprite task branch push

Run the same bounded Sprite setup after the fresh prepare script and on
retained workspace launches before starting a new agent. The reconnect
return in `stepSetupEnvironment` skips the script. Keep the repair independent
of saved templates and avoid running setup again on a live reattachment.
Leave other executors and the shared checkout postlude unchanged.

Confirm an ordinary generated task checkout from launch metadata, the
workspace path, symbolic HEAD and origin. Exclude selected checkouts,
contributions, switched or detached heads and custom push destinations.
Use literal arguments and validate the full branch ref. In a base-only clone,
unshallowing restores history but leaves the fetch mapping unchanged. Append
the exact same-name origin mapping for the task branch only when missing.
Respect wildcard coverage, exclusions and custom mappings. Keep the base
mapping. Set repository-local `push.autoSetupRemote=true` only if unset and
compatible with the effective push settings. Preserve existing upstream
choices. Git establishes missing tracking on successful push, even when the
remote branch already exists. Never fetch, reset, change branches or publish
as part of repair. Report configuration failures without exposing remote
URLs and allow idempotent retry.

Use the [named account launch environment](sprites-github-cli.md#launch)
for Git in the agent process, including when a retained checkout skipped
`github.auth_setup`. Reuse existing Git environment composition with a
github.com HTTPS credential helper that reads the process token at request
time. Reset competing helpers for that host in the opted-in process only.
Preserve unrelated Git configuration and existing broker and secret paths.
Keep credentials out of helper text, Git config, URLs, controller defaults
and errors. No token reaches an unrelated host or a disabled launch.
