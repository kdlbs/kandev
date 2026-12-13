---
id: "01-preview-origin-and-readiness"
title: "Fix the preview origin and public check"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-PR-PREVIEW-BROWSER-001
acceptance_criteria:
  - AC-PLATFORM-PR-PREVIEW-BROWSER-001.1
  - AC-PLATFORM-PR-PREVIEW-BROWSER-001.2
  - AC-PLATFORM-PR-PREVIEW-BROWSER-001.3
  - AC-PLATFORM-PR-PREVIEW-BROWSER-001.4
system_design:
  - ../../specs/platform/system-design/pr-preview-browser-readiness.md
---

# Task 01 — Fix the preview origin and public check

## Summary

Serve browser assets when Sprites forwards the request with an internal host.
Require a valid entry module through the public URL before deployment succeeds.

## Scope

- Pass one validated HTTPS origin from the Sprite lookup to service startup.
- Use that exact origin in the router, gateway, login/host-shell WebSocket, and
  webhook origin checks.
- Fetch the production preview entry module from the public route. Keep the
  request inside the assigned origin and bound the read and retry budget.
- Exercise the preview command for both existing deployment paths. The PR
  workflow owns credentials, fork approval, and description updates.

## Acceptance

1. The assigned origin passes CORS and a real gateway handshake with an internal
   request host. A different origin, including the internal origin, fails.
2. The public check reads the HTML and sends its origin on the module request.
   It rejects a `403`, a redirect, a foreign URL, and an empty or non-JavaScript response.
3. The preview command reaches URL output only after the public check succeeds.
   It reports the failed stage if the check cannot pass within its deadline.

## Verification

Add the router and readiness regressions first. An existing backend must return
`403` for the matching public origin with an internal host. A healthy HTML
response with a `403` module must fail the preview check.

Run these commands from the repository root.

```bash
(cd apps/backend && go test -trimpath ./cmd/preview ./internal/common/httpmw -count=1)
(cd apps/backend && go test -trimpath ./internal/backendapp ./internal/gateway/websocket ./internal/plugins -run 'Test(CORSMiddleware|BrowserRequestOriginAllowed|CheckWebSocketOrigin|HandleConnection_(AllowsTrustedOrigins|RejectsForeignOrigin|AllowsBoundPreviewOriginWithInternalHost)|WebhookAuthGate_SessionCSRFSignals|WebhookSameOriginRequestConfiguredPreviewOrigin|BuildHTTPServerRejectsMalformedPreviewOrigin)' -count=1)
python3 .github/scripts/preview-env-workflow-contract_test.py
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Files likely touched

- `apps/backend/cmd/preview/{build,deploy,sprite_ops}.go` and the public readiness
  helper and tests in that package.
- `apps/backend/internal/common/httpmw/{origin,origin_test}.go`.
- `apps/backend/internal/backendapp/{main,middleware,middleware_test}.go`.
- `apps/backend/internal/gateway/websocket/{origin,handler_origin_test}.go`.
- `apps/backend/internal/plugins/{handlers,handlers_webhook_auth_test}.go`.

## Dependencies

The Sprites service API accepts a `ServiceRequest.Args` vector. The preview
command can pass the public origin as one argument to the launch script.
Both GitHub deployment paths already call the Go preview command.

## Risks

- A single request origin policy keeps HTTP and WebSocket admission consistent.
  The test cases cover port and scheme mismatches and a missing preview value.
- The deployed page can contain contributor code. The public check reads
  bounded HTML and module bytes with an unauthenticated HTTPS client.

## Parallelism

`sequential`

## Inputs

- [Plan](plan.md).
- [Requirement](../../specs/platform/requirements/pr-preview-browser-readiness.md).
- [System design](../../specs/platform/system-design/pr-preview-browser-readiness.md).

## Results

- The preview command validates the provider-managed `.sprites.app` URL
  against the expected Sprite name, exports the canonical HTTPS origin to the
  backend, and checks the public HTML and entry module before it returns the
  URL.
- The backend binds the configured origin once and applies it to CORS,
  WebSocket upgrades, login/host-shell WebSocket upgrades, and plugin webhook
  session checks. An empty value keeps the request-host policy; a malformed
  value fails startup.
- The public check validates the HTML media type, parses active HTML-namespace
  module scripts with `golang.org/x/net/html`, ignores commented, templated,
  noscript, SVG, padded-type, and data-attribute lookalikes, applies same-origin
  base hrefs, and keeps the resolved escaped asset path on the assigned origin.
  Interrupted response bodies retry; response-size and format failures stay
  terminal.
- Preview origin ports are canonicalized from their integer value, including
  default and zero-padded forms.
- Deployment service requests carry the validated origin in
  `ServiceRequest.Args`, and the public readiness gate withholds the URL on
  failure.
- `go test -trimpath ./cmd/preview ./internal/common/httpmw -count=1` passed.
- The backendapp, gateway, plugin, and configuration package tests passed,
  including `TestCORSMiddlewareConfiguredPreviewOrigin`,
  `TestBrowserRequestOriginAllowedUsesBoundPreviewPolicy`,
  `TestHandleConnection_AllowsBoundPreviewOriginWithInternalHost`,
  `TestWebhookSameOriginRequestConfiguredPreviewOrigin`, and
  `TestBuildHTTPServerRejectsMalformedPreviewOrigin`.
- The preview package tests exercise `deployService`,
  `completePreviewDeployment`, origin binding, port canonicalization, active
  entry selection, base href handling, and the public readiness failures.
- The public readiness tests cover the assigned-origin request, non-HTML pages,
  inert entries, `403`, redirects, empty and non-JavaScript modules, foreign
  entry references, escaped paths, transient `5xx` retries, interrupted bodies,
  and deadline failure. Request observations are recorded synchronously.
- `python3 .github/scripts/preview-env-workflow-contract_test.py` passed eight
  tests.
- `python3 scripts/list-docs.py validate` and
  `python3 scripts/lint-spec-files.py --all` passed.
- `git diff --check` reported no issues and `scripts/lint-go-changed` reported
  zero findings.
