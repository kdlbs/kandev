---
status: active
system: platform
created: 2026-12-05
updated: 2026-12-05
owners:
  - kandev
---

# PR preview browser readiness

## Overview

Reviewers open pull request previews to exercise a proposed change in Kandev.
Platform owns preview startup and readiness. CI owns the rules that authorize
each deployment. [CI automation](../../ci/README.md).

## Requirements

### REQ-PLATFORM-PR-PREVIEW-BROWSER-001: Usable browser previews

- **AC-PLATFORM-PR-PREVIEW-BROWSER-001.1:** When a reviewer opens the public
  URL of an authorized preview, the page loads its JavaScript and CSS.
  Browser requests from that URL can connect to the preview's WebSocket gateway.
- **AC-PLATFORM-PR-PREVIEW-BROWSER-001.2:** The preview rejects requests from
  unrelated browser origins, including the public URL of a different preview.
- **AC-PLATFORM-PR-PREVIEW-BROWSER-001.3:** A deployment verifies the HTML and
  its JavaScript entry module through the public URL before it reports success.
  It requests the module with that URL's browser origin.
- **AC-PLATFORM-PR-PREVIEW-BROWSER-001.4:** If the public check fails, the
  deployment reports the failed check and stops before publishing the preview
  link for that revision.

## Related contracts

The contributor approval and credential rules govern which builds can deploy.
The Sprites retry contract governs control plane recovery.
[Contributor PR automation](../../ci/requirements/unified-contributor-pr-automation.md),
[Sprites control plane retries](../../ui/requirements/preview-sprites-transient-retry.md).
