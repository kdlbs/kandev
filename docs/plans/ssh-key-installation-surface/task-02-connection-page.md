---
id: "02-connection-page"
title: "Clarify host trust and simplify the saved connection layout"
status: done
wave: 1
depends_on: []
plan: plan.md
requirements:
  - REQ-EXECUTORS-SSH-CONNECTIONS-004
acceptance_criteria:
  - AC-EXECUTORS-SSH-CONNECTIONS-004.16
  - AC-EXECUTORS-SSH-CONNECTIONS-004.20
  - AC-EXECUTORS-SSH-CONNECTIONS-004.23
system_design:
  - ../../specs/executors/system-design/ssh-connection-management-ui.md
---

# Correct the connection page

1. Cover first, matching, and changed host keys in HostTrustReview. For a matching saved key, show the inspected fingerprint, a match result and Done. Assert zero trust requests and preserved verified status. At the service boundary make a fully established identical pin idempotent after authorization, receipt and route validation. Cover an in-use matching route, stale observation, changed key protection and migrated fingerprint-only records. Preserve the migration path that fills missing public-key evidence.
2. In ConnectionAccessLayout, place the login command and its result in the normal page flow. Put local checks below it behind a labelled disclosure. Retain reports, diagnostic link focus and the distinction between local readiness and authentication. In TrustRow use a shield-check plus Trusted and compact fingerprint disclosure. Keep missing or changed trust visible. Add an open-state chevron to the bastion summary. Verify opening or closing it preserves the saved selection.
3. Remove compounded spacing on saved details. Use the same Settings gutters, row padding and dividers as adjacent settings pages. Verify dark desktop at the screenshot proportions and phone, with the local report closed, open, failed and empty. Exercise disclosure controls with keyboard and touch. Verify focus, wrapping and preserved results. Update public instructions and localize changed copy. Run affected tests in an 8 GB systemd scope.

## Verification

The backend SSH connections suite and 119 scoped web tests passed. The browser suites covered 14 desktop and seven phone scenarios. The bastion disclosure passed focused desktop and phone retests. In the isolated lab a matching observation preserved SSH verification and no trust confirmation appeared. A changed key remained actionable and a local check did not count as a login. Browser runs used the freshness override for the unused Send Now fixture.
