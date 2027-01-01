---
status: current
system: platform
created: 2026-12-05
updated: 2026-12-05
requirements:
  - REQ-PLATFORM-PR-PREVIEW-BROWSER-001
---

# PR preview browser readiness system design

## Purpose and boundaries

Platform owns readiness across the preview command, the public network route,
and the backend. The preview command runs in the existing authorized jobs.
The fork credential boundary applies to the deployment check.
[Fork build isolation](../../../decisions/2026-09-07-isolate-fork-preview-builds.md).

## Requirement mapping

| Acceptance criteria | Design section |
| --- | --- |
| `AC-PLATFORM-PR-PREVIEW-BROWSER-001.1`, `.2` | [Preview origin](#preview-origin) |
| `AC-PLATFORM-PR-PREVIEW-BROWSER-001.3`, `.4` | [Public readiness](#public-readiness) |

## Preview origin

`deployPreviewArtifact` gets the URL from `enablePublicURL` for the expected
Sprite. It validates the provider's HTTPS hostname for that Sprite and derives
the exact browser origin. Metadata from the trusted Sprites API supplies the
origin. The deploy command passes the origin as one `ServiceRequest.Args`
element to `/app/start-kandev.sh`. The script exports it to the backend in
`KANDEV_PREVIEW_PUBLIC_ORIGIN` as a quoted value.

`buildHTTPServer` validates the optional origin once at startup and binds it
to requests before the origin middleware. An empty value selects the existing
policy. A malformed nonempty value fails startup with a configuration error.
For a configured preview, the common `httpmw` policy checks the browser's
origin against the configured scheme, hostname, and effective port. When the
preview value is empty, the policy uses `AllowedOrigin` with the request host.
Only deployment metadata supplies the configured value.

The HTTP CORS middleware, gateway WebSocket upgraders, login and host-shell
WebSocket upgrader, and authenticated plugin webhook origin check use the same
request origin policy. Proxy trust and no-origin handling stay with their
existing owners.
[Preview origin authority](../../../decisions/2026-12-05-sprite-preview-origin-authority.md).

## Public readiness

After `waitForKandev` passes against localhost, the preview command checks the
public origin. An HTTPS client with a deadline fetches `/` and reads a bounded
HTML response. It selects the Vite module entry from a `script` tag with an
asset path below `/assets/`. It resolves that path against the same origin.
The client rejects redirects and asset references that can leave that origin.
Both requests use an unauthenticated client without cookies.

The entry request sends the public origin in `Origin`. The response must have
status `200`, a JavaScript media type, and a nonempty body. The command only
needs a bounded read of the module response. It treats the HTML and module
requests as data. The runner does not execute the preview's JavaScript.

The public check has a 45-second deadline. Retry transport failures and
transient `5xx` responses with a short delay while the route starts. Reject
`403`, invalid HTML, and invalid module responses immediately. Report the
failed stage and HTTP status or transport error in the deployment log. The
deploy command emits the preview URL only on success. Both PR description
jobs already depend on the success of the deploy job.

## Compatibility

An earlier backend revision that lacks preview origin support can fail the
public check. A PR preview gains the fix when its backend includes this change
and the preview deploys again. This applies when a current trusted preview
command packages an older fork head. A failed redeploy can affect the stable
URL from an earlier revision.

## Verification

Use the Go router and gateway tests to exercise a proxy that supplies a
different upstream hostname. Use an HTTP fixture to check the deployed
entry request and verify that a `403` blocks publication. The preview job
exercises the same check against the actual public Sprite before publication.
