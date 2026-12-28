---
id: "06-e2e-docs"
title: "End-to-end proof and public docs"
status: done
wave: 5
depends_on: ["04-helper", "05-settings-ui"]
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-MACHINE-ENROLL-001
  - REQ-EXECUTORS-MACHINE-ENROLL-002
  - REQ-EXECUTORS-MACHINE-ENROLL-003
  - REQ-EXECUTORS-MACHINE-ENROLL-004
  - REQ-EXECUTORS-MACHINE-ENROLL-006
  - REQ-EXECUTORS-MACHINE-ENROLL-007
acceptance_criteria:
  - AC-EXECUTORS-MACHINE-ENROLL-001.3
  - AC-EXECUTORS-MACHINE-ENROLL-001.5
  - AC-EXECUTORS-MACHINE-ENROLL-002.1
  - AC-EXECUTORS-MACHINE-ENROLL-002.3
  - AC-EXECUTORS-MACHINE-ENROLL-002.4
  - AC-EXECUTORS-MACHINE-ENROLL-003.1
  - AC-EXECUTORS-MACHINE-ENROLL-004.3
  - AC-EXECUTORS-MACHINE-ENROLL-004.4
  - AC-EXECUTORS-MACHINE-ENROLL-004.5
  - AC-EXECUTORS-MACHINE-ENROLL-006.2
  - AC-EXECUTORS-MACHINE-ENROLL-006.4
  - AC-EXECUTORS-MACHINE-ENROLL-007.2
system_design:
  - ../../specs/executors/system-design/remote-machine-enrollment.md
---

# Task 06: End-to-end proof and public docs

## Summary

Prove the issue's manual scenario with real helpers through the dashboard on
desktop, on a phone, and from a clean Linux container. Document setup, trust,
and revocation for users.

## In scope

- `e2e/tests/remote-machines/enrollment.spec.ts` (`chromium`): create a link and
  spawn three real `agentctl connect` processes. The secret goes through piped
  stdin, and two processes start at the same time. Leave the first pending and
  approve the second, then the first. Enroll the third later. Kill one helper
  (it becomes `ended`) and revoke another (its process exits 2). Close the link
  with a fourth claim pending (it becomes `expired`, and new attempts fail), and
  assert that the remaining approved machine stays `online`. Repeat with a
  short expiry.
- `e2e/tests/remote-machines/mobile-enrollment.spec.ts` (`mobile-chrome`):
  create a link, then approve and revoke at Pixel 5 width.
- `e2e/tests/remote-machines/containers/bootstrap.spec.ts` (`containers`): in a
  clean container, run `script -qc "curl -fsS <addr>/m/<code> | sh"` with the
  secret and confirmation on the PTY. Assert the digest check, the absence of a
  leftover temporary directory after exit, and that the machine reaches `online`.
- Add the containers pattern to `playwright.config.ts` and the CI containers
  manifests.
- Add `docs/public/remote-machines.md` and its `meta.json` entry, written
  through `/docs-maintainer`.

## Out of scope

- macOS automation. Darwin is covered by the manual verification in the issue.

## Acceptance

- All three specs pass locally. The containers spec appears in a CI containers
  shard manifest.
- The docs page covers creating a link, the command, the secret prompt,
  fingerprint matching, states, revocation, address rules, and the flag.

## Verification

```bash
(cd apps/web && pnpm e2e:run tests/remote-machines/enrollment.spec.ts)
(cd apps/web && pnpm e2e:run --project mobile-chrome tests/remote-machines/mobile-enrollment.spec.ts)
(cd apps/web && KANDEV_E2E_CONTAINERS=1 pnpm e2e:run --project containers tests/remote-machines/containers/bootstrap.spec.ts)
python3 scripts/list-docs.py validate
```

## Files likely touched

- `apps/web/e2e/tests/remote-machines/**`
- `apps/web/e2e/playwright.config.ts`, the CI containers manifest files
- `apps/web/e2e/helpers/remote-machine-helper.ts` (process spawn and cleanup)
- `docs/public/remote-machines.md`, `docs/public/meta.json`

## Dependencies

Tasks 04 and 05.

## Risks

- The container must reach the backend through a private address such as
  `host.docker.internal`, mapped to an RFC 1918 address. The link address
  overrides the browser origin for this.
- Each spec must kill its helper processes in teardown to avoid leaking
  processes between workers.

## Parallelism

`sequential`

## Inputs

- `/e2e`, `/mobile-parity`, `apps/web/e2e/README.md`, and
  `e2e/fixtures/ssh-test-base.ts`.

## Results

Done on 2026-12-14.

- `pnpm e2e:run tests/remote-machines/enrollment.spec.ts`: 2 passed (`chromium`).
- `pnpm e2e:run --no-build --project mobile-chrome tests/remote-machines/mobile-enrollment.spec.ts`: 1 passed.
- `KANDEV_E2E_CONTAINERS=1 pnpm e2e:run --no-build --project containers tests/remote-machines/containers/bootstrap.spec.ts`: 1 passed. The container runs on the host network, so the loopback link address is private.
- `pnpm exec tsx e2e/scripts/plan-shards.ts`: the container spec lands in containers shard 4. The `containers` project pattern is the only change needed; the manifests are generated.
- Playwright `--list` across `chromium`, `mobile-chrome`, and `containers`: 0 discovery errors, each spec in its own project.
- `node scripts/validate-public-docs.mjs` and `node --test scripts/validate-public-docs.test.mjs`: pass. `docs/public/coverage.json` gains a `remote-machine-enrollment` area.
- Deviation: the "short expiry" repetition is not an E2E step, because the minimum link lifetime is 15 minutes. `TestPendingConnectionExpiresWithLink` covers the expiry timer with a fake clock.
