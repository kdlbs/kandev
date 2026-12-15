---
status: implemented
created: 2026-12-15
requirements:
  - REQ-PLATFORM-CONVERGENCE-001
  - REQ-PLATFORM-CONVERGENCE-002
system_design:
  - ../../specs/platform/system-design/flag-convergence.md
---

# Runtime control convergence

Deliver the [requirements](../../specs/platform/requirements/flag-convergence.md)
using the [design](../../specs/platform/system-design/flag-convergence.md). Reduce 24 visible feature controls
to 19. Four underlying coordinator keys remain for compatibility, so the
runtime registry retains 22 feature identities. No candidate graduation.

## Delivery order

- [x] [One coordinator level](task-01-coordinator.md)
- [x] [Tier support under dynamic routing](task-02-routing.md)
- [x] [Office session verdict settlement](task-03-office.md)
- [x] [Convergence regression and graduation assessment](task-04-qa.md)

Serialize registry edits and verify each vertical change before the next.
Risks include authority escalation, reactivating dormant policies and duplicate
Office replacements. Stop retirement if any upgrade fixture changes behavior
unexpectedly. Back up test databases for upgrade comparisons. Validate rollback
on a copy with the prior binary and retained rows.

## ASCII UI preview

UI-01, System > Feature Toggles, AC-PLATFORM-CONVERGENCE-001.2 and 002.3.
One scrolling column on desktop and phone. Stack actions below the selector
on phones. Labels wrap. The grouping is required, wording illustrative.

```text
Coordinator level       [Control v]
Running: Proposals     Restart required
[Save] [Reset]
Dynamic agent routing          [On]
Office                         [On]
```

With an environment lock, disable editing and name the variable. Use the
existing settings error and confirmation patterns. On save failure keep
the running level visible. Check keyboard access and narrow layout using
the [UI review](../../../.agents/skills/qa/references/ui-review.md).

In the profile editor, show [Activate saved tiers] only for dormant policies
(AC-PLATFORM-CONVERGENCE-002.1). Verify activation after reload.

## Verification

Run `(cd apps && pnpm install --frozen-lockfile)` then the commands in
each work order. Build current fixtures again after source changes. Record
baseline evidence separately from implementation results.

## Baseline QA, 2026-12-15

Revision `1d1def0c9404` with documentation drafts and one temporary Playwright
probe. Production files unchanged. Results below describe pre-convergence
behavior. Repeat after delivery before closing any order.

- The focused Go command in [04](task-04-qa.md) passed across all seven
  packages. Office tests covered takeover, delayed state, confirmed failure,
  the legacy disabled path, missed events and recheck errors. Pending failure
  recovery across a backend restart still needs a dedicated test.
- The Vitest command in 04 passed 263 tests across 37 files.
- Chromium passed both turn-ledger flag scenarios, five background viewer
  checks, process replacement and canvas origin isolation. The first eight ran
  in the managed runner and process replacement ran separately with e2e:raw.
- Chromium also passed explicit canvas opt-out, disabled SSH credential and
  API checks, and the tier editor save and protection case from 02. Saved
  groups survive disabling tiers, so upgrade coverage must include dormant rules.
- A temporary Playwright probe verified that /api/v1/features reported background
  work on, then off under an explicit environment override, then on after reset.
  While off, GET /api/v1/task-sessions/qa-session/background-work returned
  200 with an empty workloads array. GET for /qa-job and /qa-job/usage and
  POST to /qa-job/action returned 404 with the disabled-feature error. The
  probe was removed. Repeat with a populated session during implementation.
- Both container SSH scenarios passed using the Linux helper builds and the
  command in 04. Managed key enrollment survived restart and launched an
  executor. The shared route required host trust and successful access.

All 15 selected Playwright scenarios passed, including the temporary probe.
Background work is the strongest graduation candidate pending checks against
real provider workloads and operator reliance on opt-out. Retain independent
installation controls for canvas execution and SSH access. This baseline does
not establish production adoption or exercise the proposed convergence.

## Implementation results, 2026-12-15

Working tree based on revision `1d1def0c9404` with all convergence source,
test, locale and documentation changes. No candidate graduation was made.

- **Coordinator level.** Four compatibility flags remain registered and are
  resolved separately for the startup snapshot (normalized to cumulative
  permissions for services, routes, tools, jobs and `/api/v1/features`) and the
  requested state. `PUT /api/v1/runtime-flags/coordinator-level` atomically
  writes the canonical prefix or clears all four rows in one SQL transaction;
  individual coordinator PATCHes return migration guidance. The Settings page
  renders one localized selector with running/requested state, restart
  guidance, environment lock names, reset, and high-risk confirmation. Reset
  uses the actual profile default and draft level and confirms elevation when
  clearing a lower override would return to Autonomy or Measured. Save failure
  reload keeps the running level visible. Coordinator specs, runtime API docs
  and all locales updated. Review remediation added unauthorized-PUT and
  mixed-source backend coverage, verified routes/history/tools/phase-3 worker
  registration across all five levels (including lowering to Control), and
  passed real desktop/phone save-restart-readback-reset-lock Playwright flows.
  Follow-up correction excludes hidden coordinator bits from the raw restart
  alert, preserves selector edits made during an active save, fails closed
  when a runtime flag store cannot apply coordinator overrides atomically, and
  fails Office startup reconciliation when a durable pending marker cannot be
  read so the next startup retries.
- **Routing tiers.** `dynamicProfileTiers` is retired and its exact key and
  environment variable moved to the retired identity set. Dynamic routing owns
  tier editing, selection and usage refresh; flat profiles without tier metadata
  keep legacy traversal. `dynamic_agent_profiles.tiers_activation` persists
  active/dormant/unknown/legacy decisions. Startup migration reads the last
  effective retired setting (environment over retained override over profile
  default), preserves selection subdocuments and unknown metadata byte-for-byte,
  and never rewrites active chains. Dormant/unknown profiles stay flat and show
  **Activate saved tiers** (dormant) or a review prompt (unknown), persisting
  explicit activation on the profile. Review remediation restored the desktop
  and phone upgrade tests covering dormant protection rejection, explicit
  activation, unknown review/activation, and restart readback.
- **Office verdict.** `officeAgentErrorSessionVerdict` is retired to the
  retired identity set; the verdict guard is always on inside Office startup and
  the immediate-disabled branch is gone. Read errors at failure time keep the
  run claimed and park the failure with a durable `agent_error.deferred` marker
  for bounded retry. Startup reconciliation and late terminal session events act
  only on a claimed run with a genuine deferred marker, verify persisted session
  verdict and current ownership before the conditional failure transition, keep
  claim-lookup errors pending, preserve successor claims, and dispatch at most
  one replacement; tests cover restart while still pending and missed-event
  convergence. Follow-up review made deferred marker writes strict and retried,
  serialized marker ordering with entry consumption, and propagated settlement
  write errors so startup retries instead of dropping a pending failure.
- **QA and tests.** Review remediation reopened [task 04](task-04-qa.md) and
  the incomplete verification claims, then reran every check on the final dirty
  working tree. The focused Go command from 04 passed across all seven packages;
  the task-01/02/03 focused commands and full `internal/office/service` and
  `internal/backendapp` suites passed, as did the full changed-package Go suites
  (runtimeflags, profiles, config, settings controller/store, dynamic and
  runtime). The Vitest command passed 277 tests across 38 files after adding
  retired-key contract, default-autonomy reset, mixed-prefix restart and
  in-flight selector-edit tests. Typecheck, lint, i18n
  checks, specification lint/validation and `git diff --check` passed.
  `agentctl-linux-amd64` and `mock-agent-linux-amd64` host builds passed.
  Playwright evidence included 15 managed host tests (feature-toggles restart,
  turn-ledger flag, canvas host origins, background work viewer/process end),
  desktop and phone coordinator-level flows, desktop and phone tier upgrades,
  3 dynamic-profile card tests, 2 disabled SSH/canvas opt-out tests, 3 phone
  feature-toggle restart tests, a post-change candidate-switch API/UI/restart
  matrix for all three candidates, and 2 container SSH trust/enrollment tests
  (managed enrollment survived restart and launched a reusable executor; the
  shared route required explicit trust and successful access). No verification
  gaps remain for the recorded checks in this plan.
- **Graduation assessment.** Keep all three existing default-on controls; do not
  graduate any in this change. `features.agentBackgroundWork` remains the
  strongest candidate, but real provider workloads and operator reliance on the
  opt-out still need evidence before removing it. Retain independent
  `features.canvases` and `features.sshConnectionManager` controls because they
  gate high-risk execution and remote trust separately. Canvas origin isolation,
  explicit opt-out and SSR disabled paths, background-work endpoint/UI
  disables, SSH disabled checks and managed trust/enrollment were rerun after
  the convergence changes and passed; details and counts are recorded in
  [04](task-04-qa.md).
