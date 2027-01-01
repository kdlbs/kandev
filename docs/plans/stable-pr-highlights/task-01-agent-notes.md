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
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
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

- `node --test scripts/release/pr-changelog-validation.test.mjs` passed all 12 cases.
- The [highlight recipe](../../../.agents/skills/pr/references/release-highlights.md) passed on PR 5887 with both input variables initially unset. It fetched the exact base and validated the committed note.
- Live fork write restrictions were not exercised. The read-only path remains documented guidance.
- `python3 scripts/list-docs.py validate` and `python3 scripts/lint-spec-files.py --all` passed.
- `git diff --check` passed without whitespace errors.
