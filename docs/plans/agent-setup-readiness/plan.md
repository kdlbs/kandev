---
created: 2026-11-26
status: done
requirements:
  - REQ-AGENTS-SETUP-READINESS-001
system_design:
  - ../../specs/agents/system-design/agent-setup-readiness.md
legacy_specs: []
---

# Agent setup and sign-in plan

The user can move from **Install** to **Sign in** to **Ready** on the same
agent row. The release starts with Claude Code and Codex on the Kandev
server. Start Task shows a setup action for matching local settings.
Session recovery identifies the executor and preserves its eligible retry.

Agents owns host readiness because the result follows the selected runtime
and its provider. The setup path uses T3 Code's environment-specific checks
and Orca's reuse of an existing login. [Research](../../audits/agent-sign-in-onboarding-2026-11-26.md)

- [Requirements](../../specs/agents/requirements/agent-setup-readiness.md)
- [System design](../../specs/agents/system-design/agent-setup-readiness.md)

## Scope

- Desktop tour and agent Settings for install, sign-in, and a fresh check.
- Phone agent Settings with the same actions and a focused sign-in surface.
- A supported local or worktree task draft with an attributable host blocker.
- Executor-specific guidance in the existing authentication recovery card.

### Outside this package

- Managed provider accounts, OAuth brokering, and account switching.
- Additional providers or a new remote sign-in or provisioning workflow.
- Task launch policy, recovery retry changes, and a new phone tour.

## Technical approach

1. Project host readiness through the existing capability check and Agent
   Settings DTOs. Keep provider evidence separate from model discovery.
2. Reuse the install-job store and login PTY for one setup flow. Keep the
   row in place during the install-to-sign-in handoff. After sign-in, use a
   deliberate fresh check because the terminal can stay open.
3. Read the same status from Start Task when the selected context matches.
   Enrich recovery guidance with the recorded executor and retain current
   session controls.

The backend integration starts in `hostutility.Manager.Refresh`, the ACP
and Codex utility probes, and `AvailableAgentDTO`. The web integration
starts in `StepAgents`, `AgentInstallCatalog`, `InstalledAgentCard`, and
`AgentLoginDialog`. Start Task reuses `TaskCreateDialog` and its form
composition. `SessionRecoveryCard` remains the retry control owner.

The current install status and fresh probe suffice for setup. Work orders
add an optional evidence projection and reuse existing stores and routes.

### Compatibility

| Target | Evidence and intended action | Fallback | Focused verification |
| --- | --- | --- | --- |
| Claude Code ACP on the server | Detected CLI JSON plus compatible ACP startup. Use the registered Claude login command. | Unknown check or profile guidance for a custom provider or credential context. | CLI status fixtures and an install-to-sign-in browser flow. |
| Codex ACP on the server | ACP result and matching host Codex account read. Use the registered device login command. | Capability and credential guidance for a custom bridge or different store. | ACP rejection and host account read fixtures. |
| Enabled Codex app-server on the server | Account read from the resolved app-server. Use device login when the companion CLI is available. | Install the missing CLI or show an inconclusive check. | App-server protocol fixture and phone sign-in flow. |
| Local or worktree task draft | The concrete profile and executor use the matching host credential context. Show setup under the selected agent. | Existing task and profile guidance if the context is unknown. | Start Task draft retention and explicit submission. |
| SSH, containers, managed executors | Use the selected executor's credential setup or recorded session guidance. | General execution-host guidance if the executor is unknown. | Executor switch during a host check and recovery with the recorded executor. |

## ASCII UI preview

The view labels identify regions. Spacing and example text are illustrative.
The location, status, primary action, and return path are required.

### UI-01. Desktop agent setup

Entry from **AI Agents** in the tour or **Settings > Agents** in the install
catalog. The tour's model disclosure and footer retain their current roles.
The tour has one scrolling body.

```text
Current first-run row
  Claude Code                         No auth   [v]
    Authentication required          [Settings]

Proposed first-run and Settings rows
+------------------------------------------------------+
| AI Agents                          On Kandev server |
|                                                      |
| Claude Code     Sign-in needed            [Sign in] |
|   [Model and terminal settings v]                    |
| Codex           CLI needed                [Install] |
| [Browse available agents]                            |
|                                                      |
| [Skip]                                        [Next] |
+------------------------------------------------------+

Same Codex row after Install
  Installing...
  Checking sign-in...
  Sign-in needed                             [Sign in]

After Check sign-in
  Ready on Kandev server
  or Unable to verify sign-in          [Check sign-in]
```

The footer shown belongs to first run. The install catalog keeps its Settings
navigation. A failed installation keeps its error and **Retry install** on
the row. An empty host still has **Browse available agents**. This view
covers AC-AGENTS-SETUP-READINESS-001.1–.5.

### UI-02. Phone agent setup

Entry from **Settings > Agents**. The status and action stack in the row.
The temporary sign-in surface fills the dynamic viewport for terminal input.
Its header and actions stay visible outside the terminal's scroll region.

```text
+----------------------------+
| [Back] Agents              |
|                            |
| Codex                      |
| On Kandev server           |
| Sign-in needed             |
| [ Sign in                ] |
+----------------------------+

Tap Sign in
+----------------------------+
| Sign in to Codex           |
| On Kandev server           |
|                            |
| Provider login terminal    |
|                            |
| [ Check sign-in          ] |
| [ Cancel                 ] |
+----------------------------+
```

The completion action returns to the row and announces the current check.
Use safe-area padding and a minimum 44px touch target. This view covers
AC-AGENTS-SETUP-READINESS-001.3–.6.

### UI-03. Start Task and session recovery

Keep the selected profile and executor together with the setup action. On a
phone, show one column and open the focused sign-in surface from UI-02.

```text
Desktop Start Task
  [Task title]    Investigate API retries
  [Agent]         Claude Code       [Executor] Worktree
  Sign-in needed on Kandev server    [Set up Claude Code]
                                               [Start]

Phone Start Task
  [Task title]
  [Agent       Claude Code]
  [Executor    Worktree]
  Sign-in needed on Kandev server
  [ Set up Claude Code    ]
  [ Start                 ]

Existing recovery card on SSH
  Claude Code needs sign-in on build-ssh
  [Configure credentials]       [Retry]
```

The recovery controls use the existing choices for that session. For a
failed first start, the eligible action can be **Restart**. Setup returns to
the draft or recovery card. **Start** or the eligible retry remains a
separate action. This view covers AC-AGENTS-SETUP-READINESS-001.6–.8.

## Tests

| Criteria | Planned evidence |
| --- | --- |
| .1–.2 | `TestHostSetupAuthEvidence` in `internal/agent/hostcli/host_setup_auth_test.go`. `TestCodexAppServerSetupAuth` in `internal/agentctl/server/utility/codex_app_server_setup_test.go`. `TestHostSetupReadiness` in `internal/agent/hostutility/host_setup_readiness_test.go`. Cover explicit sign-out, invalid response, timeout, stale revision, and install prerequisites. |
| .1–.2 | `TestAvailableAgentsHostSetup` in `internal/agent/settings/controller/agent_discovery_test.go`. Assert sanitized projection, omission for other providers, and delivery of the post-install result. |
| .3–.6 | `use-agent-setup.test.tsx`, case **ignores earlier job and check results**. Extend `agent-login-dialog.test.tsx`, case **checks sign-in after explicit completion**. Preserve the existing install and PTY regression tests. |
| .7–.8 | Extend `task-create-dialog-composition.test.tsx`, case **keeps the draft and ignores a result for the prior executor**. Extend `session-recovery-card-authentication.test.tsx`, case **uses the recorded executor for authentication guidance**. |

## E2E tests

| Project and spec | Evidence |
| --- | --- |
| `chromium` · `tests/settings/onboarding-agent-setup.spec.ts` | Existing narrow model saves, skip, and layout with the new actions. AC-AGENTS-SETUP-READINESS-001.3–.4. |
| `agent-setup-readiness` · `tests/settings/agent-setup-readiness.spec.ts` | Missing agent, install, signed-out observation, explicit sign-in, fresh check, and ready row. AC-AGENTS-SETUP-READINESS-001.1–.5. |
| `mobile-agent-setup-readiness` · `tests/settings/mobile-agent-setup-readiness.spec.ts` | Settings setup by touch, terminal completion and return, target geometry, status feedback, and no document overflow. AC-AGENTS-SETUP-READINESS-001.3–.6. |
| `agent-setup-readiness` and `mobile-agent-setup-readiness` · task setup specs | Return from setup to the original draft, then start explicitly. Switch to a remote executor during a host check. AC-AGENTS-SETUP-READINESS-001.6–.8. |
| `chromium` and `mobile-chrome` · `tests/session/session-authentication-recovery.spec.ts` and `tests/session/mobile-session-authentication-recovery.spec.ts` | Retain remote guidance and explicit retry within the original session. AC-AGENTS-SETUP-READINESS-001.8. |

Use the existing managed E2E runner and disposable provider fixtures. Capture
the ready row and recovery entry on desktop and phone with the existing
`prCapture` fixture. Inspect focus return, clipping, and action placement.

## Work orders

Run these work orders sequentially. Each uses the result of the previous one.

- [x] [Task 01. Project host readiness](task-01-host-readiness.md)
- [x] [Task 02. Connect install and sign-in](task-02-install-and-sign-in.md) — done
- [x] [Task 03. Add task and recovery entry points](task-03-task-context.md) — done

## Verification results

Implementation, static-review remediation, and current-head review remediation
are complete. The fixes cover host PTY authorization on every session route,
first-party and account-presence-aware sign-in evidence, stable host setup
revisions with epoch-fenced publication, install-to-check handoff, stale probe
and refresh results, task credential scope, and isolated browser-test
discovery. Public setup guidance was updated in `docs/public/`.

Verification passed:

- Backend focused tests passed for six packages, including `internal/agent/agents`;
  race tests passed for `hostutility` and `loginpty`. The backend build and
  changed-file Go lint passed with `0 issues.`
- Fourteen focused frontend test files passed (160 tests), including new PTY
  completion, onboarding refresh identity, install failure, stale snapshot,
  OAuth-token scope, unmatched local path, and no-repository selection cases.
  Typecheck, lint, and localization checks passed. The production web build
  passed.
- Thirty-three desktop and phone E2E tests passed: four desktop setup/task,
  three phone setup/task, seventeen existing desktop setup/install/PTY, four
  desktop and two phone agent catalog checks, one phone onboarding, and one
  desktop plus one phone authentication recovery.
- Normal E2E shard planning included both isolated agent setup projects.
  Public docs tests passed (66 tests), all 56 published docs validated, and
  specification validation passed for all 2,120 files.
- `git diff --check` passed.

## Risks

- A valid model list or `npx` prerequisite can exist with no usable provider
  login. Keep unknown and explicit sign-out cases in the tests.
- A capability probe can finish after a new install, runtime change, or sign-in
  check. Verify rejection of the stale result.
- Provider status is version-sensitive. Verify the supported response shape
  and drive other versions through the unverified state.
- A saved task profile can use a different credential store. Use scoped
  guidance when the relationship to host setup cannot be established.
