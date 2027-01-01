# ADR-2026-12-18-selected-task-system-metrics: Follow the active remote session in status metrics

**Status:** accepted
**Date:** 2026-12-18
**Area:** platform, frontend, protocol

## Context

ADR 0017 keeps resource sampling opt-in and publishes updates only to interested clients. Its built-in status surface displayed only the Kandev host, even when the selected task ran in a separate remote environment. Users could therefore see host readings while diagnosing remote work, or had to open another surface to identify the environment's usage.

The selected-task metrics requirement adds remote CPU, memory, and disk readings to the existing status item and task environment panel. The browser can hold stale sessions and delayed samples, so selection must use stable task, session, and execution identity. Machine facts also contain environment details that do not belong in a global metrics event.

## Decision

Keep ADR 0017's sampling, collection policy, and interested-subscriber contracts. Change the built-in metrics presentation to follow the active task: show the backend source when no task is selected or the selected task is known to run on the host; show the active session's execution source for a known remote task.

Accept a remote sample only when its task ID, session ID, and execution ID match the selected task and session. During startup, disconnect, stale or ambiguous samples, or disabled collection, keep the remote cloud marker and show placeholders with an explanation. Never substitute host readings for a known remote task. Preserve a valid zero as a reading.

Keep processor, operating-system, and capacity facts in the authorized live task-environment response, scoped to that same task, session, and execution. Do not add those facts to the global metrics stream. The status item and task environment panel share the selected remote sample; each visible surface holds subscriber interest and releases it when closed.

This decision supersedes only ADR 0017's host-only built-in presentation rule. It does not change the sampling owner, global collection settings, per-user display preference, or backend-host source.

## Consequences

Users can identify remote load in the same status item they use for host load, while exact identity checks prevent readings from a previous task or execution from being reused. The task environment panel can show machine facts without widening the global event payload. A selected remote task may show placeholders while its session or next sample is resolving, and opening both the status item and task panel shares the existing stream interest.

## Alternatives Considered

- **Keep the status item host-only:** Rejected because it presents unrelated host readings while a user is diagnosing a remote task.
- **Add an executor name or Details link to the status item:** Rejected because the shared item only needs to identify the remote source; environment facts and recovery belong in the task environment panel.
- **Publish machine facts in global metrics events:** Rejected because these facts are tied to an authorized task environment and do not belong in the global stream.
