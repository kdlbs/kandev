---
status: active
system: executors
created: 2026-09-19
owners:
  - kandev
---

# Kubernetes Failure Recovery

## Overview

Kandev must preserve the user's Kubernetes workspace after an agent error
or a stalled control connection. This document defines recovery for established sessions
alongside the [Kubernetes foundation](../../kubernetes-executor/spec.md).
The executor system owns resource retention; task state remains task-owned.

## Requirements

### REQ-EXECUTORS-K8S-FAILURE-RECOVERY-001: Retained recovery resources

**Intent:** Keep an established Kubernetes session usable after an agent error.

#### Acceptance criteria

- **AC-EXECUTORS-K8S-FAILURE-RECOVERY-001.1:** When an established Kubernetes
  session encounters a recoverable agent failure, stopping its failed execution
  shall preserve its Pod, workspace, and credentials needed for recovery.
- **AC-EXECUTORS-K8S-FAILURE-RECOVERY-001.2:** After that failure, Resume shall
  reconnect to the retained session and preserve workspace changes, including
  after a backend restart. Cleanup shall not leave recovery referencing
  credentials that cleanup itself removed.
- **AC-EXECUTORS-K8S-FAILURE-RECOVERY-001.3:** A delayed or repeated failure for
  an earlier execution shall not stop a newer execution or delete its resources.
- **AC-EXECUTORS-K8S-FAILURE-RECOVERY-001.4:** Explicit archive, delete, and
  destructive cleanup shall retain their existing ownership verification and
  cleanup behavior. Existing operator-owned claims shall remain untouched.
- **AC-EXECUTORS-K8S-FAILURE-RECOVERY-001.5:** Missing or inaccessible retained
  credentials shall remain an actionable recovery failure; the system shall not
  silently substitute credentials, adopt another workload, or recreate an empty
  workspace as if recovery succeeded.

- **AC-EXECUTORS-K8S-FAILURE-RECOVERY-001.6:** On Kubernetes Resume, the
  resumed process shall receive current environment definitions from the profile
  recorded for its retained runtime, even if the session's selected profile has
  changed. Subsequent process starts in that resumed session shall retain that
  profile identity. Environment edits shall not change retained Pod or storage
  settings.
- **AC-EXECUTORS-K8S-FAILURE-RECOVERY-001.7:** A deleted recorded profile shall
  permit recovery without its unavailable environment definitions. Other profile
  lookup failures or a profile owned by another executor shall block Resume.
- **AC-EXECUTORS-K8S-FAILURE-RECOVERY-001.8:** Profile secret references shall
  remain unresolved until the existing launch checkpoint; recovery shall retain
  the existing environment precedence and secret-resolution rules.

### REQ-EXECUTORS-K8S-FAILURE-RECOVERY-002: Active connection recovery

**Intent:** Restore control of a running session when its local tunnel stalls.

#### Acceptance criteria

- **AC-EXECUTORS-K8S-FAILURE-RECOVERY-002.1:** When the current tunnel stops
  responding, automatic refresh shall leave time in the same attempt to
  reconnect. If the recorded Pod and running instance can be verified and
  reached in that time, control shall resume without restarting the agent,
  replacing the workspace or interrupting sibling sessions.
- **AC-EXECUTORS-K8S-FAILURE-RECOVERY-002.2:** A healthy response within the
  probe window, including a delayed one, shall preserve the existing connection.
- **AC-EXECUTORS-K8S-FAILURE-RECOVERY-002.3:** Cancellation during the probe,
  unverifiable ownership or failure before publishing a replacement shall
  leave the current session in place and allow a later refresh to retry.
  A stale attempt shall never replace a newer session.

## Exclusions

Restoring already-deleted data, changing provider error classification, changing
other executors' teardown behavior, and redesigning error presentation are outside
this contract. Fresh launch rollback remains governed by the foundation.
