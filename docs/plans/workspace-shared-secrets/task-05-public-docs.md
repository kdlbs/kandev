---
id: "05-public-docs"
title: "Public documentation"
status: completed
wave: 5
depends_on:
  - "04-shared-secrets-web-ui"
plan: "plan.md"
requirements:
  - REQ-WORKSPACES-SHARED-SECRETS-001
  - REQ-WORKSPACES-SHARED-SECRETS-002
  - REQ-WORKSPACES-SHARED-SECRETS-003
acceptance_criteria:
  - AC-WORKSPACES-SHARED-SECRETS-001.6
  - AC-WORKSPACES-SHARED-SECRETS-002.4
  - AC-WORKSPACES-SHARED-SECRETS-003.1
system_design:
  - ../../specs/workspaces/system-design/shared-secrets.md
---

# Task 05: Public documentation

## Summary

Explain Shared secrets, use policies, the read implication, and automation behavior in the public docs.

## In scope

- `docs/public/team-access.md`: update "What stays with the owner", and add Shared secrets and use policies.
- `docs/public/automation-and-mcp.md`: automations use Shared secrets without grants.
- `docs/public/security.md`: state that use implies read access.
- New screenshots captured by the Task 04 E2E specs, if the docs embed them.

## Out of scope

- Product changes.

## Acceptance

- The docs validators pass, and every changed page states the read implication and the viewer exclusion.

## Verification

```bash
node --test scripts/validate-public-docs.test.mjs
node scripts/validate-public-docs.mjs
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Files likely touched

- `docs/public/team-access.md`
- `docs/public/automation-and-mcp.md`
- `docs/public/security.md`

## Dependencies

Task 04.

## Risks

None.

## Parallelism

`sequential`

## Inputs

- `/docs-maintainer`, [Shared secrets requirements](../../specs/workspaces/requirements/shared-secrets.md).

## Results

Updated team access, automation credentials, and security docs with Shared secrets, use policies, viewer exclusion, and the read implication. Public-doc, specification, and diff validators pass.
