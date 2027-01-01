---
created: 2026-12-30
status: draft
requirements:
  - REQ-EXECUTORS-ENVIRONMENT-RECOVERY-001
  - REQ-EXECUTORS-ENVIRONMENT-RECOVERY-002
  - REQ-EXECUTORS-ENVIRONMENT-RECOVERY-003
  - REQ-EXECUTORS-ENVIRONMENT-SETUP-002
  - REQ-EXECUTORS-ENVIRONMENT-SETUP-007
  - REQ-EXECUTORS-PROFILE-LAYOUT-001
  - REQ-EXECUTORS-PROFILE-LAYOUT-002
  - REQ-EXECUTORS-PROFILE-LAYOUT-003
system_design:
  - ../../specs/executors/system-design/environment-failure-recovery.md
  - ../../specs/executors/system-design/environment-setup.md
  - ../../specs/executors/system-design/profile-layout.md
legacy_specs: []
---

# Implementation Plan: Resilient executor setup

## Overview

A failed environment script no longer prevents an agent from starting. The agent
can repair the environment and propose the repair for later tasks. The executor
pages show failures and settings by purpose.

Tasks 01 to 06 deliver recovery first, because a better dialog would still lead to
a failed launch. Tasks 07 to 09 rebuild the pages and can start independently.
Task 10 proves the whole journey.
Tasks 11 and 12 add the Kubernetes first-launch retry and close the remaining
PR 6550 review regressions and public-doc MCP coverage gap. Task 12 also owns
the post-merge CI failures recorded on main at `50830fa` in Backend Tests run
`53077052934`.

## Evidence

Two launches on a Sprites 2 profile stopped with `exit status 1`. The stored
output showed that mise refused the repository's untrusted configuration after
the checkout. The next command in the script installs the agent through `npm`.
The setup task failed the same way because it runs the same prepare script.

## Scope

### In scope

- Recovery on Sprites, SSH, Docker, Remote Docker, Kubernetes and plugins.
- Failure output, agent context and proposals from ordinary board tasks.
- Setup dialog, profile tabs and executors list on desktop and phone.

### Out of scope

- Handling of specific tools, including automatic trust of repository files.
- Agent approval or saving of scripts, and proposals for the cleanup script.
- Local and Worktree preparation, plugin profile pages and creation forms.

Publication is deferred to the assigned PR step.

## Technical approach

- **Recovery:** reuse the current default scripts as the required steps instead of
  splitting every stored script. See
  [required steps](../../specs/executors/system-design/environment-failure-recovery.md#required-steps).
- **Proposals:** extend the existing capability, tool and review. The only schema
  change is four columns on revisions, owned by Tasks 04 and 05. An approved proposal can also replace
  `prepare_script`, in the existing activation transaction.
- **Pages:** move existing components into the shared `SettingsTabs`. Form state and
  saving do not move.

## ASCII UI preview

UI-01, UI-02 and UI-07 map to `AC-EXECUTORS-ENVIRONMENT-RECOVERY-002.*` and `003.8`, UI-03 to
`AC-EXECUTORS-ENVIRONMENT-SETUP-002.2`, and UI-04 to UI-06 to
`AC-EXECUTORS-PROFILE-LAYOUT-*`. Order, grouping and actions are required.
Spacing and sample values are illustrative. Tabs sit at the right of the title on
desktop and below it on phones, as the header tabs contract requires.

```text
UI-01: Task, agent started after a script failure
+-- Setting up spritesv2 ------------------------------+
| ok  Create sandbox                                   |
| !   Run prepare script            exit 1         28s |
|     | last lines of output                         | |
| ok  Finish required steps                            |
| ok  Start agent                                      |
+------------------------------------------------------+
  (conversation continues)
+------------------------------------------------------+
| ! The prepare script failed. The agent is running,   |
|   but some tools may be missing.                     |
|   [Ask the agent to fix it]  Edit prepare script     |
+------------------------------------------------------+
[ composer, usable                                     ]
Several failures: one named link for each failed script.
```

```text
UI-02: Task, launch stopped (one block)
| x   Finish required steps                            |
|     | last lines of output                         | |
|     [Retry setup]  Edit prepare script  Copy log     |
```

```text
UI-03: Setup dialog
| Set up spritesv2 with an agent                       |
| Repositories                                         |
|   kdlbs/kandev                       [main     ] [x] |
|   + Add repository                                   |
| Setup agent            [Codex, 6 Luna Max        v]  |
|   open list: Used in your workflows / Other agents   |
| Also check these agents (optional)  [chip x] + Add   |
| > More options (workspace, extra instructions)       |
|                              [Cancel] [Start setup]  |
Phone: full-height drawer, body scrolls, footer fixed.
```

```text
UI-04: Profile page, desktop
spritesv2 [Sprites.dev]  [General|Environment !|Credentials|Advanced]
-----------------------------------------------------------
General:      Profile | Sandbox | Access        (rows)
Environment:  Setup status | Variables | Scripts (rows)
Credentials:  Git | Agents, configured only  [Add agent]
Advanced:     Network rules | MCP policy | Delete
```

```text
UI-05: Profile page, phone
| spritesv2 [Sprites.dev]            |
| [General|Environment !|Credenti... |  tabs scroll sideways
| Size                               |
|  [CPU v] [Memory v] [Disk v]       |  controls under label
```

```text
UI-06: Executors list
| Executors                            [New profile v] |
| Local        Runs in the repository folder         > |
| spritesv2    Sprites.dev       ! Needs attention   > |
| Shared settings                                      |
| SSH connections                                    > |
| Executor policy                                    > |
Phone: same rows; New profile opens a bottom drawer.
```

```text
UI-07: Review of a proposal, in the task
| Update spritesv2?                                    |
| Reason written by the agent                          |
| [Prepare script | Shared script | kdlbs/kandev]      |
| |   unchanged line                                 | |
| | + added line                                     | |
| Runs in a clean sandbox first. Saved if it passes.   |
| [Approve and check]  [Request changes]               |
Only changed scripts have a tab. A single changed script has no tabs.
Phone: same order in the setup panel, buttons stacked.
```

## Tests

Each work order lists its criteria, scenarios and exact commands. Recovery tests
execute the generated shell against temporary repositories and stub commands.

## E2E tests

| Flow | File in `apps/web/e2e/tests/settings` | Project |
| --- | --- | --- |
| Failure and actions | `environment-failure.spec.ts`, `mobile-environment-failure.spec.ts` | chromium, mobile-chrome |
| Setup dialog | `environment-setup-agent.spec.ts` and its mobile file | both |
| Profile tabs | `executor-profile-tabs.spec.ts` and its mobile file | both |
| Executors list | `executors-list.spec.ts` and its mobile file | both |
| Repair journey | `environment-repair-journey.spec.ts` and its mobile file | both |

## Work orders

- [ ] [Task 01: Finish required steps after a prepare script fails](task-01-required-steps.md)
- [ ] [Task 02: Apply the same rule to Docker and saved scripts](task-02-docker-and-setup-stage.md)
- [ ] [Task 03: Record the failure and tell the agent](task-03-failure-context.md)
- [ ] [Task 04: Let an ordinary task propose a setup](task-04-propose-from-task.md)
- [ ] [Task 05: Let a proposal update the prepare script](task-05-prepare-script-proposal.md)
- [ ] [Task 06: Show one clear failure with actions](task-06-failure-ui.md)
- [x] [Task 07: Simplify the setup dialog](task-07-setup-dialog.md)
- [ ] [Task 08: Group the profile page into tabs](task-08-profile-tabs.md)
- [ ] [Task 09: Show profiles as rows with status](task-09-executors-list.md)
- [ ] [Task 10: Prove the repair journey and update the guide](task-10-repair-journey.md)
- [ ] [Task 11: Recover a failed first Kubernetes launch](task-11-kubernetes-first-launch-retry.md)
- [ ] [Task 12: Close PR 6550 review regressions](task-12-close-pr-6550-review-regressions.md)

## Verification results

- Browser tests on the final build: 21 setup, profile and repair tests passed on desktop and phone, plus the preparation and recovery specs that read the same panel. One desktop repair run failed when macOS refused to signal a Git process group; the rerun passed.
- Web unit tests: the focused settings/environment/profile batch passed 352 tests; the additional stopped-output regression file passed 7 tests. Typecheck, lint and translation checks passed in the prior UI batch.
- PostgreSQL 17 on Linux: 15 EnvironmentSetup tests passed with no skip; the concurrency test passed 30 of 30 runs.
- Go: 4,287 passed, 39 skipped and 4 failed across the full lifecycle package in six shards. The four failures are exactly the macOS baseline cases named in the handoff; environmentsetup, MCP handlers, scriptengine, sqlite EnvironmentSetup, MCP/orchestrator scenario tests and sysprompt passed. On Linux, the script runner, entrypoint, setup stage and Sprites selections passed, including those four cases.
- Windows: the full CI run on PR head `17ec54fa1ced4dbc3299348ebdabae9a3b169a07` reached `TestSSHWindowsScriptRunnerJobObject` and failed because the test harness passed its generated runner through an oversized `-EncodedCommand` process argument. The `6c8c38be6a` fixup moved generated commands to temporary PowerShell files; the background-child success case then passed, while the timeout case failed because `result.timedOut` was false. The test now includes runner and confirmation output on every failing assertion so the remaining timeout behavior can be diagnosed on the next Windows CI run.
- Post-merge main verification on `50830fa64264e64b31428ba7b63132d6c9665a63` failed Backend Tests run `53077052934`: the result-write fallback test, three agentctl-provider cleanup tests, and Windows SSH Job Object confirmation. PR #6577 fixes the first three; the Windows confirmation failure is being corrected in the test harness.

Not proven: a real Docker daemon, live Sprites, a real SSH host, a Kubernetes
cluster and the Windows runner.

## Risks

- Confirming that a remote script stopped differs on each transport. Task 01 proves
  it with a child that writes late, before any recovery is enabled.
- PostgreSQL behavior is proved by the `Backend Postgres` CI cohorts or a local
  server. A skipped local test is not evidence.
- An agent can start without tools it needs. The warning and first prompt say so.
- More sessions can propose scripts. Approval and the clean check remain the
  boundary, and Task 04 tests authorization first.
- The profile page serves every built-in executor. Task 08 checks an inventory of
  controls for each type.
- A live Sprites 2 run needs a token and is not covered by CI.
