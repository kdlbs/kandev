---
id: "04-recovery-docs"
title: "Document helper-defect recovery"
status: done
wave: 4
depends_on:
  - "03-evidence-preflight"
plan: "plan.md"
requirements:
  - REQ-RELEASE-NPM-PUBLICATION-002
  - REQ-RELEASE-NPM-PUBLICATION-005
acceptance_criteria:
  - AC-RELEASE-NPM-PUBLICATION-002.5
  - AC-RELEASE-NPM-PUBLICATION-002.6
  - AC-RELEASE-NPM-PUBLICATION-005.2
system_design:
  - ../../specs/release/system-design/npm-publication-reliability.md
---

# Task 04: Document Helper-Defect Recovery

## Summary

Tell maintainers how to recover when the SDK publisher cannot read its own evidence.
Describe the new early evidence gate.

## In scope

- `docs/public/release-process.md`, section "Recover an SDK upload":
  document separate actions for permanent HTTP 4xx, rate limits, and transient read failures.
  A permanent 4xx requires a helper or permission fix on `main` and a same-tag backfill.
  A rate limit requires a wait before retry. A transient read during retained-history resolution uses a same-run retry.
  A transient read while verifying the retained intent can retain `never_started` and requires a same-tag backfill.
  Document that rejected attempts and skipped publish-step evidence can also authorize a later backfill.
- Same guide, early npm authentication section: describe `sdk-evidence-preflight`, its modes, and the retry action after a GitHub storage outage.
- `.agents/skills/release/SKILL.md`: one rule beside the backfill invariant with the same recovery path.

## Out of scope

- Discord and contributor-notification recovery text, which already covers backfills.

## Acceptance

1. The guide distinguishes unreadable history from missing or conflicting history.
2. The guide and skill distinguish rate-limited HTTP 429 and confirmed 403 responses from permanent 4xx defects.
3. The guide lists the evidence gate's modes and failure action.
4. The guide and skill state that a backfill may upload only after rejected or never-started evidence, including a skipped publish step with no result artifact.

## TDD cases

Documentation only. Use the validators below.

## Verification

Run from the repository root.

```bash
node --test scripts/validate-public-docs.test.mjs
node scripts/validate-public-docs.mjs
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Results

Passed on 2026-12-02: 63 public-documentation tests, 56 published pages, 476 decisions and 2181 specifications validated, all specification lint checks, and `git diff --check`.

## Files likely touched

- `docs/public/release-process.md`
- `.agents/skills/release/SKILL.md`
- This work order and its plan.

## Dependencies

Task 03 defines the gate being documented.

## Risks

- Contradicting the existing "rerun the failed SDK job" advice. Scope the new rule to unreadable history only.

## Parallelism

`sequential`

## Inputs

- [Design failure table](../../specs/release/system-design/npm-publication-reliability.md#diagnostics-and-summaries).
- [Post-merge recovery](plan.md#post-merge-recovery-of-v01060).
