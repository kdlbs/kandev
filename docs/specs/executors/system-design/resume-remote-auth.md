---
status: draft
system: executors
requirements:
  - REQ-EXECUTORS-RESUME-REMOTE-AUTH-001
---

# Remote credential resume design

## Boundaries and requirement mapping

The orchestrator executor builds resume requests. Lifecycle consumes their environment definitions when launching remote processes.

| Criteria | Design section |
| --- | --- |
| AC-EXECUTORS-RESUME-REMOTE-AUTH-001.1, .2 | Request construction |
| AC-EXECUTORS-RESUME-REMOTE-AUTH-001.3 | Identity and failures |
| AC-EXECUTORS-RESUME-REMOTE-AUTH-001.4 | Current Kubernetes profile selection |

## Request construction

After restoring the recorded executor and current profile selection,
`buildResumeRequestAtCredentialBoundaryWithOptions` sends the provider
references to the lifecycle environment resolver. Fresh launch uses the
same resolver.

The optional `gh_cli_env` selection resolves before GitHub policy routing.
It supplies both GitHub token aliases under the existing Git policy.
The lifecycle resolver maps managed agent methods to their declared keys.

## Current Kubernetes profile selection

The recorded Kubernetes profile ID selects the current profile row.
Resume reloads its mode, file selections, and secret references with its
environment definitions. The current selection supersedes prior running
metadata. A missing profile or empty selection clears the prior selection.

## Identity and failures

Recorded Kubernetes metadata remains authoritative for executor, profile, and workload selection. Restoring credentials does not replace the recorded Pod or storage snapshot. [Profile environment restoration](kubernetes-failure-recovery.md#resume-environment-sources) remains a separate source of environment definitions.

Both launch and resume use the current actor and the same scope checks for a
selected agent authentication method. In `managed` agent auth mode, an
unavailable selected provider binding fails closed. In `executor` agent
auth mode, the destination owns the provider credentials.
[Agent auth mode rules](remote-agent-credentials.md#auth-mode-binding-scope-and-migration)
define the defaults and selection boundary.

An unreadable optional `gh_cli_env` selection retains its existing handling
under the separate task Git policy. Keep the current checks for profile and
repository environment secret references.

No new persistence, migration, cache, logging, or public API is required. Existing diagnostics remain unchanged; credentials must not be added to diagnostics.
