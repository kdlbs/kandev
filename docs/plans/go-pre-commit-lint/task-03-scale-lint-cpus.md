---
id: "03-scale-lint-cpus"
title: "Scale lint CPU use to the host"
status: done
wave: 3
depends_on:
  - "02-bound-local-resources"
plan: "plan.md"
requirements:
  - REQ-PLATFORM-GO-PRE-COMMIT-LINT-001
acceptance_criteria:
  - AC-PLATFORM-GO-PRE-COMMIT-LINT-001.8
  - AC-PLATFORM-GO-PRE-COMMIT-LINT-001.9
system_design:
  - ../../specs/platform/system-design/go-pre-commit-lint.md
---

# Task 03: Scale lint CPU use to the host

## Summary

Default selected-package lint to the online CPU count, up to eight, and keep
the 3 GiB memory target. Direct agents away from raw `golangci-lint` calls and
unattended chains of broad checks.

## Exclusions

CI resource settings, lint rules, package selection, host-wide queues and
OS-level memory limits.

## Acceptance

- The default follows the host CPU count, stops at eight and falls back to two.
- Explicit `GOMAXPROCS`, `GOMEMLIMIT` and `GOFLAGS=-p=N` values still win.
- Verification guidance names the wrapper as the only local backend lint entry.

## Verification

```bash
python3 scripts/lint-go-changed.test.py
bash -n scripts/lint-go-changed
python3 .github/scripts/lint-harness-files.py --all
python3 scripts/lint-spec-files.py --all
python3 scripts/list-docs.py validate
node scripts/validate-public-docs.mjs
```

## Results

- One uncached run per setting on a busy 16-CPU, 22 GB Linux host linted the
  `internal/common`, `internal/user` and `internal/system` trees with
  `GOMEMLIMIT=3GiB`. Two CPUs took 49 seconds and peaked at 2,658 MB. Eight
  CPUs took 25 seconds and peaked at 2,602 MB. Peaks exclude file cache.
- The new CPU default test failed against the previous wrapper and passed
  after the change.
