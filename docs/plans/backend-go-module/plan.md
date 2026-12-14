---
created: 2026-12-14
status: implemented
requirements:
  - REQ-PLATFORM-GOMOD-001
  - REQ-PLATFORM-GOMOD-002
  - REQ-PLATFORM-GOMOD-003
system_design:
  - ../../specs/platform/system-design/backend-go-module.md
legacy_specs: []
---

# Backend Go module migration

## Overview

[Issue 5869](https://github.com/kdlbs/kandev/issues/5869) identified ambiguous
source provenance. First make the custom packaging example independent of
module discovery. Then change the backend identity and every active consumer
in one buildable revision. The first change stays useful even if the second
must be reverted.

## Scope

Follow the [requirements](../../specs/platform/requirements/backend-go-module.md),
[design](../../specs/platform/system-design/backend-go-module.md) and
[path decision](../../decisions/2026-12-14-backend-go-module.md). Cover this
checkout, its build and test tooling, and guidance for external source users.
Exclude backend publication, SDK releases, external edits and namespace claims.

## Technical approach

Inventory active references from a fresh base. Separate package paths from
historical source, URL fixtures and diagnostic captures. Apply a deterministic
prefix rewrite only to current package identities. Review exceptions separately
from mechanical edits. Keep the module declaration, imports and enforcing
tools together. Recheck new files after any rebase. No UI or persisted state
changes are expected.

## Tests

All IDs below use the `AC-PLATFORM-GOMOD-` prefix.

| Criteria | Evidence |
| --- | --- |
| 001.1, 001.2 | Task 02 cold dependency trace, offline graph, release commands and binary metadata |
| 002.1 | `.github/scripts/backend-tests-workflow-contract_test.py` method `test_four_ordinary_shards_cover_native_packages_once_except_repository`, repository shard suite and Windows runner |
| 002.2 | Architecture lint suites and `apps/web/scripts/generate-licenses.test.ts` case for exact backend boundaries |
| 003.1 | Task 01 external staging and archive verification, repeated after migration |
| 003.2 | `scripts/pluginsdk/consumer-smoke.test.mjs` case for both backend names, local SDK smoke and `TestLegacySDKBinaryHostState` |
| 003.3 | Task 02 disposable source consumer and SDK upgrade instructions |

## Work orders

- [x] [01 Correct standalone packaging guidance](task-01-packaging.md)
- [x] [02 Migrate backend identity and consumers atomically](task-02-cutover.md) depends on 01.

## Verification results

Verified on 2026-12-14 from base `db1f69dc0648`.

- The package inventory matched all 467 pre-change entries. Cold-cache
  download and tidy traces contained neither backend identity, and the offline
  test graph assigned 1,319 backend package/test nodes to the local main module.
- Warm and cold-module offline builds reported
  `github.com/kdlbs/kandev/apps/backend` in binary metadata; the Windows
  agentctl cross-build passed.
- All 467 backend packages passed. The full suite ran as 412 packages plus 54
  remaining packages because the first invocation reached the one-hour shell
  limit. The SQLite repository package passed in 882s with the dedicated CI
  matrix's 120-minute budget.
- `make lint` reported 0 issues. Workflow, shard, architecture, license and SDK
  consumer checks passed, as did the archived legacy SDK binary and a migrated
  source consumer.
- Public docs, specification catalog, spec-file lint, `git diff --check` and
  coverage preflight passed.

Environment: Go 1.26.0 toolchain, local Linux only; no hosted CI evidence was
collected during implementation.

PR fixup:

- Architecture baseline growth comparison normalizes the one-time module-path
  rewrite while still rejecting new allowances. The 101-test architecture suite
  and the base-ref growth check passed.

## Risks

The baseline contains over 9,600 affected Go files. Review tools may truncate
large diffs. Use local inventories and full graph checks, and confirm CI sees
the work orders before merge. Expect cold build caches and changed ordinary
shard timings. Retain the SQLite split and heavy package pins. Downstream
checkout users may need to pin their prior revision until imports are updated.

## Large change delivery

The [documentation client](../../../.github/scripts/pr-docs.cjs) and
[size labeler](../../../.github/workflows/pr-size-label.yml) reject lists at
3,000 files. Expect both to report errors for this cutover. Neither appeared
among required main checks on 2026-12-14. Before submitting, recheck
`gh api repos/kdlbs/kandev/rules/branches/main`, disclose both limits and
attach local coverage results. If a gate requires either check, resolve the
hosted capacity issue separately before submission. Never skip a required check
or split imports across broken revisions.

Run from a clean task workspace containing just the proposed edits. Include
untracked delivery files. Use the actual PR base merge point for BASE when
checking committed work. A docs-only exempt result needs a second pass with
the anticipated module change to test coverage.

```bash
node <<'NODE'
const fs = require('node:fs')
const {execFileSync} = require('node:child_process')
const {validateCoverage} = require('./.github/scripts/pr-docs.cjs')
const paths = (...args) => {
  const out = execFileSync('git', args, {encoding:'utf8', maxBuffer:16*1024*1024})
  if (out && !out.endsWith('\0')) throw Error('Incomplete file inventory')
  return out.split('\0').filter(Boolean)
}
const changedFiles = [...new Set([
  ...paths('diff','--no-renames','--name-only','-z',process.env.BASE || 'HEAD'),
  ...paths('ls-files','--others','--exclude-standard','-z')
])]
const fileContents = {}
for (const f of [...paths('ls-files','-co','--exclude-standard','-z',
  'docs/plans/backend-go-module','docs/specs/platform/*/backend-go-module.md')]) {
  if (fs.existsSync(f)) fileContents[f] = fs.readFileSync(f,'utf8')
}
for (const files of [changedFiles, [...changedFiles,'apps/backend/go.mod']]) {
  const result = validateCoverage({changedFiles:files,fileContents})
  console.log(result.status,result.workOrders,result.errors)
  if (!result.ok || (files !== changedFiles && result.status !== 'covered')) process.exitCode = 1
}
NODE
```
