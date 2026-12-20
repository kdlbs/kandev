---
id: "01-connection-page"
title: "Unify SSH connection details and access"
status: done
wave: 1
depends_on: []
plan: plan.md
requirements:
  - REQ-EXECUTORS-SSH-CONNECTIONS-004
acceptance_criteria:
  - AC-EXECUTORS-SSH-CONNECTIONS-004.22
  - AC-EXECUTORS-SSH-CONNECTIONS-004.23
system_design:
  - ../../specs/executors/system-design/ssh-connection-management-ui.md
---

# Unify SSH connection details and access

1. Extend the existing detail and navigation tests first. Open the same ID through each historical section link and through the collection. Assert one access workflow, the correct endpoint and zero probes on entry. Exercise Edit, Cancel, save, Back and the return from identity selection.
2. In manager-detail and the manager navigation hook, render one saved view. Retain the existing draft and editor paths. Reuse the connection summary, access state, request handlers and badge. Remove duplicate login controls and obsolete detail navigation.
3. Keep trust review, changed-key warnings and optional enrollment inline. Reveal diagnostic evidence on failure. Keep host-key acceptance explicit. Clear secret input when leaving enrollment or switching records.
4. Update affected instructions in docs/public/executors.md and synchronize modified UI strings across locales.
5. Extend existing desktop and mobile SSH management layout and access setup Playwright scenarios. Exercise ready, untrusted and rejected connections with disposable fixtures. Verify keyboard access, wrapped fingerprints, one page scroller, focus on navigation and a single failure announcement. Run the affected unit and browser suites, web typecheck and localization checks in an 8 GB systemd scope.

## Verification

The scoped web suite passed all 115 tests. Type checking, changed-file lint, localization, the production build and public documentation validation passed. Desktop Chromium and an emulated Pixel 5 opened the deployed page on the isolated lab. Both signed in through Ready connection, exposed an actionable local setup issue, and offered host inspection after a real fingerprint mismatch. The lab retained its saved fingerprints.

The Playwright suite covered 28 desktop and 17 mobile SSH settings cases. Both projects exposed a duplicate Edit button on an incomplete connection. The affected cases passed after removing the duplicate. The runs used freshly built app assets and skipped the freshness check for an unused Send Now fixture whose build exceeded the 8 GB memory cap.

## Journey review and follow-up

An independent desktop and phone review reproduced three regressions on the seeded lab. Opening trust or installation removed the setup report. A saved verified connection displayed a previous installation failure next to current login status. Running a setup check dropped keyboard focus.

The revised sections preserve the report through review and cancellation. Earlier failed installation is available on demand. Current and uncertain results remain visible. Dividers mark the setup and access regions. Deliberate reveals use a 150 ms fade with reduced-motion support.

The prior bundle failed the new browser continuity checks. The updated QA bundle passed all 14 desktop and seven phone scenarios in the affected suites, and the scoped web suite passed 118 tests. An independent replay on the deployed lab confirmed result retention, focus, separation and reduced motion. The production lab also passed live SSH login and host-key mismatch checks on desktop and phone.
