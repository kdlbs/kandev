---
status: draft
system: platform
created: 2027-01-01
owners:
  - kandev
requirements:
  - REQ-PLATFORM-CI-POSTGRES-TEST-SELECTION-001
---

# CI PostgreSQL test selection system design

## Requirement mapping

| Requirement | Design section |
| --- | --- |
| REQ-PLATFORM-CI-POSTGRES-TEST-SELECTION-001 | Selection, Backstop |

## Selection

The PostgreSQL 16 jobs keep their reviewed package list and select tests inside it.
`cmd/pgtestselect` type-checks those packages and `internal/testutil`.
A test is selected when it refers, directly or through other declarations, to
`KANDEV_TEST_POSTGRES_DSN`, or when its name contains `Postgres`.
When a `TestMain` or `init` reaches the variable, every test in that package is selected.
The `packages` cohort passes the selected names to `go test -run`.
The repository cohorts partition the selected names of their package.

## Backstop

The analysis does not follow dynamic dispatch or a variable name built at run time.
The `postgres-selection` job therefore reads the ordinary and repository results.
It fails when a test in a listed package skipped with a PostgreSQL reason and was
not selected. A test that silently takes another path without the database, and
that the analysis misses, is not detected.

## Alternatives

Selecting by changed package was rejected. `internal/backendapp` depends on most
of the backend, so only 2 of 56 recent backend pull requests could have skipped
PostgreSQL.
