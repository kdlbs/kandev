---
created: 2026-12-04
status: implemented
requirements:
  - REQ-EXECUTORS-REMOTE-AGENT-CREDENTIALS-002
system_design:
  - ../../specs/executors/system-design/remote-agent-credentials.md
legacy_specs: []
---

# Kubernetes auth setup exec fix plan

## Overview

A managed Kubernetes launch can stage a credential and then fail to run its
setup script. The executor logs a warning and continues, so the agent can
start without the configuration that the script supplies. [Issue #5737](https://github.com/kdlbs/kandev/issues/5737)

The executor system owns this fix because it provisions the session's
credentials in the Pod. The work order adds a regression test, then corrects
the exec request.
[Remote agent credentials requirements](../../specs/executors/requirements/remote-agent-credentials.md)

## Scope and technical approach

`materializeKubernetesCredentials` dispatches the auth setup script with nil
I/O fields. `liveKubernetesExecutor.Exec` derives `PodExecOptions` and the
client stream options from those fields. Kubernetes rejects the request before
the shell starts.
[Kubernetes stream validation](https://github.com/kubernetes/kubernetes/blob/v1.35.5/staging/src/k8s.io/kubelet/pkg/cri/streaming/remotecommand/httpstream.go#L45-L65)

Set `Stdout` and `Stderr` to `io.Discard` in `executor_kubernetes_files.go`.
This opens both output streams and keeps script output out of logs. Follow the
[Kubernetes auth setup design](../../specs/executors/system-design/remote-agent-credentials.md#kubernetes-auth-setup).

Fresh bootstrap and shared agentctl instance creation use the same setup exec.
The request uses the existing Pod UID, main container, session home, and
auth file. This exec uses the same stream options with either agentctl
connection transport (`port_forward` or `exec`).

The public [Kubernetes guide](../../public/k8s.md) already documents the Pod
setup and `pods/exec` permissions. The fix uses those requirements.

## Tests

| Criterion | Evidence |
| --- | --- |
| `AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-002.7` | `TestKubernetesManagedAuthSetupExecStreams` checks the setup exec and its streams after staging the session environment. |
| `AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-002.1` | The same test exercises `executor` mode with the same eligible method and records zero setup execs. |

## Work orders

- [x] [Task 01 — Open output streams for the auth setup exec](task-01-open-auth-setup-streams.md)

## Investigation evidence

On `main` at `253d340d9208`, a temporary Go probe drove the real Kubernetes
client against a loopback endpoint. The probe used a synthetic credential and
applied the Kubernetes stream rule. The original request omitted all three
streams and received HTTP 400. A Go overlay with both discard writers enabled
sent `stdout=true` and `stderr=true`, and the WebSocket exec completed.

[PR #5735](https://github.com/kdlbs/kandev/pull/5735) reports the same rejection
in a live cluster for an auth-volume recovery command. This issue concerns
the provider auth setup command during credential provisioning.

## Verification results

- The three existing credential provisioning tests listed in Task 01 passed.
- The specification catalog, specification lint, and its 36 tests passed.
- The PR documentation preflight resolved the planned change to both criteria.
- Task 01 added `TestKubernetesManagedAuthSetupExecStreams`. It failed on the
  missing output writers before the production change, then passed for managed
  mode and recorded zero setup execs in executor mode.
- The full `internal/agent/runtime/lifecycle` package passed after the change.
  The auth setup diagnostic used a loopback endpoint.

## Risks

- Auth setup scripts can print credential material. Keep both output writers
  on `io.Discard` and use the existing sanitized exec error for the warning.
