---
id: "01-preserve-document-capability"
title: "Preserve the document capability during DOM rewriting"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-UI-NATIVE-HTML-PREVIEW-001
acceptance_criteria:
  - AC-UI-NATIVE-HTML-PREVIEW-001.4
  - AC-UI-NATIVE-HTML-PREVIEW-001.6
system_design:
  - ../../specs/ui/system-design/native-html-preview.md
---

# Task 01 — Preserve the document capability during DOM rewriting

## Summary

Use the document capability to recognize URLs that the gateway already rewrote.
The shim still uses the fresh capability for resources that need credentials.

## In scope

- Use the already parsed session and port in `HandlePortProxy` for the
  reserved shim route. Validate the single query value with
  `validateCapability` and compare the signed user ID and role with
  `authn.FromGin`. Use the fresh value alone if this check fails.
- Pass the two values through `serveRuntimeShim` and `runtimeShim`. Let
  `shimCapabilityJS` recognize the document value for observed DOM URLs,
  including compound URL attributes and inline styles. Preserve exact decoded
  value matching and keep the existing prefix and fragment logic.
- Keep the dynamic Fetch, XHR, and WebSocket path on the fresh capability.
  Update the focused shim tests that currently assert the exact old guard.
- Serve an authenticated slow document through the real port proxy in desktop
  and mobile Playwright. Share the fixture and assertions between the projects.

## Out of scope

- Credential admission changes, new client-side validation, and token rotation.
- Upstream app or React changes.

## Acceptance

- With distinct capabilities on the document and shim, the initial stylesheet
  URL keeps the same credential. The browser requests it once and applies its
  color after the load on desktop and phone.
- A new DOM URL with an unrelated value under the capability key receives
  the fresh capability. A cookie-less runtime fetch with an app value returns
  HTTP 200. Absent or invalid document values leave the fresh capability
  available.
- Existing gateway tests pass for authorization, navigation URL rewriting,
  and credential containment.

## Regression tests

1. Add `TestPortProxyRuntimeShimRecognizesDocumentCapability` using the
   authenticated gateway in `port_proxy_auth_test.go`. Use
   `issueCapabilityWithTTL` to create a valid document value with a distinct
   expiry. Request the shim through the real route. Check that the generated
   script recognizes this value while unexpired and still carries the new one.
   Check fallback with a missing, expired, different-target, or different-user
   value. Keep the renderer expiry and fresh-only assertions in
   `proxy_rewriter_capability_test.go`.
2. Register the shared Playwright test named `loads the original stylesheet
   once across the shim capability change` in the auth and mobile-chrome
   projects. Use the isolated `backendFixture` and `setupAdmin`. Create a
   local mock-agent task through the authenticated API and wait for its
   session to become ready. Start a loopback HTTP fixture on an ephemeral port
   as in `tests/preview/preview-feedback-helpers.ts`.
3. Delay the HTML response by 1.2 seconds. Observe the stylesheet requests
   before opening the proxy URL. Compare the capability in the injected shim
   URL with the fresh value in the shim response's scoped cookie. Assert
   inequality without logging either value.
4. Wait for page load and the cookie-less fetch result. Check the stylesheet's
   original URL, computed background, and request count. Insert a separate
   DOM asset with an app value and check its URL gains the fresh credential.
   Follow the E2E skill's causal wait pattern for the duplicate-request
   assertion. Close the fixture and restore the worker's backend after the
   test.

Run the new gateway and desktop browser tests before the fix. The gateway
test must fail on the missing document value. The browser test must fail on
the duplicate request after the page loads successfully.

## Verification

Run from the repository root. If workspace dependencies are absent, run
`(cd apps && pnpm install --frozen-lockfile)` first.

```bash
(cd apps/backend && go test -trimpath -tags fts5 ./internal/gateway/websocket -run '^TestPortProxyRuntimeShimRecognizesDocumentCapability$' -count=1)
(cd apps/web && pnpm e2e:run --project auth tests/auth/port-proxy-stylesheet.spec.ts)
```

After the correction, repeat those commands and run these checks.

```bash
(cd apps/backend && go test -trimpath -tags fts5 ./internal/gateway/websocket -run '^(TestPortProxy|TestRequireConnectionAuth.*Capability|TestRuntimeShim|TestRewrite)' -count=1)
bash scripts/lint-go-changed apps/backend/internal/gateway/websocket/port_proxy.go apps/backend/internal/gateway/websocket/proxy_rewriter.go
(cd apps/web && pnpm e2e:run --project mobile-chrome tests/auth/mobile-port-proxy-stylesheet.spec.ts)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Files likely touched

- `apps/backend/internal/gateway/websocket/port_proxy.go`
- `apps/backend/internal/gateway/websocket/proxy_rewriter.go`
- `apps/backend/internal/gateway/websocket/port_proxy_auth_test.go`
- `apps/backend/internal/gateway/websocket/proxy_rewriter_test.go`
- `apps/backend/internal/gateway/websocket/proxy_rewriter_capability_test.go`
- `apps/backend/internal/gateway/websocket/shim_probe_test.go` and
  `proxy_rewriter_webgl_test.go` if the renderer signature changes.
- `apps/web/e2e/tests/auth/port-proxy-stylesheet.spec.ts`
- `apps/web/e2e/tests/auth/mobile-port-proxy-stylesheet.spec.ts`
- `apps/web/e2e/tests/auth/port-proxy-stylesheet-scenario.ts`

## Dependencies

None.

## Risks

The observer sees both initial HTML and app-created elements. Test a valid
document capability and a cookie-less app fetch in the same browser scenario
so a key-only check cannot pass.

## Parallelism

`sequential`

## Inputs

- [Browser fidelity and authorized asset routing](../../specs/ui/requirements/native-html-preview.md#req-ui-native-html-preview-001-preview-html-with-browser-fidelity)
- [Capability continuity for document assets](../../specs/ui/system-design/native-html-preview.md#capability-continuity-for-document-assets)
- [Issue #5758](https://github.com/kdlbs/kandev/issues/5758)

## Results

Implemented the document-capability handoff and shim recognition. The gateway
validates the single shim query value for the same session, port, user, and
role before passing it to the renderer. The shim preserves observed DOM asset
URLs carrying the document or fresh capability, while programmatic Fetch, XHR,
and WebSocket requests always append the fresh capability. Added the gateway
regression and the shared desktop/mobile Playwright scenario. Review follow-up
scoped document matching to observed DOM resources so programmatic requests
keep the fresh capability, made DOM matching expiry-aware so an expired
document credential falls back to the fresh capability, and strengthened the
browser assertions with exact proxy paths, fixture response markers, and no
capability-bearing diagnostics.

- `go test -trimpath -tags fts5 ./internal/gateway/websocket -count=1`: passed.
- `go test ... -run '^TestPortProxyRuntimeShimRecognizesDocumentCapability$'`:
  failed against the old shim behavior and passed after the fix.
- `bash scripts/lint-go-changed <changed Go files>`: 0 issues.
- `pnpm e2e:run --project auth tests/auth/port-proxy-stylesheet.spec.ts`:
  passed after the fix; the pre-fix probe observed two stylesheet requests.
- `pnpm e2e:run --no-build --project mobile-chrome tests/auth/mobile-port-proxy-stylesheet.spec.ts`:
  passed.
- `python3 scripts/list-docs.py validate`, `python3 scripts/lint-spec-files.py --all`,
  and `git diff --check`: passed.
