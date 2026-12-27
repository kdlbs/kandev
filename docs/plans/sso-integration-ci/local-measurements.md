# Local upgrade measurements

Order 04 `TestSSOUpgradeCompatibility` at
`ce3a7f5f2fd7dbc2a26c72fcfa3563b5bfdc0007`, clean clone, Go 1.26.0,
PostgreSQL 16, one new database and empty build cache per run, containers capped
at 4 CPUs and 12 GiB on a 16-thread Ryzen 7 9800X3D VM with no other load.
Each variant has one run. All passed strict `verify upgrade --order 04` with ten
cells.

| Variant | Total | Builds | Cells | PostgreSQL cells |
| --- | --- | --- | --- | --- |
| A: `-p=1`, `GOMAXPROCS=1` | 19:52 | 8:45 | 11:06 | 10:16 |
| B: build at 2, tests at 1 | 14:42 | 3:36 | 11:06 | 10:15 |
| C: prebuilt at 2 | about 15:30 | 3:40 | 11:11 | 10:21 |
| D: build and tests at 4 | 14:40 | 3:24 | 11:16 | 10:26 |
| D with PostgreSQL durability off | 7:52 | 3:24 | 4:29 | 3:39 |

Durability off means `fsync`, `synchronous_commit` and `full_page_writes` off.

- Compile limits cost about five minutes per upgrade job. Two CPUs recover
  almost all of it.
- Prebuilt helpers do not shorten a job. They would only remove duplicate builds
  across jobs, about 15 minutes of this VM's time per full run before transfer
  costs.
- PostgreSQL commit durability dominated cell time.

These are single local runs. Hosted disks and CPUs differ, so hosted gains are
unmeasured. C excludes Actions artifact upload and download.

## Decisions

- Remove SSO CI CPU and build limits. `-p=1` stays where one command runs several
  packages against one database.
- Disable durability on the disposable PostgreSQL services.
- Do not build executable reuse between jobs.

## Hosted result

[Run 52027070099](https://github.com/kdlbs/kandev/actions/runs/52027070099) at
`614d5704ea33` passed with both PostgreSQL majors (16 and 18): 189.5 SSO
runner-minutes against 356.77 recorded, a 29.5 minute longest job and 36.4
minutes in total. It is one unmatched sample, taken before the move to
PostgreSQL 19 and the narrower triggers.
