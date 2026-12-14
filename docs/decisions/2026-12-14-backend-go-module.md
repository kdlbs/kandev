# ADR-2026-12-14-backend-go-module: Match the backend module to its source directory

**Status:** accepted
**Date:** 2026-12-14
**Area:** backend

## Context

[Issue 5869](https://github.com/kdlbs/kandev/issues/5869) raised a provenance concern.
The [original module](https://github.com/kdlbs/kandev/blob/ba919305c2ea38bc43140a20ba4fc7c531a89e75/backend/go.mod)
uses a GitHub account whose control by Kandev is unverified. Local builds resolve
self-imports from source. External discovery can query that account instead.
No evidence of a compromised release motivated this decision.

## Decision

Use the repository path plus the directory containing the backend go.mod,
`github.com/kdlbs/kandev/apps/backend`. Build commands from the checkout.
Keep the independently versioned plugin SDK as the supported Go dependency.
See [Go module paths](https://go.dev/ref/mod#module-path) and the
[platform design](../specs/platform/system-design/backend-go-module.md).

## Consequences

Source consumers must migrate in lockstep with the backend revision. Package
identities in stack traces, build information and test reports change. No
backend tags, standalone install promise or plugin protocol change follows.

## Alternatives Considered

- Keeping the old path minimizes churn but leaves external lookup ambiguous.
- Using the repository root omits the module subdirectory. Moving go.mod to
  the root would also change package layouts and build boundaries.
- An alias via replace cannot redirect downstream resolution because Go
  [applies replacements from the main module](https://go.dev/ref/mod#go-mod-file-replace).

## Related artifacts

- [Requirements](../specs/platform/requirements/backend-go-module.md).
- [System design](../specs/platform/system-design/backend-go-module.md).
- [Implementation plan](../plans/backend-go-module/plan.md).
- [Published plugin SDK decision](2026-10-09-published-plugin-sdk.md).
