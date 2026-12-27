# Upgrade baseline coverage comparison

Recorded at `ce3a7f5f2fd7dbc2a26c72fcfa3563b5bfdc0007`. This decides which
historical upgrade matrices stay automatic. The maintainer accepted the
direction on 2026-12-26.

## What shipped

Orders 01 to 04 are in v0.110.0, which stores auth and grant schema 1/1. Order 05
(#6084) and the rollback fix (#6270) are on `main` only.

## Pins against releases

| Order | Prior pin | Relation to a release | Unique starting state | Decision |
| --- | --- | --- | --- | --- |
| 01 | `a56c3eea` (#5931) | 27 commits after v0.109.0, no SSO tables | Pre-SSO database. Also the only interrupted-expansion checkpoints (18 per cell) | Keep |
| 02 | `5ae8ba25` (#5950) | Intermediate, 2026-12-16 | No SSO account tables, same table shape as order 01 for SSO | Not run in CI |
| 03 | `79fe054c` (#6012) | Intermediate, 2026-12-19 | Account tables without grant tables | Not run in CI |
| 04 | `d644dac4` (#6041) | 19 commits before v0.110.0. No auth, orgunit, authz, db, persistence or plugin production differences | v0.110.0 storage (1/1) | Keep |
| 05 | `5292bb92` (#6084) | 16 commits after v0.110.0 | Expanded 2/2 storage from `main` builds | Keep |

The order 04 range does change task message and conversation receipt code. It
is a close stand-in for v0.110.0, not the released bytes.

## What leaves automatic runs

| Lost | Who it could affect | Remaining cover |
| --- | --- | --- |
| Upgrade from account tables without grant tables | Nightly or source builds from about 2026-12-19 to 2026-12-21 | None |
| Atomic rollback of the 1/1 expansion before first boot (`prepareUpgradeFixture` for orders 02 and 03) | A crash during first expansion of a pre-SSO database | Order 01 interrupted expansion covers one table. Orders 04 and 05 roll back the 3/2 preparation |
| SSO upgrade and recovery runs on PostgreSQL 16 and 18 | Deployments on those majors | General backend tests only |
| SSO validation for changes outside the narrowed path list | A regression from shared code | General backend, browser and release upgrade checks |
| Order 02 and 03 comparators against their own control pins | Regressions visible only from those starting states | Orders 01, 04 and 05 comparators |

## What stays, although it lives in order 02 and 03 jobs

- Order 02 offline recovery fences on PG19. They need the order 02 prior
  helper, which the job builds in its own step.
- Order 03 grant source tests, comparator negatives and manifest pin.

## Cost

From run 51993604553 attempt 1, the four order 02 and 03 upgrade steps took
82.8 of 356.77 SSO runner-minutes (23%). Building the order 02 helper
separately will give some of that back. That run's longest job was order 04
PG16, which this decision alone does not shorten. The PostgreSQL 19, resource and
durability changes are unmeasured on hosted runners in combination.

## Release guards outside this workflow

- Release upgrade regression upgrades the latest Stable to `main` and checks
  token use across a binary rollback. It runs on `main` and nightly, not on PRs,
  and does not cover the five login modes.
- `TestSSOBinaryRollback` runs in no workflow today.

## Follow-up

When a newer Stable ships, move the order 04 baseline to it. That needs new
fixtures and source digests and is not part of this package.
