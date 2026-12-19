---
id: "05-scratch"
specification_version: 1
title: "Isolate and recover repository build scratch"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-GO-SCRATCH-001
acceptance_criteria:
  - AC-PLATFORM-GO-SCRATCH-001.1
  - AC-PLATFORM-GO-SCRATCH-001.2
system_design:
  - ../../specs/platform/system-design/go-build-scratch.md
---

# Isolate and recover repository build scratch

## Summary

Add an opt-in Linux repository command with transient scope ownership. Document support boundaries, record recovery and explicit scratch overrides. Exercise the real user manager with disposable fixtures.

## In scope

Deliver the scenarios below using disposable fixtures and the listed integration points.

## Out of scope

Live maintenance, shared cache deletion during verification, platform-wide flags and rendered UI.

## Acceptance

- GOCACHE is unchanged, only the private child gets GOTMPDIR, child status is preserved and completed scratch is released.
- Only proven inactive owned scratch disappears. Active, ambiguous, redirected and unregistered sentinels survive.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "TOOLING-GUIDANCE.md",
    "scripts/go-scratch.py",
    "scripts/go-scratch.test.py"
  ],
  "scenarios": [
    {
      "id": "exit",
      "ac": [
        "AC-PLATFORM-GO-SCRATCH-001.1"
      ],
      "owner": "05-scratch",
      "setup": "Use an isolated temporary volume parent and a successful then failing Go command under a user manager",
      "action": "Run ScratchTest.test_exit and inspect the child environment, return code and scratch root",
      "expected": "GOCACHE is unchanged, only the private child gets GOTMPDIR, child status is preserved and completed scratch is released",
      "check": "python3 scripts/go-scratch.test.py\npython3 scripts/go-scratch.test.py --integration",
      "surfaces": []
    },
    {
      "id": "abandon",
      "ac": [
        "AC-PLATFORM-GO-SCRATCH-001.2"
      ],
      "owner": "05-scratch",
      "setup": "Kill the outer command while a scope descendant remains, use an injected clock past 24 hours and include unrelated and replaced roots",
      "action": "Run ScratchTest.test_orphan through successive invocations, including a missing manager and a shutdown descendant",
      "expected": "Only proven inactive owned scratch disappears. Active, ambiguous, redirected and unregistered sentinels survive",
      "check": "python3 scripts/go-scratch.test.py\npython3 scripts/go-scratch.test.py --integration",
      "surfaces": []
    }
  ]
}
```

## Verification

Run from the repository root. Retain the command output and independent
observations for each scenario. Cover the failure described under Risks.
These are nonvisual checks.

```bash
python3 scripts/go-scratch.test.py
python3 scripts/go-scratch.test.py --integration
```

## Files likely touched

- `scripts/go-scratch.py`
- `scripts/go-scratch.test.py`
- `TOOLING-GUIDANCE.md`

## Dependencies

No prerequisite. Coordinate TOOLING-GUIDANCE.md edits with 01-flags and 04-variants.

## Risks

A dead parent can leave a running compiler. Require real cgroup evidence and a negative fixture for reused identities. A skipped Linux integration test cannot close this order.

## Parallelism

sequential

## Inputs

Use the linked design and the scenario fixtures above. Preserve existing
safety and cancellation tests alongside new coverage.

## Results

```json
[
  {
    "id": "exit",
    "attempt": 1,
    "revision": "5222000876b3a58b7690e00ae1f4278e978d56a4 (working tree)",
    "digest": "028c854e69638a434375bb7047b5f4442e8e12085b26b6cf095b530280bc460f",
    "observed": "ScratchTest passes: GOTMPDIR is private to the child, GOCACHE is unchanged, stdin/stdout/stderr and exit/failure status are preserved, completed scratch is released, and a live descendant continues after parent exit with scratch retained for later recovery instead of receiving SIGTERM.",
    "evidence": [
      "/root/.cache/kdev-control/runs/go-build-capacity-review4/evidence/05-exit.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/go-build-capacity-review4/evidence/05-exit.txt": "000849cce5c49e44d8e3814ba5db4f3f3cf5448740626143904665c454c41abe"
    },
    "verdict": "pass"
  },
  {
    "id": "abandon",
    "attempt": 1,
    "revision": "5222000876b3a58b7690e00ae1f4278e978d56a4 (working tree)",
    "digest": "028c854e69638a434375bb7047b5f4442e8e12085b26b6cf095b530280bc460f",
    "observed": "ScratchTest passes under a real user systemd scope: active/ambiguous/unregistered/replaced roots survive; only proven inactive owned scratch older than 24h is reclaimed; registration collision preserves a preexisting sentinel; same-device mount crossing is detected via mount identity and preserved; removal revalidates identities and mount boundaries during traversal.",
    "evidence": [
      "/root/.cache/kdev-control/runs/go-build-capacity-review4/evidence/05-abandon.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/go-build-capacity-review4/evidence/05-abandon.txt": "1ad79d5a88a46a06ed884f4e9eef6e8ec4cc6e23eb44405ec1ba2b19e505f2e2"
    },
    "verdict": "pass"
  },
  {
    "id": "exit",
    "attempt": 2,
    "revision": "4bc62fd9d98c807efca7c49d0a7cf2229269d7d2 (working tree)",
    "digest": "7f15586e3bba30ff799f502ddf866b6978d54346ee0a54c20cd519b5f7e661bd",
    "resolution": "Review corrections verified: child status preserved on cleanup error, complete metadata writes, recursion handling, first-arg inner-run, bounded systemctl/prerequisite probes.",
    "observed": "ScratchTest passes all 7 unit and integration tests: GOTMPDIR is private to the child, GOCACHE is unchanged, stdin/stdout/stderr and exit status are preserved when cleanup also fails, --inner-run is accepted only as the first argument, metadata writes are complete, recursion-depth errors are contained, and a live descendant keeps scratch for later recovery.",
    "evidence": [
      "/root/.cache/kdev-control/runs/ez7-corrections-1/evidence/05-exit.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/ez7-corrections-1/evidence/05-exit.txt": "ab42b71c3648d2f294cef0b7bb7b288710187ed27d918e62635dd76092e9a802"
    },
    "verdict": "pass"
  },
  {
    "id": "abandon",
    "attempt": 2,
    "revision": "4bc62fd9d98c807efca7c49d0a7cf2229269d7d2 (working tree)",
    "digest": "7f15586e3bba30ff799f502ddf866b6978d54346ee0a54c20cd519b5f7e661bd",
    "resolution": "Review corrections verified: work_inode identity, retryable marker-only removal, canonical duplicate filtering before window selection; heavy-lift janitor index disposition documented.",
    "observed": "ScratchTest --integration passes all 7 tests with work-directory inode verification, marker-only interrupted-removal retry, canonical duplicate record filtering before the janitor window, and bounded systemctl/prerequisite checks. Active, ambiguous, unregistered, replaced and redirected roots survive; only proven inactive owned scratch older than 24h is reclaimed. The heavy-lift janitor budget-before-open index remains a documented follow-up.",
    "evidence": [
      "/root/.cache/kdev-control/runs/ez7-corrections-1/evidence/05-abandon.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/ez7-corrections-1/evidence/05-abandon.txt": "f17a23cd497ad81bb3d29fe6735786bdd3de9776b71012e1d781b8e417079133"
    },
    "verdict": "pass"
  }
]
```
