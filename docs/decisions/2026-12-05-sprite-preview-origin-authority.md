# ADR-2026-12-05-sprite-preview-origin-authority: Use the Sprite URL as the preview origin authority

**Status:** accepted
**Date:** 2026-12-05
**Area:** infra

## Context

The Sprites proxy delivers the public hostname in `X-Forwarded-Host`. Kandev
compares the browser's `Origin` with the upstream `Host`. Live preview module
requests received `403` when those hostnames differed.

## Decision

Use the exact HTTPS origin from the Sprite record returned by the authenticated
provider API. Supply it when the preview service starts. Apply it in the
common browser origin policy for HTTP and WebSocket requests.

Keep the public readiness check in the deploy command. It fetches the page and
entry module from the assigned Sprite as data before the command reports success.
The fork build and deploy processes use the existing credential boundary.
[Fork build isolation](2026-09-07-isolate-fork-preview-builds.md).

## Consequences

Each deployment owns one public origin. The preview policy compares a browser
origin with that value, including when its hostname matches the internal host.
A public gateway failure can fail the preview job after internal readiness.

## Alternatives considered

- Preserve the public `Host` at the ingress. This depends on a provider routing
  control that the preview service API does not expose.
- Trust the proxy's forwarded hostname. This requires a verified and stable
  ingress peer identity and changes the backend's general proxy trust boundary.
- Allow static assets independently of the origin check. The gateway still
  needs an origin trust decision for the same preview URL.
