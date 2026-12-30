---
created: 2026-12-22
status: implemented
requirements:
  - REQ-EXECUTORS-ENVIRONMENT-SETUP-001
  - REQ-EXECUTORS-ENVIRONMENT-SETUP-002
  - REQ-EXECUTORS-ENVIRONMENT-SETUP-003
  - REQ-EXECUTORS-ENVIRONMENT-SETUP-004
  - REQ-EXECUTORS-ENVIRONMENT-SETUP-005
  - REQ-EXECUTORS-ENVIRONMENT-SETUP-006
  - REQ-EXECUTORS-ENVIRONMENT-SETUP-007
system_design:
  - ../../specs/executors/system-design/environment-setup.md
legacy_specs: []
---

# Implementation Plan: Remote environment setup

## Overview

Let an agent work out how to prepare a remote executor profile, and let the user approve
the result. Kandev proves it in a clean environment and runs it for every new task. The
same check shows which agents work there, and task creation uses that evidence.

Each order leaves a working product. Order 01 is useful with hand-written scripts.

## Scope

### In scope

- Saved setup with one shared script and one script per repository.
- Setup tasks, proposals, review, clean checks and agent checks.
- Workflow agent checks during task creation.
- Desktop, phone, all locales and public documentation.

### Out of scope

- Provider snapshots, checkpoints and built images. They are later phases.
- Local and Worktree executors, SSH hosts running Windows, and scheduled checks.
- Enabling the feature by default.
- Publication is deferred to the assigned PR step.

## Technical approach

- Keep `prepare_script` unchanged. Add a setup stage to `launchInternal` after
  `reconcileLaunchWorkspace` and remote copy files, before the agent starts.
- Reuse the exit-marker pattern in `agentctlFileUploader.run` as one command helper.
- Store revisions, runs, checks and agent results in the task repository.
- Add one MCP capability and one proposal tool to the ordinary task surface.
- Use `LaunchSession` with `IntentPrepare` for clean checks and
  `DeleteTaskWithLifecycle` for cleanup.
- Gate everything with `features.environmentSetup`, off in shipped profiles.

| Executor | Setup stage | Clean check environment | Limit |
| --- | --- | --- | --- |
| Sprites | Yes | New sprite | Provider cost for each check |
| Local and Remote Docker | Yes | New container | None |
| Kubernetes | Yes | New Pod or Sandbox | None |
| Plugin remote | Yes | New provider environment | Provider must support deletion |
| SSH, Linux and macOS | Yes | New directory, same host | Host tools remain between runs |
| SSH, Windows | No | None | Different shell |
| Local, Worktree | No | None | Host is already the user's own |

## ASCII UI preview

### UI-01: Profile card and saved setup

Settings > Executors > profile. Before setup, then after a setup is saved. Covers AC-EXECUTORS-ENVIRONMENT-SETUP-001.6, AC-EXECUTORS-ENVIRONMENT-SETUP-002.1, AC-EXECUTORS-ENVIRONMENT-SETUP-004.7.

```text
Desktop, not set up
+ Environment setup ------------------------- [Not set up] +
| Get this environment ready for your repositories.         |
| 1 Choose repositories  2 Agent sets up  3 You approve      |
| [Set up with an agent]  [Write script manually]           |
+-----------------------------------------------------------+

Desktop, saved
+ Environment setup ---------------------------- [Verified] +
| kandev      main   Build and tests passed                 |
| docs-site   main   Build passed                           |
| Checked today 14:20                                       |
| [Update with an agent]  [Verify again]  [Remove]          |
+ Environment setup script ------------ [History]  [Edit] --+
| Shared tools | kandev | docs-site                         |
| mise install go@1.26 node@24 ...                          |
+-----------------------------------------------------------+

Phone
+ Environment setup +
| [Not set up]      |
| 1 ... 2 ... 3 ... |
| [Set up with an   |
|  agent          ] |
| [Write script   ] |
+-------------------+
```

### UI-02: Start setup

Set up with an agent on the profile page. Covers AC-EXECUTORS-ENVIRONMENT-SETUP-002.2, AC-EXECUTORS-ENVIRONMENT-SETUP-002.3, AC-EXECUTORS-ENVIRONMENT-SETUP-004.6, AC-EXECUTORS-ENVIRONMENT-SETUP-005.2.

```text
Desktop dialog
+ Set up Cloud dev ------------------------------------ [x] +
| Repositories                                              |
| [kandev v] [main v] [x]                                   |
| [docs-site v] [main v] [x]                                |
| [+ Add repository]                                        |
| Agent that does the setup                                 |
| [Claude Opus v]  Credentials ready                        |
| Agents to test   A test prompt uses a little quota        |
| From workflow: Feature                                    |
| [x] Codex        Ready                                    |
| [x] OpenCode     No credentials      [Add credentials]    |
| Extra instructions (optional)                             |
| [                                                       ] |
|                                 [Cancel]  [Start setup]   |
+-----------------------------------------------------------+

Phone: full height, body scrolls, footer fixed
+ < Set up Cloud dev +
| Repositories       |
| [kandev v]         |
| [main v]       [x] |
| [+ Add repository] |
| Agent for setup    |
| [Claude Opus v]    |
| Agents to test     |
| [x] Codex    Ready |
| ...scrolls...      |
+--------------------+
| [Start setup     ] |
+--------------------+
```

### UI-03: Review a proposal

The Environment setup panel in the setup task. Covers AC-EXECUTORS-ENVIRONMENT-SETUP-003.1, AC-EXECUTORS-ENVIRONMENT-SETUP-003.2, AC-EXECUTORS-ENVIRONMENT-SETUP-003.3, AC-EXECUTORS-ENVIRONMENT-SETUP-003.4, AC-EXECUTORS-ENVIRONMENT-SETUP-004.6.

```text
Desktop: chat on the left, panel on the right
+ Chat ----------+ Environment setup ----------------------+
| I installed Go | Agent setup > Your review > Clean check  |
| and Node, then | > Saved                                  |
| ran tests in   | [Shared tools] [kandev] [docs-site]      |
| both repos.    | + mise install go@1.26 node@24           |
|                | + corepack enable                        |
|                | Check: make test-short                   |
|                | Secret needed: NPM_TOKEN [Choose secret] |
|                | Next: runs in a new sandbox, then saves  |
|                | [Request changes]  [Approve and check]   |
+----------------+------------------------------------------+

Phone: panel is a task view, footer fixed
+ [Chat] [Setup] ... +
| Step 2 of 4        |
| Your review        |
| [Shared tools v]   |
| + mise install ... |
| Secret: NPM_TOKEN  |
| [Choose secret   ] |
+--------------------+
| [Request changes ] |
| [Approve & check ] |
+--------------------+
```

### UI-04: Clean check

The same panel after approval. The failure view replaces the running view. Covers AC-EXECUTORS-ENVIRONMENT-SETUP-004.1, AC-EXECUTORS-ENVIRONMENT-SETUP-004.3, AC-EXECUTORS-ENVIRONMENT-SETUP-004.4, AC-EXECUTORS-ENVIRONMENT-SETUP-004.5.

```text
Running
| Agent setup > Your review > [Clean check] > Saved         |
| New sandbox   [ok] Created   [ok] Shared tools   1m 12s   |
| Repositories  [ok] kandev    [..] docs-site               |
| Agents        Waiting                                     |
| Agent issues don't stop the setup from being saved.       |
| [Stop check]                                              |

Failed
| Clean check failed. Your saved setup did not change.      |
| [!] docs-site: pnpm build     exit 1    [Show output]     |
| The agent received this error.                            |
| [Request changes]  [Check again]                          |

Phone: same order in one column, action fixed at the bottom
```

### UI-05: Agent results

Agents table on the profile page. Covers AC-EXECUTORS-ENVIRONMENT-SETUP-005.1, AC-EXECUTORS-ENVIRONMENT-SETUP-005.3, AC-EXECUTORS-ENVIRONMENT-SETUP-005.4, AC-EXECUTORS-ENVIRONMENT-SETUP-005.5.

```text
Desktop
+ Agents ---------------------------------------------------+
| Agent        Installed  Signed in  Test prompt            |
| Claude Opus  Yes        Yes        Yes     [Test again]   |
| Codex        Yes        No         -       [Add creds]    |
|   Needs attention: sign-in failed                         |
| Custom CLI   Cannot be tested automatically               |
+-----------------------------------------------------------+

Phone: one block per agent
| Codex   Needs attention                                   |
| Installed yes / Signed in no / Test prompt not run        |
| [Add credentials]                                         |
```

### UI-06: Task creation

New task dialog with a remote profile and a workflow selected. Covers AC-EXECUTORS-ENVIRONMENT-SETUP-006.1, AC-EXECUTORS-ENVIRONMENT-SETUP-006.2, AC-EXECUTORS-ENVIRONMENT-SETUP-006.3.

```text
Desktop and phone share the order. Phone stacks the actions.
| Workflow [Feature v]   Runs on [Cloud dev v]              |
| [!] OpenCode has no credentials on Cloud dev              |
|     Used by: Review           [Change agent] [Add creds]  |
| [i] Codex was last tested 34 days ago        [Test now]   |
|                               [Cancel] [Start task: off]  |
```

Control order, grouping, primary actions and the fixed phone footers are required.
Names, times and spacing are illustrative. Copy is localized.

## Tests

- Go unit tests cover the command helper, launch order, state transitions, authority,
  activation, recovery, agent credentials and readiness.
- Repository tests run on SQLite and PostgreSQL.
- Vitest covers selection races, blocked reasons and the read-model hooks.

## E2E tests

- Orders 01 to 05 each add one focused desktop and phone journey with the mock remote
  executor and mock agent.
- Order 03 adds one Docker journey that proves a new container is really clean.
- Order 06 runs the integrated journey once per viewport.

## Work orders

- [x] [Task 01: Run a saved setup in new remote environments](task-01-saved-setup.md)
- [x] [Task 02: Propose a setup from an agent task](task-02-setup-task.md)
- [x] [Task 03: Prove a proposal in a clean environment before saving](task-03-clean-check.md)
- [x] [Task 04: Test agent profiles in the environment](task-04-agent-checks.md)
- [x] [Task 05: Check workflow agents before a task starts](task-05-task-readiness.md)
- [x] [Task 06: Complete setup journey and documentation](task-06-complete-journey.md)

Orders run in sequence because each extends the same records, panel and service.

## Verification results

- Post-merge focused Go race tests passed for Sprites destroy, sandbox reset, setup cleanup, launch cancellation, run authorization and session stop. Changed-package Go lint passed in smaller batches.
- Focused web Vitest passed 68 tests; fast type-check, lint, i18n and Prettier passed.
- Desktop Chromium passed 11 setup, task-readiness and completed-workspace tests; mobile-chrome passed 7; the containers project passed the fresh-container Docker clean-check case. Fresh desktop and phone captures were reviewed.
- Public documentation validation passed 63 tests and 62 pages; decision/spec validation passed for 522 decisions and 2427 specifications; spec lint passed for all files.
- Sprites destroy tests use a fake provider. No live Sprites, SSH, Kubernetes or PostgreSQL environment was tested locally.
## Risks

- **Preparation time:** setup shares the existing ten-minute default with bootstrap.
  Large installs need a higher `tasks.preparationTimeout` until snapshots exist.
- **Leaked environments:** failed cleanup on a paid provider costs money. Order 03 proves
  stop, restart and retry before the UI.
- **Agent credentials:** the current inference helper does not load executor credentials
  for other agents. Order 04 tests this first.
- **Real provider:** automated tests do not contact Sprites. Before enabling the flag,
  run the journey once on a real Sprites profile, including cleanup, with the user's
  account and approval.
