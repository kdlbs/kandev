---
status: current
system: platform
requirements:
  - REQ-PLATFORM-PLAN-ARTIFACTS-001
---

# Plan artifact validation

## Purpose and boundaries

Platform owns parity between local commit checks and the existing required
`Harness files pass lint` job. The PR workflow owns attachment publication.

## Requirement mapping

| Requirement | Design section |
| --- | --- |
| `REQ-PLATFORM-PLAN-ARTIFACTS-001` | [Control flow](#control-flow) |

## Components and responsibilities

Use one standard-library Python CLI, `scripts/lint-plan-artifacts.py`, for
both entry points. Root `.gitignore` patterns reduce accidental staging but
are not enforcement. Document the rule in the shared plan guide and point
planning, implementation and QA instructions there. Keep Mermaid source and
concise results in Markdown, private logs in temporary storage or CI artifacts,
and sanitized, publishable captures in ignored `apps/web/.pr-assets/` for
native GitHub attachments via the PR skill. Do not inline encoded evidence.

## Data and contracts

Use a NUL-delimited raw Git diff with full object IDs, rename detection
disabled, scoped to `docs/plans/`. Ignore deletions. Check the destination
blob by ID, never a worktree path. Reject non-regular entries, known media
and archive suffixes case-insensitively (including SVG, WebP, MOV, WebM,
ZIP and compressed tar), and sizes over 1 MiB before reading content.
Require UTF-8 text without NULs; check common media/archive signatures and
SVG roots even under misleading names. Do not reject Markdown examples.

## Control flow

- Local pre-commit runs `--staged` once with `pass_filenames: false` on
  matching paths. Compare the index using `git diff --cached`, including
  initial commits and forced additions.
- In `.github/workflows/lint-harness-files.yml`, keep unconditional triggers
  and the required job name. Run `--base <sha>` against checked-out `HEAD`
  on PR and merge group events. Compare the synthetic PR merge to its first
  parent (depth two); use the event's exact `merge_group.base_sha` for the
  entire queue group, fetching that base explicitly if necessary. Do not
  assume a shallow first parent covers a multi-PR group. Keep tests running
  on push and manual dispatch without inventing a missing PR baseline.

## Failure and recovery

Exit nonzero for failed Git operations, missing objects or policy violations.
List escaped paths, reasons and how to unstage or relocate evidence. Re-run
against the corrected snapshot. Never silently skip an unavailable base.

## Persistence

No baseline file, database, generated manifest or migration. Unchanged
legacy artifacts are outside the diff.

## Security

Keep read-only permissions and `persist-credentials: false`. Use argument
arrays and validated commit IDs; never execute file contents or follow links.

## Observability

Report actionable errors on stderr without printing file contents.

## Related decisions

Reuse the existing required job and [merge queue conventions](../../../ci-merge-queue.md).
