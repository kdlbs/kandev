---
created: 2026-12-01
status: completed
requirements:
  - REQ-AGENTS-OPENCODE-PLUGIN-001
  - REQ-AGENTS-OPENCODE-PLUGIN-002
  - REQ-AGENTS-OPENCODE-PLUGIN-004
  - REQ-AGENTS-BACKGROUND-WORK-007
system_design:
  - ../../specs/agents/system-design/opencode-kandev-plugin.md
legacy_specs: []
---

# OpenCode plugin compatibility implementation plan

## Overview

Start the Kandev plugin on new OpenCode v2 task launches at or above the 2.2.0
minimum. Use the existing handshake to bind the integration to the selected
runtime and activate supported behavior. Run the real CLI test against the
minimum and the managed default. The test selects the new binary when the
managed default changes.

Agents owns the version and behavior contract. The task background-work
projection consumes the same shell outcome on each eligible runtime.

## Design evidence

The affected session ran OpenCode 2.4.2 with the integration flag enabled.
Both the backend lifecycle and agentctl required version 2.2.0 exactly.
The workspace also selects 2.4.2 as its managed v2 default.

On December 1, 2026, an isolated copy of the packaged conformance test used
the installed 2.4.2 CLI and the checked-in artifact. It passed one test. The
test confirmed the artifact hash, user plugin configuration, and one correlated
shell result with exit code 3. It used the fixture model and receiver. Task 01
adds proof through automatic agentctl launch and the durable journal.
[OpenCode 2.4.2 release](https://github.com/anomalyco/opencode/releases/tag/v2.4.2)

## Scope

### In scope

- Stable managed and native OpenCode v2 versions from the minimum upward.
- Successful subscription setup and behavior negotiation for the actual launch.
- Ordinary ACP fallback and distinct launch diagnostics when activation fails.
- The existing Feature Toggles card and public guidance for the flag.

### Out of scope

- Runtime upgrades, changes to runtime family selection, and live plugin installation.
- Background output, shell controls, historical recovery, and new status UI.
- The separate stale badge case where an agent-started turn skips unknown-job settlement.

## Technical approach

Use one stable SemVer predicate in `internal/common/opencodeplugin` from
`openCodePluginRuntimeFor` and `process.Manager.openCodePluginRuntime`. Pass the
actual version through `OpenCodePluginRuntime`. Keep the host version comparison
bound to that launch and keep the existing flag, artifact hash, and lease checks.
Native plugin eligibility uses only an observed binary version. The tolerated
probe fallback may still build the ACP command, but it never becomes plugin
evidence.

Fix the subscription startup path in `apps/packages/opencode-plugin/src/core/core.ts`
so an immediate subscription error or closure cannot report readiness. Cancel
a pending `hello` when the subscription ends during startup. Add an activation
operation after behavior setup: the host becomes ready only then, retains the
lease's negotiated behavior set, omits unnegotiated behaviors from configuration,
and rejects their observations. Keep the existing time budget and positive
behavior negotiation. Use the current log sources to distinguish ineligible,
prepared, ready, and timed-out launches.

Remove the 2.2.0-only instruction from the backend flag risk description. Keep
the existing risk sentence and card. Update the three public help references
with the version minimum and startup fallback after the runtime tests pass.

| Launch and evidence | Behavior | Proof |
| --- | --- | --- |
| Managed v2 at the minimum or the managed default with a ready subscription | One owned shell result can settle the job | Packaged CLI through agentctl |
| Native v2 at or above the minimum with a matching version | The same plugin prepares for the detected binary | Native lifecycle and process tests |
| Below the minimum or missing version evidence, including native with a managed pin | Ordinary ACP launch | Negative lifecycle and process tests |
| Eligible version with a startup error or no negotiated behavior | Ordinary ACP and inspection | Plugin core and host tests |
| Running process adopted from an earlier launch | Preserve its existing plugin lease or ACP connection | Existing adoption contract |

## ASCII UI preview

**UI-01 OpenCode integration card risk note**

Entry on desktop and phone is Settings → System → Feature Toggles. The preview
shows the affected text inside the existing card. The phone card wraps this note
inside the settings scroll area. The existing switch and restart action use the
same placement and touch behavior as the shipped Feature Toggles cards.

```text
OpenCode integration plugin
The plugin observes native shell terminal facts
through a private loopback callback.
```

The retained risk sentence and the removal of the exact-version instruction
are required. The line break is illustrative. This view accompanies
AC-AGENTS-OPENCODE-PLUGIN-004.7.

## Tests

| Criteria | Test evidence |
| --- | --- |
| 001.1, 004.1–.4 and 004.7 | Extend `TestOpenCodePluginRuntimeEligibility` and the `TestOpenCodePluginLaunch*` cases with the floor, later releases, invalid evidence, and disabled paths. Extend the transient native-probe fallback test to keep the ACP command and leave plugin evidence absent. |
| 002.2, 002.5, 004.3 and 004.8 | Extend `core.test.mjs` and `host_test.go` to cover startup failure, a deferred read during `hello`, activation, a behavior mismatch, empty negotiation, and a version different from the selected launch. |
| 004.9 | Assert safe reason fields in the relevant lifecycle and process tests. |
| Background work 007.6 and 007.8 | Extend `TestOpenCodePluginPackagedShellOutcome` to the floor and managed default. Keep the journal outcome and capability assertions. |

## E2E tests

`TestOpenCodePluginPackagedShellOutcome` covers the running CLI, authenticated
callback, and committed result for AC-AGENTS-OPENCODE-PLUGIN-004.7 and .8 and
AC-AGENTS-BACKGROUND-WORK-007.6. Use the managed default from the same resolver
as production. Install the exact test packages into isolated directories.

Use the existing desktop and mobile Feature Toggles Playwright specs to render
the real registry entry and read its risk note. This checks UI-01 and the
operator guidance associated with AC-AGENTS-OPENCODE-PLUGIN-004.7.

## Work orders

- [x] [Task 01 Minimum version and startup fallback](task-01-minimum-version.md)

## Verification results

Catalog validation, specification lint, local link and acceptance references,
public docs validation, and the documentation diff check passed.

Implementation verification on 2026-12-02:

- `@kandev/opencode-plugin` tests (26), typecheck, build, artifact check, and
  real OpenCode 2.2.0 conformance pass.
- Targeted Go tests for the shared version predicate, native probe fallback,
  lifecycle, process, host, runtime flags, profiles, and common configuration
  pass with `-tags fts5` and
  `-run 'Test.*OpenCodePlugin|TestSupportsRuntimeVersion|TestFallbackOpenCode'`.
- `TestOpenCodePluginPackagedShellOutcome` passed through the real CLI at 2.2.0
  and 2.4.2. Each case committed one failed workload with exit code 3.
- Desktop and phone Feature Toggles Playwright checks passed against the real
  registry entry.
- `golangci-lint` on the changed Go files reported no issues.

## Risks

- A later release can change event names or payloads. Validate native event
  payloads and keep unknown activity when evidence is unavailable.
- A native binary can change after version detection. The handshake rejects a
  mismatch for that launch. The next launch can evaluate the new version.
