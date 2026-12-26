---
status: draft
system: agents
created: 2026-10-29
owners:
  - jcfs
---

# Native Code Review Local Source Requirements

## Overview

A native [code review](native-code-review.md) reads a task's changed files from
the session workspace. This requirement covers reading that source directly from
the task's own checkout when the agentctl read is unavailable, without adding a
new source authority.

## Requirements

### REQ-AGENTS-NATIVE-CODE-REVIEW-LOCAL-SOURCE-001: Task-bound local review source

**Intent:** A review for a task whose executor is local or worktree can still
collect the task's changes when agentctl is unavailable, without gaining access
to any path the task does not already own.

#### Acceptance criteria

- **AC-AGENTS-NATIVE-CODE-REVIEW-LOCAL-SOURCE-001.1:** When the agentctl read of a task's changed files fails and the task's executor is `local`, `worktree`, or `local_pc`, a review pass SHALL read the task's own persisted checkout to collect its changes instead of failing with `workspace_unavailable`. The read SHALL pass the existing `session.exec` authorization check before agentctl or local checkout access. An authorization denial SHALL stop the local fallback. A remote executor SHALL still require agentctl.
- **AC-AGENTS-NATIVE-CODE-REVIEW-LOCAL-SOURCE-001.2:** The local read SHALL stay within the existing per-file, per-output, and total diff byte limits. The per-file limit SHALL include the index blob for staged-only changes. The reader SHALL reject a worktree path that is not an absolute local path or that carries a `..` segment. It SHALL never accept a caller-supplied filesystem path.
- **AC-AGENTS-NATIVE-CODE-REVIEW-LOCAL-SOURCE-001.3:** The local read SHALL collect working-tree, index-only, untracked, and committed changes as distinct sources. It SHALL keep multi-repository files scoped to their own repository. For an attachment with an explicit `comparison_target`, the committed read SHALL use that target's validated `ComparisonRef`. If the exact ref is unavailable, the read SHALL report the comparison as unavailable and SHALL NOT use `origin/<branch>` or the stored base instead. Without an explicit target, the existing live-branch and stored-base behavior SHALL apply.
- **AC-AGENTS-NATIVE-CODE-REVIEW-LOCAL-SOURCE-001.4:** The agentctl and local readers SHALL use the same bounded untracked-diff formatter. Identical untracked content and paths SHALL produce the same normalized diff text and hash from either reader.
- **AC-AGENTS-NATIVE-CODE-REVIEW-LOCAL-SOURCE-001.5:** When the lifecycle workspace inspector is wired, the local read SHALL use the session's current admitted workspace, the same checkout a workspace execution would use, instead of the session's persisted paths. The workspace SHALL keep the session's task and session identity and a local executor type, or the read SHALL fail. Inspection SHALL NOT repair, start, move, or create a workspace. Only when no inspector is wired SHALL the persisted session paths be used.

### REQ-AGENTS-NATIVE-CODE-REVIEW-LOCAL-SOURCE-002: Explicit and saved review sources through MCP

**Intent:** A writer that changes a backend-local Git worktree outside the
Kandev task workspace, such as a gate-slot checkout, can still get independent
review of that checkout from its task session, with results in the same task
review readback.

#### Acceptance criteria

- **AC-AGENTS-NATIVE-CODE-REVIEW-LOCAL-SOURCE-002.1:** The runtime feature flag `features.reviewMcpTools` (`KANDEV_FEATURES_REVIEW_MCP_TOOLS`) SHALL default to off in every embedded profile. While it is off, no review MCP tool SHALL be registered, `task.review.source.set` SHALL NOT be registered, a `task.review.run` request carrying source fields SHALL be rejected, and a saved source SHALL NOT be read.
- **AC-AGENTS-NATIVE-CODE-REVIEW-LOCAL-SOURCE-002.2:** While the flag is on, a Kanban task session SHALL get `run_code_review_kandev` (`task.review.run`), `set_review_source_kandev` (`task.review.source.set`), and `get_code_review_kandev` (`task.review.get`). The tools SHALL default the target task to the caller's task.
- **AC-AGENTS-NATIVE-CODE-REVIEW-LOCAL-SOURCE-002.3:** A review request with an explicit source SHALL name an existing absolute local Git worktree (`worktree_path`), a comparison base (`base_ref`), and optionally a committed head (`head_ref`). Without a head, the working tree, index-only, and untracked changes SHALL be reviewed against the base. With a head, the committed range from the merge base to the head SHALL be reviewed. UNC paths, `..` segments, missing or non-Git paths, and refs that do not resolve to commits SHALL fail before a run is created. A request carrying source fields, or sent by an MCP caller, SHALL require write access to the target task.
- **AC-AGENTS-NATIVE-CODE-REVIEW-LOCAL-SOURCE-002.4:** A writer SHALL be able to save or clear one review source per task in `task.metadata.review_source`. The target task SHALL be authorized for write before the path is examined. Clearing SHALL NOT be combined with source fields. Ordinary metadata updates and task creation SHALL NOT write or remove the saved source.
- **AC-AGENTS-NATIVE-CODE-REVIEW-LOCAL-SOURCE-002.5:** A review without explicit source fields SHALL use the saved source only when workspace collection returns no changes or is unavailable. A source saved on the task SHALL take precedence over one carried by the reviewed session's metadata. Runs and findings SHALL stay in the existing task review service, and changing or clearing a source SHALL NOT erase earlier results.
- **AC-AGENTS-NATIVE-CODE-REVIEW-LOCAL-SOURCE-002.6:** A `worktree_path` supplied through MCP SHALL resolve, after symlinks and (on Windows) case, to the target task's registered local repositories, another worktree of one of them, or a workspace or worktree path of one of its sessions on a `local`, `worktree`, or `local_pc` executor, or to a directory inside one. Any other path, including a sibling that only shares a prefix, a worktree of an unrelated repository, a repository using object alternates, or a path whose Git probe fails, SHALL be rejected as forbidden before Git validation, and no run or saved source SHALL be created.
- **AC-AGENTS-NATIVE-CODE-REVIEW-LOCAL-SOURCE-002.7:** An authenticated browser operator with workspace-management authority MAY select another backend-local checkout through `task.review.source.set` or `task.review.run`. The operator, canonical checkout, Git common directory, and refs SHALL be stored in a server-owned record in the same transaction as the selection. Collection SHALL recheck the operator's current authority and that the checkout still has the same Git common directory and root, or the source SHALL NOT be read.

AC-AGENTS-NATIVE-CODE-REVIEW-LOCAL-SOURCE-001.2 continues to govern the
task-bound fallback reader. A caller-supplied path is accepted only through
REQ-AGENTS-NATIVE-CODE-REVIEW-LOCAL-SOURCE-002. The design is
[Native Code Review Local Sources](../system-design/native-code-review-local-source.md).
