---
status: draft
system: system-page
requirements:
  - REQ-SYSTEM-PAGE-GO-RETENTION-001
  - REQ-SYSTEM-PAGE-GO-RETENTION-002
---

# Go cache retention design

## Boundary

System page owns [retention](../requirements/go-cache-retention.md).
This proposal refines candidate selection and continuation in the
[existing design](go-cache-reclamation.md). Keep [direct deletion](../../../decisions/2026-10-02-direct-go-cache-reclamation.md),
[optional launch fallback](../../../decisions/2026-10-01-optional-managed-go-cache.md),
shared cache selection and saved policy. The busy option still accepts failed builds.
No database, API, frontend, host daemon or persisted settings change.

## REQ-SYSTEM-PAGE-GO-RETENTION-001

### Selection and removal

In storage/gocache, have cleanupSession.discoverEntry finish bounded discovery
before changing phase. Keep the 30 second deadline, 1,000 entry batches and
100,000 examinations per call across discovery, removal and final measurement.
Use the retained cursor and one fixed scan timestamp. Aggregate eligible logical
bytes and group candidates by UTC modification hour. Go updates modification
time on cache use at most hourly. Treat this as a coarse signal. Preserve
within-hour discovery order. Never parse Go's internal index as deletion authority.

Bound retained file metadata to the oldest 100,000 candidates using a heap,
tracking total bytes independently. Prefer cold candidates over hot candidates
when evicting entries from the bounded window while preserving discovery order
within each group. When this window runs out above target, start fresh discovery
with the remaining byte goal carried only for the same validated session.
Discard the goal on invalidation. On resume, validate active frames within the
bounded traversal. Before deletion authorization, validate the completed
retained directory set through a resumable cursor charged to the shared entry
budget, and validate candidate parents again when they are used. Retain the
protected root, marker and fuzz tree. Keep executable directories intact until
empty.
Check metrics.DiskUsage on the selected volume before using hot entries.
Use available divided by total, with unknown, zero total and errors taking the
conservative path. An emergency never waives the configured trigger or consent.

Above the trigger, compute floor(3 × max_bytes / 4) without integer overflow.
Walk oldest buckets to that goal, allowing the last indivisible file to cross it.
Recheck anchored parent, mount, file identity, size and timestamp immediately
before unlink, and recheck cancellation after a critical-capacity probe. On
observed churn skip changed files and continue with the plan. Folder or mount
changes invalidate the scan. See [cleanup passes](storage-cleanup-reliability.md#cleanup-passes). Reuse existing invalidation and cancellation paths. Only successful
unlinks count. Missing or competing writes can prevent an exact target. Report
measured remaining bytes or unknown, preserve errors, and prefer a complete
final measurement over earlier selection state when deciding whether the target
was met. Report protection that prevents the goal as information. Never count a protected-only remainder as resumable budget exhaustion.
Keep the same selection for explicit and scheduled passes.

### Scheduling

Keep Scheduler.run as the only timer owner. After a scheduled run reports
only Go budget exhaustion with forward progress, arm a 30 second follow-up
alongside the original full interval. Allow at most eight follow-ups per
interval. A full due run supersedes a continuation. Restrict follow-ups to the
Go provider through Runner with the existing scheduled trigger, activity checks,
mutation gate, run history and overview invalidation. Exclude quarantine purge
and unrelated providers even when idle. Capture the matching live session token
and progress while each run still owns its maintenance lease, and require that
token under the mutation gate so a manual run cannot accidentally start a new
sweep. Accept non-nil budget-exhaustion errors only when every other result and
message reports budget exhaustion alone.

Compare cursor or deletion progress across calls. Stop on no progress, real
errors, policy wake, cancellation or loss of session. Recheck the latest settings
before dispatch. Stop cancels the worker and joins it. The next normal interval
may rediscover after restart. No durable timer. A manual request continues only
within its own bounded job.
Keep historical decoding and existing progress reason codes. Test a waiting
continuation cancelled during a manual run and prove the manual owner completes.

## REQ-SYSTEM-PAGE-GO-RETENTION-002

Resolve effective GOFLAGS inside apps/backend before scripts/lint-go-changed
exports defaults. Process flags win over go env. Preserve quoted flags and
explicit -trimpath=false. Append missing -p and -trimpath defaults once.
Fail visibly on an unreadable Go configuration. Avoid eval and shell expansion.
Retain existing Make recipes and keep the cache probe's private GOCACHE.
Pass -trimpath as a command flag for the controlled reuse fixture without
replacing the caller's tool wrapper.

Add an opt-in repository diagnostic using go list -deps -test -export -json
for named packages. Warn that export can compile. Compare matched toolchain,
tags, architecture, race mode, source digests and flags across two controlled
worktrees, varying one input at a time. Deduplicate export files by identity.
Report package import names, variant counts, artifact bytes and hashed build IDs
only. Treat unknown inputs as unexplained. Compare orchestrator, lifecycle and
service samples in isolation. Leave package restructuring to measured follow-up.
Never dump the environment, clear the shared cache or infer savings from elapsed
time. Keep machine-specific parallelism outside the product.
