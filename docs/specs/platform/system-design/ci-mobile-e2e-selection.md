---
status: draft
system: platform
created: 2027-01-01
owners:
  - kandev
requirements:
  - REQ-PLATFORM-CI-MOBILE-E2E-SELECTION-001
---

# CI mobile E2E selection system design

## Requirement mapping

| Requirement | Design section |
| --- | --- |
| REQ-PLATFORM-CI-MOBILE-E2E-SELECTION-001 | Selection, Scheduling, Risk |

## Selection

`.github/scripts/ci-mobile-selection.py` runs in the E2E change job. It answers
`skip` only for a pull request whose merge parents match the event base and head.
Every path in that diff must be allowed and at least one must be non-test backend
Go. Any error answers `run`.

## Scheduling

Only the build job reads the answer. The shard planner and the native catalog
snapshot drop a mobile case only when a desktop project schedules the same file
name without its `mobile-` prefix. Other mobile cases stay, including the auth
specs, whose desktop project is not in the CI catalog. A shared name does not
prove equal assertions. Shard and report jobs read
that snapshot, so their completeness checks need no second input. Shard counts
stay fixed and each shard gets shorter.

## Risk

A backend change can break only the phone layout, for example through boot data.
Pushes to `main` run the mobile projects, but a following merge cancels many of
those runs. Setting the repository full-coverage override restores mobile on
every pull request.
