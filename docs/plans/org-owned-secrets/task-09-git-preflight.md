---
id: "09-git-preflight"
title: "Git environment preflight"
status: done
wave: 9
depends_on: ["08-main-integration"]
plan: "plan.md"
requirements:
  - REQ-WORKSPACES-ORG-SECRETS-002
  - REQ-WORKSPACES-ORG-SECRETS-003
  - REQ-WORKSPACES-ORG-SECRETS-004
acceptance_criteria:
  - AC-WORKSPACES-ORG-SECRETS-002.3
  - AC-WORKSPACES-ORG-SECRETS-003.1
  - AC-WORKSPACES-ORG-SECRETS-004.1
system_design:
  - ../../specs/workspaces/system-design/org-owned-secrets.md
---

# Task 09: Git environment preflight

## Outcome and baseline

Investigate Greptile comment 4841471747 on integrated head `c93eb11cb5cbfd5c49925725259a0593e271d485`. CodeRabbit subsequently completed its review; task 10 covers those findings. Guarded workflow and automation readability preflight currently pass empty policy-validation results into value-dependent Git parsing. Valid Org-backed counts/keys are rejected. Keep validation non-executable and preserve current personal/Shared behavior and final runtime validation.

## Plan

1. Extend native remote-auth admission and automation fixtures with Org-backed Git counts/keys. Reproduce rejection before production changes, prove no personal fallback or preflight exposure, and verify actual runtime composition with real synthetic values.
2. Add one bounded non-executable preflight operation to the existing environment owner. Reuse its source selection, conflict and indexed shape validators; resolve each selected secret once. Distinguish available plaintext from policy/readability-only proof. Revalidate known values through the existing shape parser; retain unresolved references for shape-only checks. Return availability booleans, discard temporary known values, and keep final runtime Resolve unchanged.
3. Use that operation in the two affected preflight consumers. Personal values retain value-dependent validation; Org and policy-only Shared results remain unknown rather than empty executable values. Reject conflicts before any callback, preserve cancellation/error redaction and duplicate-source selection, and test malformed known Git values plus final malformed deferred values.
4. Run focused RED/GREEN, affected environment/remote-auth/lifecycle race checks, changed-Go lint and spec checks. Wait for the complete current-head CodeRabbit review before batching delivery. No storage, browser, public UI or feature-policy change requires repeating conformance or screenshots.

The simpler alternatives are weaker: skipping Git checks whenever an Org reference exists would also skip known personal/literal checks, while synthetic counts/keys would duplicate Git composition rules. A shared preflight is justified by these two existing consumers and reuses the maintained validators; no new credential resolver or configuration is added.

## Results

The original remote-auth and automation regressions failed because policy-only Org proofs were parsed as empty Git counts/keys. The new preflight keeps those values unknown and final runtime composition remains strict, including a malformed deferred-count control. Full environment and remote-auth race suites passed on the integrated source; focused native lifecycle cases passed. Validation records no task exposure and never falls back to personal storage.

Reproduce from `apps/backend` (with the repository toolchain):

```bash
TMPDIR=/private/tmp GOMAXPROCS=4 go test -trimpath -race -p 2 ./internal/agent/runtime/environment ./internal/agent/remoteauth
TMPDIR=/private/tmp GOMAXPROCS=4 go test -trimpath -race -p 2 ./internal/agent/runtime/lifecycle -run 'Org|SecretBindings'
```

The complete CodeRabbit review was read before batching this change with task 10. Local completion does not imply hosted exact-head acceptance; the overall plan remains open.
