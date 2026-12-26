---
id: "02-gitlab-merge-requests"
title: "Move tasks on linked GitLab MR merge or close"
status: done
wave: 2
depends_on: ["01-workflow-pr-lifecycle-events"]
plan: "plan.md"
requirements:
  - REQ-TASKS-WORKFLOW-PR-EVENTS-001
acceptance_criteria:
  - AC-TASKS-WORKFLOW-PR-EVENTS-001.9
system_design:
  - ../../specs/tasks/system-design/workflow-pr-lifecycle-events.md
---

# Task 02: Move Tasks on Linked GitLab MR Merge or Close

## In scope

- A provider-neutral linked-change value in the orchestrator PR workflow
  handler, fed by both `github.task_pr.updated` and `gitlab.task_mr.updated`.
- A linked set covering GitHub PRs and GitLab MRs.
- Orchestrator regressions and the public workflow docs.

## Out of scope

- MR watch polling, step editor changes, and automation changes.

## Verification

- `go build ./...`, `go vet` and `golangci-lint` on the orchestrator: passed.
- `go test -race -run 'PRWorkflow|MRWorkflow' ./internal/orchestrator/`: passed.
- `go test ./internal/orchestrator/...`: exit 1. The failing tests in the
  root package (11) and `executor` also fail on the base commit; none is a PR
  or MR workflow test.
- `python3 scripts/lint-spec-files.py --all`: passed.
- `python3 scripts/list-docs.py validate`: passed.
- Not run: Playwright E2E and a live GitLab instance.
