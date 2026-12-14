---
id: "01-agent-notes"
title: "Evaluate every PR for a highlight"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-RELEASE-PR-CHANGELOG-004
acceptance_criteria:
  - AC-RELEASE-PR-CHANGELOG-004.1
system_design:
  - ../../specs/release/system-design/pr-changelog.md
---

# Evaluate every PR for a highlight

## Summary and scope

Teach the task workflow to identify standout changes and prepare a summary when warranted and the PR skill to own creation and retries. Include an example, validation command, and a final remote-head check before merge. Correct commit guidance about what generates highlights.

## Out of scope

Publishing, changing existing tags, and changing unrelated delivery channels.

## Acceptance

Verify optional notes, PR ownership and immutable entries in the validator. Review the agent instructions for preserving human edits and reporting blocked writes.

## Verification

```bash
node --test scripts/release/pr-changelog-validation.test.mjs
```

## Files likely touched

AGENTS.md, .agents/skills/{commit,pr,pr-fixup,release}/SKILL.md, scripts/release/pr-changelog-validation.test.mjs

## Dependencies

None

## Risks

Overwriting an edited summary or enabling merge before the note lands.

## Parallelism

Sequential delivery.

## Inputs

[Release design](../../specs/release/system-design/pr-changelog.md), the criteria above and existing release fixtures. Use the snapshot in [the plan](plan.md) for examples.

## Results

The agent guidance distinguishes routine and standout changes. The validation fixture covers optional notes, wrong PR ownership and immutable entries. Read-only behavior is guidance and was not exercised on a live fork.
