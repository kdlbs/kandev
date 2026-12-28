---
status: draft
system: plugins
created: 2026-12-26
owners:
  - kandev
---

# Recovery for trusted plugins

## Overview

An operator needs to know which part of a failed plugin still works and
whether restoring it also restores old permissions. The plugin system owns
registration, activation and Host admission. Core retains the running task,
session, workflow and credentials.

## Terminology

A trusted plugin is executable code the operator accepts with the authority
of its browser or operating system account. A replacement is a candidate for
a previously published contribution in one responsive tab. A fresh command
has a new request and idempotency identity.

## Requirements

### REQ-PLUGINS-TRUSTED-RECOVERY-001: Recovery without inherited authority

#### Acceptance criteria

- **AC-PLUGINS-TRUSTED-RECOVERY-001.1:** When a trusted replacement throws
  during initialization or offers invalid Changes registrations, consumers
  shall retain the previous ready contribution. A timed-out initializer
  shall be unable to publish late registrations.
- **AC-PLUGINS-TRUSTED-RECOVERY-001.2:** When enabling an installed native
  plugin fails to start it and storage is available, the operator shall find
  an error and persisted diagnostic. A successful explicit retry shall
  restore active status and clear the diagnostic, including after rereading
  the installation.
- **AC-PLUGINS-TRUSTED-RECOVERY-001.3:** When all supervised restart attempts
  fail, the supervisor shall report exhaustion and stop at its configured
  limit for that failure. Stopping during backoff shall prevent the next spawn.
- **AC-PLUGINS-TRUSTED-RECOVERY-001.4:** For fresh exact task updates, the
  Host shall deny a grant used outside its workspace, after revocation or
  with its former revision after reapproval, without calling the task writer.
  With the current approval and otherwise valid inputs in the approved
  workspace the update shall apply once.
- **AC-PLUGINS-TRUSTED-RECOVERY-001.5:** The support policy shall distinguish
  host defaults, explicitly trusted extensions and unreviewed code. It shall
  identify the authority and failure limits of each runtime and withhold
  support for untrusted execution and broad executable distribution while
  confinement, approval or independent recovery remains unproven.

## Out of scope

No new startup mode, automatic package or data rollback, cross-tab recovery,
untrusted runtime, distribution channel or change to the
[Changes interface](https://github.com/kdlbs/kandev/pull/6217) or [approval model](capability-approval.md).
