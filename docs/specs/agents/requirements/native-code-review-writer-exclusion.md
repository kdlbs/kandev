---
status: draft
system: agents
created: 2026-12-02
owners:
  - kandev
---

# Native Code Review Writer Exclusion Requirements

## Overview

A workflow step can run a native [code review](native-code-review.md) when a
task enters it. The review adds an independent signal only when the reviewer
is a different model from the one that wrote the change. Today the reviewer is
chosen from the step profile, the code-review utility agent, and the user
default without looking at the writer, so a review can silently run on the
writer's own model. This document defines an opt-in, off-by-default setting
that excludes the writer from workflow-step reviewer selection.

## Terminology

- **Writer:** the execution of the session whose workspace the review reads,
  identified by its logical agent profile, its concrete execution profile, and
  its agent and model as recorded on the session.
- **Distinct reviewer:** a reviewer candidate whose concrete profile is not the
  writer's and whose effective agent and model differ from the writer's.

## Requirements

### REQ-AGENTS-NATIVE-CODE-REVIEW-WRITER-EXCL-001: Workflow reviewer distinct from the writer

**Intent:** When an operator opts in, a workflow-step review never runs on the
writer's own model, and the operator can see when no distinct reviewer exists.

#### Acceptance criteria

- **AC-AGENTS-NATIVE-CODE-REVIEW-WRITER-EXCL-001.1:** The runtime feature flag `features.reviewWriterExclusion` (`KANDEV_FEATURES_REVIEW_WRITER_EXCLUSION`) SHALL default to off in every embedded profile. While it is off, reviewer selection and dispatch SHALL be unchanged.
- **AC-AGENTS-NATIVE-CODE-REVIEW-WRITER-EXCL-001.2:** While the flag is on, when a `run_code_review` step-entry action starts a review, the system SHALL read the writer from the reviewed session and SHALL skip a reviewer candidate whose concrete profile is the writer's, or whose effective agent and model are the writer's. It SHALL keep the existing precedence (step profile, code-review utility agent, user default) and the order of the remaining dynamic candidates.
- **AC-AGENTS-NATIVE-CODE-REVIEW-WRITER-EXCL-001.3:** While the flag is on, when every configured reviewer candidate matches the writer, or the writer's agent and model cannot be read, the system SHALL NOT start the review and SHALL report `review_agent_unavailable`. No findings SHALL be written and the task SHALL still enter the step.
- **AC-AGENTS-NATIVE-CODE-REVIEW-WRITER-EXCL-001.4:** While the flag is on, the exclusion SHALL also apply to dynamic fallback candidates during the review and to the concrete profile re-read before each attempt. A candidate with no model SHALL use the existing same-agent utility default for the check, and the review SHALL run exactly that model. An executor path that cannot carry the checked model SHALL refuse the candidate with `review_agent_unavailable`.
- **AC-AGENTS-NATIVE-CODE-REVIEW-WRITER-EXCL-001.5:** Manual reviews started from the UI and agent-published reviews SHALL keep their existing selection whether the flag is on or off, including a task changed by a person with no agent writer.
- **AC-AGENTS-NATIVE-CODE-REVIEW-WRITER-EXCL-001.6:** While the flag is on, a manual review started by a task session through `run_code_review_kandev` SHALL exclude the calling session's writer, read from the trusted session record and never from the payload, with the same rules as 001.2 to 001.4. A review of another task SHALL exclude that task's primary session writer. A review started over the trusted external MCP transport SHALL exclude the task's primary session writer when it has an agent profile and SHALL exclude nothing when a person wrote the changes. If the calling session's writer cannot be read, the review SHALL NOT start.

## Out of scope

- Delivering findings back to the writer session.
- Ranking reviewer candidates beyond removing writer matches.
- Office participant review, covered by its own author exclusion.
- A per-step or per-workspace setting; the flag is installation-wide.
