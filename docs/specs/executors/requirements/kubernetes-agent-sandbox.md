---
status: active
system: executors
created: 2026-11-23
owners:
  - kandev
---

# Kubernetes Agent Sandbox requirements

## Overview

A cluster operator can select Agent Sandbox for task compute in a Kubernetes executor profile. The executor owns workload selection, workspace retention, and the status that task views display. [Issue 5456](https://github.com/kdlbs/kandev/issues/5456)

## Requirements

### REQ-EXECUTORS-K8S-SANDBOX-001: Run a task in a persistent Sandbox

**Intent:** Release idle compute and preserve the task workspace across sessions.

**User story:** As a developer, I can stop a task and later resume work with my uncommitted files intact.

#### Acceptance criteria

- **AC-EXECUTORS-K8S-SANDBOX-001.1:** A Kubernetes profile defaults to Pod when the workload type is absent. Pod operations work on a cluster with no Sandbox APIs.
- **AC-EXECUTORS-K8S-SANDBOX-001.2:** A profile administrator can save an inline Sandbox or SandboxTemplate, a namespaced template reference, or a warm pool reference. The connection test identifies unsupported APIs, denied operations, and controller readiness problems.
- **AC-EXECUTORS-K8S-SANDBOX-001.3:** A task gets one admitted Sandbox. Each session has independent agentctl credentials and access to its workspace, prepare script, Git, terminals, and VS Code. A failed launch reports the cause without switching runtimes.
- **AC-EXECUTORS-K8S-SANDBOX-001.4:** Stopping the last active session releases compute. Resume restores the same persistent workspace. Stopping one session preserves running siblings. Reset rebuilds runtime state while preserving workspace data. A terminal that is already open cannot wake the Sandbox by reconnecting after Stop. The user can wake compute by explicitly resuming or creating a terminal. Opening or refocusing an idle-suspended Sandbox conversation shall leave its session state, suspension provenance, conversation identity, and workspace intact. Explicit Resume, accepted messages, and actionable external events retain their activation paths.
- **AC-EXECUTORS-K8S-SANDBOX-001.5:** Archive and delete remove only verified task-owned resources. Ambiguous identity blocks mutation. An external volume, shared template, or warm pool survives cleanup.
- **AC-EXECUTORS-K8S-SANDBOX-001.6:** Authorized users see running, pausing, paused, starting, missing, or unknown compute state separately from session state on cards, task lists, and the profile’s Active sessions view. Phone users can configure and inspect the same workloads. In Active sessions, each task link shows the current title of the task, including when compute is paused.

## Out of scope

Automatic idle timers, scheduled deletion, cluster installation, Sandbox Router, and a startup latency guarantee.
