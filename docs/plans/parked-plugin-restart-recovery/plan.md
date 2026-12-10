---
created: 2026-12-09
status: complete
requirements:
  - REQ-PLATFORM-DURABLE-RESTART-RECONCILIATION-001
  - REQ-PLATFORM-DURABLE-RESTART-RECONCILIATION-002
  - REQ-PLATFORM-DURABLE-AGENT-DELIVERY-003
system_design:
  - ../../specs/platform/system-design/durable-restart-reconciliation.md
---

# Recover parked plugin sessions and defer prompts during startup

After a backend restart, a parked plugin workspace can retain its files and
resume token while its agent is stopped. Settle the runtime record from
confirmed provider evidence so the next launch can reuse the workspace.
Keep the guard when provider evidence is incomplete.

The prompt path also waits through two temporary conditions. The agentctl
client retries a prompt that the recovering journal refused before admission.
An overlapping Resume waits for the execution that already owns the session.

The [restart requirements](../../specs/platform/requirements/durable-restart-reconciliation.md)
and [delivery requirements](../../specs/platform/requirements/durable-agent-delivery.md)
define the ownership and no-resend constraints.

## Work orders

- [x] [Settle parked plugin owners](task-01-settle-parked-plugin-owners.md)
- [x] [Preserve prompts and execution ownership during recovery](task-02-preserve-prompt-admission.md)

Each work order has its own focused regression checks. An incorrect stop
decision can permit a second agent to start. An incorrect prompt retry can
dispatch the same instruction twice. The tests exercise each boundary with
independent fixtures.

## Verification

`python3 scripts/list-docs.py validate` and
`python3 scripts/lint-spec-files.py --all` passed. The trusted PR documentation
validator returned `covered` for the PR diff and accepted both work orders.
