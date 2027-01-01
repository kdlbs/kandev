---
id: 01-archive-budgets
title: Bound archive installation and registry verification
status: done
wave: 1
depends_on: []
plan: plan.md
acceptance_criteria:
  - AC-PLUGINS-PACKAGE-INTEGRITY-002.1
  - AC-PLUGINS-PACKAGE-INTEGRITY-002.2
requirements:
  - REQ-PLUGINS-PACKAGE-INTEGRITY-002
system_design:
  - ../../specs/plugins/system-design/package-integrity.md
---

# Task 01: Bound archive installation and registry verification

## Scope and acceptance

Apply the 256 MiB total to direct runtime installs, preserve the per-file and download limits, return a client error for either archive order and keep the registry at 200 MiB. No changes to the archive format or rendered UI.

## Verification

Run from `apps/backend` with the original and rebuilt Session Cost 0.13.0 archives.

- `go test -trimpath ./internal/plugins/pkgtar ./cmd/plugin-package-verify` covers archive inspection, extraction and verification.
- `go test -trimpath -tags fts5 ./internal/plugins -run TestInstallSizeErrorReturnsBadRequest` checks HTTP 400 for both error paths.
- `go run ./cmd/plugin-package-verify --expected-id kandev-session-cost --expected-version 0.13.0 --archive "$ARCHIVE"` rejected the original and accepted the rebuild.
