---
created: 2026-12-06
status: done
requirements:
  - REQ-UI-NATIVE-HTML-PREVIEW-001
system_design:
  - ../../specs/ui/system-design/native-html-preview.md
legacy_specs: []
---

# Port-proxy stylesheet stability

## Overview

Keep the browser's original stylesheet request when an authenticated preview
loads its document and runtime shim in different seconds. One work order
delivers the gateway change and tests through the same session port proxy.

The [native HTML preview requirements](../../specs/ui/requirements/native-html-preview.md)
already cover browser fidelity and the authorized asset path in
`AC-UI-NATIVE-HTML-PREVIEW-001.4` and `AC-UI-NATIVE-HTML-PREVIEW-001.6`.
The [system design](../../specs/ui/system-design/native-html-preview.md#capability-continuity-for-document-assets)
defines how the shared proxy preserves the document's asset URLs.

## Evidence

With auth on, serve HTML with a stylesheet link after a 1.2-second upstream
delay. Navigate to the session port-proxy URL in a signed-in Chromium context.
`HandlePortProxy` mints the capability before forwarding the document request.
The response embeds that value in the stylesheet and shim URLs.

The shim request mints a different capability because the signed expiry uses
Unix seconds. The shim's `hcp` check matches only its own value. The observer
calls `setAttribute` with the appended credential and triggers another load.
The issue reporter observed a flash of unstyled content during this reload.
[Issue #5758](https://github.com/kdlbs/kandev/issues/5758)

A temporary Go overlay used the real gateway and auth middleware with a
loopback app and a test agentctl. The browser test recorded requests before
navigation. It checked the rendered background after load.

| Runtime shim | Desktop stylesheet requests | Pixel 5 stylesheet requests | Cookie-less fetch with an app value |
| --- | ---: | ---: | --- |
| Current | 2 | 2 | HTTP 200 |
| Checks only whether the query key exists | 1 | — | HTTP 401 on desktop |
| Recognizes the document capability during DOM rewriting | 1 | 1 | HTTP 200 on desktop and Pixel 5 |

The trial served temporary shim variants to Chromium 149. It exercised the
browser comparison with a known document capability. The work order covers the
gateway handoff and validation of that value.

## Scope

### In scope

- Stable URLs for assets that the gateway rewrites in the document.
- Credential injection for new DOM assets and cookie-less runtime requests.
- Targeted gateway and browser regression coverage.

### Out of scope

- Capability format, issuance cadence, lifetime, access policy, and cache policy.
- Preview entry points, layout, and touch controls.
- Public documentation changes. The existing preview instructions apply.

## Technical approach

In `port_proxy.go`, validate the document capability from the reserved shim
request. Use the existing validator and the authenticated user and role.
Pass the result and the newly minted capability to the shim renderer.

In `proxy_rewriter.go`, extend the DOM observer's capability check. If at least
one decoded query value matches the fresh capability, or matches the document
capability while it is unexpired, preserve the URL. Otherwise append the fresh
credential. Programmatic requests always treat the document capability as
unmatched, so Fetch, XHR, and WebSocket inputs receive the fresh credential.
This lets a dynamic URL carry an app value under the same query key and still
receive a valid credential. The server already accepts any valid value among
duplicates. [Credential-less subresource change](https://github.com/kdlbs/kandev/pull/2682)

## Tests

- `TestPortProxyRuntimeShimRecognizesDocumentCapability` checks the reserved
  route with a valid document capability and a distinct fresh capability.
  It covers fallback when the query value cannot represent this document.
  This supports `AC-UI-NATIVE-HTML-PREVIEW-001.6`.
- Existing gateway tests cover credential-less admission, query decoding and
  stripping, subtree scope, and auth-disabled rewrites.

## E2E tests

The auth and mobile-chrome projects will run the same proxy navigation
scenario. The stylesheet must load once and apply to the page. A new DOM
resource with an app value under the capability key must get a valid
credential. A cookie-less runtime fetch with the same app value must succeed.
These checks cover `AC-UI-NATIVE-HTML-PREVIEW-001.4` and
`AC-UI-NATIVE-HTML-PREVIEW-001.6`.

The scenario opens the same proxy URL used by the desktop Browser panel and
the system browser on phone. The existing mobile HTML preview also uses this
gateway. The fix is in the delivered document and shim, so the browser test
covers both viewports without a new layout or touch interaction.

## Work orders

- [x] [Task 01: Preserve the document capability during DOM rewriting](task-01-preserve-document-capability.md)

## Verification results

- The temporary browser probe reproduced the duplicate request and exercised
  the proposed comparison in desktop and mobile Chromium.
- The existing targeted gateway proxy, auth, and rewrite tests passed.
- The specification catalog, specification lint, 36 linter tests, and
  whitespace checks passed.
- The PR documentation preflight accepted the work order and its requirement
  and design references for the proposed gateway changes.

The permanent gateway regression failed against the old shim behavior and
passed with the document-capability handoff. The desktop and mobile browser
scenarios each observed one stylesheet request and the expected computed
background after the fix; the pre-fix probe observed two requests. They also
verify the fixture response marker, exact session/port proxy paths, and that a
programmatic request starting with the document capability receives the fresh
capability. The targeted gateway tests, Go lint, specification checks, and
formatting checks passed.

## Risks

- Connection auth can succeed with a cookie even if the shim query value is
  unusable. The shim must recognize a document value only after validation.
- Timing near a second boundary can hide the regression. Delay the fixture's
  document response by more than one second and check that the credentials
  differ before asserting the browser request count.
