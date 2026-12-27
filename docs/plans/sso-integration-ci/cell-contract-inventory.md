# Upgrade-cell contract inventory

Recorded at `ce3a7f5f2fd7dbc2a26c72fcfa3563b5bfdc0007`. This inventory gates
[Task 05](task-05-cell-ownership.md). Until every consumer accepts a revised
contract and equivalence is proven, every job that runs the upgrade test keeps
ten populated cells (five SQLite, five PostgreSQL). The earlier 45-cell proposal
is withdrawn; no 45-cell or 75-cell total is selected by this package.

## Consumers of ten cells per job

| Consumer | Location | Ten-cell behavior | Required before any shard change |
| --- | --- | --- | --- |
| Cell list and guard | `apps/backend/internal/backendapp/sso_upgrade_cells_test.go` (`ssoUpgradeCells`, `testSSOUpgradeCompatibility`) | Returns both engines, asserts exactly ten named cells, loads both engine fixtures, and skips the whole test without a PostgreSQL DSN | Explicit engine shard with a fixed expected set. Unsharded stays ten. A SQLite shard must not depend on a DSN by accident |
| Strict report check | `.github/scripts/sso-test-results.py` (`UPGRADE_CELLS`, `verify_upgrade_report`, `verify_ordinary_upgrade_report`) | Report cells must equal all ten | Keep strict `verify upgrade`. Add a versioned shard input whose expected set comes from the orchestration contract |
| Strict event check | Same file, `verify upgrade` selectors | Exact root and ten leaf `run`/`pass` actions | Same shard contract for JSONL |
| Full verdict | Workflow `sso-gate` | Reads job results only. It does not reconcile cells across jobs | Add cross-job reconciliation before any job owns a partial set |
| Matrix jobs | `sso-account-lifecycle-validation.yml`, ten `validate` entries | Each runs and verifies ten | Change only together with the verdict reconciliation |
| Checker tests | `.github/scripts/sso_test_results_test.py` | Ten-cell fixtures | Keep them and add shard rejection cases |
| Order 01, 02 receipts | [Team SSO plan](../team-sso/plan.md) receipt table (`upgrade-01`, `upgrade-02`) | Names ten cells in both majors' artifacts | Owner-approved new wording and new attempts |
| Order 01 check | [Task 02 account lifecycle](../team-sso/task-02-account-lifecycle.md) | Requires a ten-cell transcript without skips | Same |
| Order 05 prerequisite and check | [Team SSO plan](../team-sso/plan.md) and [Task 05](../team-sso/task-05-access-ui.md) line 726 | "Require ten populated cells per job" | Same. Order 05 is still `pending`, so its owner must accept the change |
| Binary rollback commands and Results | [Task 02 prepare](../sso-binary-rollback/task-02-prepare.md) | Unsharded `verify upgrade`; Results record ten cells per order | Commands keep working if unsharded stays strict. Receipts need refresh after input edits |
| Order 06 `upgrade-06` | [Task 06](../team-sso/task-06-official-oidc.md) and the Team SSO plan's archive-backed section | Reuses `TestSSOUpgradeCompatibility` and rejects missing comparison cells | Core 06 owner fixes its expected set before or after the switch, never during its frozen window |

## Receipts affected by the baseline change

CI no longer produces Team SSO receipts `upgrade-02` and `upgrade-03`. Existing
receipts stay as history. A new one needs a local harness run or a temporary
workflow change. The order 04 PG16 persistence-guard steps
move to the focused job. Their owner updates that wording with the next refresh.

## Historical evidence

Retained ten-cell JSONL and report members stay valid under the unsharded
checker. Do not rewrite, merge or relabel them. Any sharded result is a new
evidence shape and cannot refresh an old receipt by digest alone.

## Fingerprint baseline

`python3 scripts/plan.py next <package> --json` at the revision above:

| Package | State before this work |
| --- | --- |
| `team-sso` orders 01–04 | `invalid`: their Results are already stale |
| `team-sso` orders 05–07 | Not complete |
| `sso-binary-rollback` 01–03 | `complete` (`cf45b193…`, `e6ce5b7f…`, `703f8081…`) |

| Shared input | Declared by |
| --- | --- |
| Workflow | Team SSO 01–05, binary rollback 01 |
| Checker, checker tests, cells, harness, control, `auth_plugin_bridge_test.go` | Team SSO 01–05, binary rollback 01–02 |
| `auth_plugin_bridge_test.go` | Also Team SSO 06–07 |

Changing any harness or checker file makes the current binary rollback 01/02
receipts stale. The harness is also overlaid into prior and control builds, so
it changes their effective inputs.

## Order 06 prerequisite

The core 06 owner is task `e5c069fb-db3f-45c4-9ef7-e7258a8d94db`. Its reviewed
package plans a new workflow and checker profile. The owner reports that its
inputs are not yet frozen or published and that it is working in a separate
worktree based on `ebed523a`. Before any shared executable change, compare the
exact proposed patch and hashes with the revised 06 profile and either finish
its evidence freeze or rebaseline on the exact diff.

## Open pull requests

| PR | Head at check | Overlap |
| --- | --- | --- |
| #6269 | merged `8439cce20e74` | SSO concurrency group and `sso-gate` condition; `full-ci.yml` wrappers |
| #6157 | `61fb8ca4cc63` | Checker negative cases, comparison test, `sso_upgrade_control_test.go` overlay list, order 03–05 harness tests and a new overlaid file |
| #6188 | `6526f006f73a` | Candidate schema test and the v0.93.0 store manifest |

### Order 06 comparison (2026-12-26)

The owner compared diff `e5b683cc` with their unstaged work on `cabaad17`. They
reported one end-of-file workflow conflict: their `managed-slot-06` job and
`sso-gate`. Keep both, and add their job to the verdict where required. Their
comparator step on 03/PG16 must stay independent of the 03 matrix condition.
Their shared workflow edits change the 01–05 input fingerprints, so their
prerequisite refresh cannot get 02/03 upgrade evidence from CI, and the moved
04 PG16 persistence proof binds to `prerequisite-focused`.

Open points:

- They ask that `full_suite` run the 02/03 matrices. Not adopted. The maintainer
  then had the on-request switch removed, so their contract must stop requiring
  a new 02/03 upgrade run.
- They ask for ordinary PostgreSQL durability on strict historical upgrade
  proof. The current workflow tests found no server crash or restart, so the
  change stays. Their jobs do not inherit the step. Placement of the 06
  comparator is settled at integration.

### Decision on the 02/03 requirement (2026-12-26)

The maintainer approved retiring the `upgrade-02` and `upgrade-03` matrix gates.
The Order 06 owner makes that change to the Team SSO work orders and evidence
policy. Historical attempts stay unchanged. Orders 01, 04 and 05 supply the
upgrade proof. The 02/03 recovery, grant and negative-control scenarios,
including `upgrade-negative-03`, stay required.

### One PostgreSQL major (2026-12-27)

The maintainer asked for one PostgreSQL major in SSO CI. The matrix runs 19.
Team SSO and Order 06 gates that require PostgreSQL 16 receipts can no longer be
refreshed from CI. Their owner retires them with the 02/03 change.
