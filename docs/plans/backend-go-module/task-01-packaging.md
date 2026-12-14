---
id: "01-packaging"
title: "Correct standalone packaging guidance"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-GOMOD-003
acceptance_criteria:
  - AC-PLATFORM-GOMOD-003.1
system_design:
  - ../../specs/platform/system-design/backend-go-module.md
---

# Task 01 — Correct standalone packaging guidance

## Summary

Make the custom plugin packaging flow usable before and after the cutover.
Follow the [official template](https://github.com/kdlbs/kandev-plugin-template/blob/main/Makefile).

## In scope

Use the docs-maintainer workflow. Show how to select a trusted pinned Kandev
tree with its SDK present. Build the plugin from its own directory, capture
absolute input and output paths, and change directory only inside a subshell
that stops on failure. Preserve host-only packaging. Check every executable
example separately from historical migration instructions.

## Out of scope

Backend rename, template edits and distribution of a new packaging binary.

## Acceptance

1. A standalone author can package using the checkout with no backend go.mod
   addition, remote fallback or change to the caller's working directory.
2. The archive verifies with the expected fixture identity and version.

## Verification

Run the revised example using the staged fixture below. Keep its command
identical to the example apart from fixture paths and names. Also try a missing
tooling directory and require failure before any Go command runs.

```bash
set -euo pipefail
node scripts/validate-public-docs.mjs
(cd apps && pnpm install --frozen-lockfile)
make -C apps/backend e2e-plugin-package
(
  backend="$PWD/apps/backend"
  tmp=$(mktemp -d)
  trap 'rm -rf "$tmp"' EXIT
  cd "$tmp"
  mkdir -p "plugin stage"
  tar -xzf "$backend/.build/kandev-plugin-e2e-1.0.0.tar.gz" -C "plugin stage"
  rm -f "plugin stage/checksums.txt"
  stage="$PWD/plugin stage"
  out="$PWD/probe.tar.gz"
  (cd "$backend" && GOPROXY=off go run ./cmd/plugin-pack -dir "$stage" -out "$out" -platform-only)
  (cd "$backend" && go run ./cmd/plugin-package-verify -archive "$out" -expected-id kandev-plugin-e2e -expected-version 1.0.0)
  if (cd "$tmp/missing" && go run ./cmd/plugin-pack -dir "$stage" -out "$tmp/missing.tar.gz" -platform-only); then exit 1; fi
  test ! -e "$tmp/missing.tar.gz"
  test ! -e go.mod
)
git diff --check
```

## Files likely touched

[Plugin authoring guide](../../public/plugins-authoring.md), custom Makefile example.

## Dependencies

None. Use Go 1.26 and the workspace pnpm version.

## Risks

Relative paths change meaning inside the checkout. A failed directory change
must never run a command from the plugin project by accident.

## Results

Implemented on 2026-12-14 against base `db1f69dc0648`, together with the Task 02
identity cutover.

- Replaced the custom packaging example with a Makefile target that builds the
  plugin from its own module, uses a fixed project-local `.build/stage` for
  cleanup and staging, captures absolute stage and output paths with `pwd`,
  checks `KANDEV_TOOLING` before running Go, and runs the pinned checkout's
  `./cmd/plugin-pack` in a subshell.
- Added direct-backend import migration guidance: imports, `require` and local
  `replace` move together; main-module replacements do not propagate.
- `make -C apps/backend e2e-plugin-package` wrote
  `kandev-plugin-e2e-1.0.0.tar.gz`. A staged repack with `GOPROXY=off` verified
  as expected id/version `kandev-plugin-e2e@1.0.0`.
- Extracted the documented Makefile target into a temporary plugin. A missing
  `KANDEV_TOOLING` failed before any Go command ran. The success path built and
  packed `acme-dashboard-0.1.0.tar.gz`, verified as `acme-dashboard@0.1.0`.
- `node scripts/validate-public-docs.mjs` validated 59 published pages.
- Environment: Go 1.26.0 toolchain, pnpm dependencies already installed.
