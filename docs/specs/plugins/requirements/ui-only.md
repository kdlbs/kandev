---
status: active
system: plugins
created: 2026-12-26
owners:
  - kandev
---

# Native UI-only plugins

## Overview

An author can distribute a trusted browser contribution without shipping a
server executable. Plugins owns admission, execution eligibility and removal.
Each consuming surface keeps its native default and its own authorization.

An **operator** has instance plugin administration rights, including the
supported local equivalent. A **candidate** is inert until explicitly trusted
for a trial. **Active** means admitted for compatible clients. **Loaded** is
a result in one browser. A **previous version** passed activation before the
current one and remains available for reviewed rollback.

## Requirements

### REQ-PLUGINS-UI-ONLY-001: Portable package admission

- **AC-PLUGINS-UI-ONLY-001.1:** Both ordinary and platform-only packing shall
  accept an explicit `package_kind: ui-only` with one native browser entry.
  Verification and installation shall reject ambiguous kinds, incompatible
  declarations, unsafe or incomplete payloads and failed integrity checks.
  A host below the declared minimum shall refuse installation before execution.
- **AC-PLUGINS-UI-ONLY-001.2:** With the discriminator absent, existing binary,
  remote, theme and isolated web app contracts shall remain unchanged. Missing
  required executables shall still fail. A previously packaged binary shall
  install, start, update, restart, disable, re-enable and uninstall alongside
  a UI-only plugin without rebuilding or changing its manifest.

### REQ-PLUGINS-UI-ONLY-002: Operator control and recovery

- **AC-PLUGINS-UI-ONLY-002.1:** Installation and discovery shall never run new
  UI-only code. Only an operator reviewing the exact artifact and same-origin
  risks can authorize a trial. Reject stale approvals, silent kind changes,
  unattended updates and permission escalation. No UI-only lifecycle operation
  shall launch a process, register a backend provider or grant backend access.
- **AC-PLUGINS-UI-ONLY-002.2:** Only successful initialization of the reviewed
  candidate in the operator's browser and a current durable promotion shall
  change the active revision. Rejection, timeout, conflict, failed persistence
  and interrupted trials shall preserve the last valid selection or native
  fallback. A lost response shall be resolvable without repeating activation.
  A reviewed rollback shall restore retained valid bytes under the same installation.
- **AC-PLUGINS-UI-ONLY-002.3:** Restart shall resume only eligible active
  versions. Disabled startup, downgrade, corruption or missing files shall
  leave native access available without importing affected code. Disable shall
  preserve recoverable data. Removal shall retire access and clean only owned
  resources, report incomplete cleanup and permit safe retry. Existing work,
  history, unrelated plugins and running sessions shall survive.

### REQ-PLUGINS-UI-ONLY-003: Browser experience and shared instances

- **AC-PLUGINS-UI-ONLY-003.1:** Desktop, tablet and phone Settings shall
  distinguish installed, pending review, loading, active, local failure and
  disabled states. Show source, version, digest and instance-wide risk before
  execution. Support cancellation, retry, rollback when eligible, disable and
  confirmed removal by keyboard and touch with announced results, restored
  focus and no horizontal overflow. A failed view shall leave host controls usable
  when the browser remains responsive.
- **AC-PLUGINS-UI-ONLY-003.2:** Each compatible tab shall reconcile the current
  authorized revision on change and reconnect, retire stale work and fall back
  locally on failure. Old clients shall remain native. Personal choices shall
  stay private across users, workspaces and account changes. Revocation shall
  block future protected access and clear affected UI on notification or resync
  without interrupting another user's authorized work.

## Exclusions

No sandbox, publisher authentication, guarantee of interrupting hung JavaScript,
global browser transaction, new domain storage, Files permissions, default
promotion, SDK release or change to existing package trust policy.
