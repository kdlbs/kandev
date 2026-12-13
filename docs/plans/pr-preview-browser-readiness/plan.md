---
created: 2026-12-05
status: done
requirements:
  - REQ-PLATFORM-PR-PREVIEW-BROWSER-001
system_design:
  - ../../specs/platform/system-design/pr-preview-browser-readiness.md
legacy_specs: []
---

# Implementation plan for PR preview browser readiness

## Overview

PRs #5741, #5730, and #5724 returned `200` for HTML and `403` for the entry
module with the browser's own `Origin`. The #5741 backend returned `200` when
the same request used the public hostname as `Host`. The [deployment run](https://github.com/kdlbs/kandev/actions/runs/47475517449/job/145533908300)
passed its localhost `/ready` check and published the URL.

The preview service needs the assigned public origin for its browser origin
checks. The deployment also needs evidence that the route serves the entry
module. One work order delivers both parts through the same preview command.
[Requirement](../../specs/platform/requirements/pr-preview-browser-readiness.md),
[system design](../../specs/platform/system-design/pr-preview-browser-readiness.md).

## Scope

The preview command supplies the origin for the Sprite created for a PR. The
backend applies it to HTTP and WebSocket requests. The deploy command verifies
the public route before it returns the URL to the PR description job.

The CI workflow owns the approval rules and the fork credential boundary.
[Contributor PR automation](../../specs/ci/requirements/unified-contributor-pr-automation.md),
[fork build isolation](../../decisions/2026-09-07-isolate-fork-preview-builds.md).

## Technical approach

1. Pass the validated Sprite origin in `sprites.ServiceRequest.Args`. Add the
   startup script export in `apps/backend/cmd/preview/sprite_ops.go`.
2. Bind the typed origin when `buildHTTPServer` builds the router. Use the same
   `httpmw` origin check in CORS, the WebSocket gateway, the login/host-shell
   WebSocket, and plugin webhooks.
3. Keep the localhost `/ready` check. Add the public check after it and return
   its failure from `deployPreviewArtifact` before any successful URL output.

| Deployment | Origin source | Verification |
| --- | --- | --- |
| Same-repository PR | Metadata for the assigned Sprite | Preview deploy tests and the candidate PR run |
| Approved fork PR | Metadata read by the trusted preview command | Same Go check and fork workflow contract |
| Backend with no preview origin | Existing request host policy | Existing origin admission tests |

## Tests

| Criteria | Test evidence |
| --- | --- |
| `.1`, `.2` | `TestAllowedRequestOrigin`, `TestOriginPolicyAllowed`, `TestAllowedRequestOriginUsesBoundPolicy`, `TestCORSMiddlewareConfiguredPreviewOrigin`, `TestBrowserRequestOriginAllowedUsesBoundPreviewPolicy`, `TestPreviewOriginForSprite`, and the gateway handshake in `TestHandleConnection_AllowsBoundPreviewOriginWithInternalHost` |
| `.2` | `TestWebhookAuthGate_SessionCSRFSignals` and `TestWebhookSameOriginRequestConfiguredPreviewOrigin` cover the session webhook check with the same origin policy |
| `.3`, `.4` | `TestCheckPublicPreviewFetchesEntryModuleWithPublicOrigin`, `TestCheckPublicPreviewRejectsNonHTMLPage`, `TestCheckPublicPreviewRejectsInertEntryModule`, and the invalid-response, foreign-entry, foreign-base, escaped-path, retry, interrupted-body, and deadline cases in `public_readiness_test.go` |
| `.4` | `preview-env-workflow-contract_test.py` checks the trusted fork workflow. The deploy jobs emit the URL on command success, and the description jobs depend on that success. |

## End-to-end evidence

The preview workflow exercises the public HTTP check on the candidate's own
Sprite. When the candidate has an authorized PR preview, open it in a clean
browser session. Confirm the application renders, the entry module and CSS
return `200`, and `/ws` connects. Use the same-repository deploy run for this
check. The build, authorization, and cleanup rules for forks come from CI.

## Work orders

- [x] [Task 01 — Fix the preview origin and public check](task-01-preview-origin-and-readiness.md)

## Verification results

The documentation catalog and specification lint passed. The 36 specification
linter tests and eight preview workflow contract tests passed. The documentation
coverage preflight accepted the planned source paths.

Implementation checks passed: the preview and origin Go tests, the CORS,
gateway, and webhook regressions, and `git diff --check`. `scripts/lint-go-changed`
reported no issues. The candidate PR run remains the live end-to-end check.

## Risks

- A preview picks up backend origin support when a revision with this fix
  deploys. A stale fork head can fail the public check until it includes the fix.
- The public route can lag startup. The bounded check retries transient failures
  and reports a terminal `403` immediately.
