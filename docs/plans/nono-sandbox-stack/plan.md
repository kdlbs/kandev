---
created: 2026-12-03
status: complete
requirements:
  - REQ-PLUGINS-SANDBOX-001
  - REQ-PLUGINS-SANDBOX-002
  - REQ-AGENTS-SANDBOX-002
  - REQ-AGENTS-SANDBOX-003
  - REQ-AGENTS-SANDBOX-004
  - REQ-AGENTS-SANDBOX-010
  - REQ-AGENTS-SANDBOX-012
  - REQ-AGENTS-SANDBOX-007
  - REQ-AGENTS-SANDBOX-008
  - REQ-AGENTS-SANDBOX-009
  - REQ-AGENTS-SANDBOX-005
system_design:
  - ../../specs/plugins/system-design/sandbox-provider-v2.md
  - ../../specs/agents/system-design/sandbox-policies.md
legacy_specs: []
---

# Sandbox host review stack

Reconstruct the approved sandbox design in reviewable layers. Host draft
[#4769](https://github.com/kdlbs/kandev/pull/4769) retains the combined reference.
The Nono provider remains in its dedicated repository.

## Work orders

- [x] [SDK wire contract](task-01-sdk.md)
- [x] [Host provider dispatch](task-02-provider.md)
- [x] [Persist policy revisions and authority](task-03-policy.md)
- [x] [Own sandboxed processes in agentctl](task-04-agentctl.md)
- [x] [Persist immutable sandbox attempts](task-05-attempt-state.md)
- [x] [Authenticate filesystem approval decisions](task-06-approvals.md)
- [x] [Persist denial reports and explicit policy learning](task-07-reports.md)
- [x] [Bind audit verification to stored artifacts and trust](task-08-audit.md)
- [x] [Coordinate managed sandbox runtime and scoped connectivity](task-09-runtime.md)
- [x] [Integrate sandboxed task and utility launches](task-10-launch-adapters.md)
- [x] [Activate managed sandbox execution on the host](task-11-host-activation.md)
- [x] [Expose sandbox and command-wrapper settings](task-12-settings.md)
- [x] [Expose session evidence and operator decisions](task-13-execution-review.md)
- [x] [Deliver sandbox acceptance tooling and operator guidance](task-14-acceptance.md)

Each layer owns its tests. The managed real-agent acceptance gate records
the host, plugin, runtime, and fixture prerequisites separately.
The complete stack retains the original product acceptance requirements.
