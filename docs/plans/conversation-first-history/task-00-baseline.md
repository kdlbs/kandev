---
id: "00-baseline"
specification_version: 1
title: Establish the reload baseline
status: in_progress
wave: 1
depends_on: []
finishes_after: []
plan: plan.md
requirements:
  - REQ-UI-CONVERSATION-FIRST-001
acceptance_criteria:
  - AC-UI-CONVERSATION-FIRST-001.3
  - AC-UI-CONVERSATION-FIRST-001.6
  - AC-UI-CONVERSATION-FIRST-001.7
system_design:
  - ../../specs/ui/system-design/conversation-first-history.md
---

# Task 00: Establish the reload baseline

## Summary

Before production changes, establish whether tool-heavy paging drives the
recorded reload and create the reusable measurement fixture.

## In scope

Run the unmodified product at the recorded base revision with synthetic data.
Add a reusable Playwright measurement helper and baseline case in the chat
suite. Define the shared synthetic recipe `timeline.json` (ordered IDs, times,
run lengths, prose boundaries, nested and hidden rows, operation mix) for
both the browser seed and Task 01's Go benchmark. Do not derive expected
values from the candidate. Keep captures private; never import user history.

## Out of scope

Production changes, changing the scroll policy, or asserting a known defect
as expected behavior in a permanent test.

## Acceptance

1. Reproduce sparse-to-full placement and attribute each older request, or
   stop and document why the proposed intervention needs reconsideration.
2. Preserve comparable measurements and fixture parameters for Task 04.

## Scenarios

```json
{"version":1,"inputs":["apps/backend/internal/task/service/testdata/timeline.json","apps/web/e2e/tests/chat/conversation-baseline.spec.ts","apps/web/e2e/tests/chat/conversation-first-helpers.ts","apps/web/e2e/tests/chat/conversation-first-frame.ts","apps/web/e2e/tests/chat/conversation-first-traffic.ts","apps/web/e2e/tests/chat/reading-stability-helpers.ts","apps/web/e2e/helpers/seed-session-messages.ts","apps/web/e2e/playwright.config.ts"],"scenarios":[
{"id":"short-before","owner":"00-baseline","risk":"high","cadence":"early","ac":["AC-UI-CONVERSATION-FIRST-001.3"],"setup":"Separate complete prose-only sessions with 2 and 50 persisted rows","action":"Open each direct URL five times in fresh cold browser contexts, not by switching tasks","expected":"Five first-correct-paint timings and a separate median for each size, with document history confirmed","check":"Chromium baseline case from navigation start to first correctly positioned latest response, inspect first frame","surfaces":["desktop/short-direct","desktop/full-boot-window"]},
{"id":"before-reload","owner":"00-baseline","risk":"high","cadence":"early","ac":["AC-UI-CONVERSATION-FIRST-001.3","AC-UI-CONVERSATION-FIRST-001.6","AC-UI-CONVERSATION-FIRST-001.7"],"setup":"Unchanged production build, deterministic running conversations with 300 and 2000 tools plus a short sibling","action":"Reload each five times cold, switch to sibling and return, recording from document start","expected":"Caller-attributed traffic and frame evidence establish whether raw traversal delays correct placement","check":"Chromium baseline case, inspect each cursor and compare UI-01 with sampled frames","surfaces":["desktop/before-reload","desktop/before-switch"]}
]}
```

## Verification

Record base SHA, build, browser, fixed viewport, seed IDs, CPU/network
conditions and cold-cache reset. Compare the first **correctly placed**
response to navigation start; save per-run elapsed time, cumulative history
payload bytes (same uncompressed encoding for boot, WS and HTTP), request
counts and worst frame delta from the original anchor. Record row IDs and
bottom gap from first paint. Correlate transport/action, before/around cursor,
caller stack or existing debug events, trigger, cadence, response count and
next cursor. Distinguish subscription refresh, sentinel, targeted and explicit
drain; do not infer the caller from the URL. Keep sanitized traces and
screenshots in the private run directory. Pin the baseline product SHA in
Results; reuse the same helper for the candidate. Recheck baseline if it changes.
For `short-before` retain all ten raw timings in milliseconds, the two
medians, boot row counts, subscription and response timestamps. Use matching
auth state and no artificial network delay on both builds. Missing samples
or an incorrect target invalidate the comparison; do not substitute a switch.

If no reproduction, unknown caller, no repeated raw traversal, or motion
occurs solely after data stabilizes, block projection and revisit placement
or the actual caller first. The baseline records a diagnostic outcome, not
a passing implementation of .3/.6/.7. Install missing workspace dependencies
with `make install` before the first package command on a fresh checkout.

```bash
(cd apps/web && pnpm e2e:run --project chromium tests/chat/conversation-baseline.spec.ts)
```

## Files likely touched

`apps/web/e2e/tests/chat/conversation-baseline.spec.ts` and
`conversation-first-helpers.ts`, plus `apps/backend/internal/task/service/testdata/timeline.json`.
No product edits.

## Dependencies

None.

## Risks

Sampling only after hydration misses the first jump. Keep the observation
case neutral so it still runs after activation.

## Parallelism

`sequential`

## Inputs

Plan UI-01, recording observations and existing reading-stability helpers.

## Results

Attempt 2 passed both diagnostic checks using the checked host runner below
with synthetic data and existing runtime debug events enabled. Earlier
incomplete samples ended during active loads and were excluded. All ten
reloads had a visible latest response before automatic older paging.
The first sample moved from y=96.5 to 457.125, ending with scrollTop and
bottom gap zero. This is visible reflow, not evidence of a lost bottom lock.
The preload callback and lazy reader matched by session, generation and
cursor; response cursors linked all successive pages. Switch returns after
settlement had no older reads. Repeat these conditions for Task 04.

Attempt 1: blocked, not a usable baseline. The original receipts below
record the initial interpretation; the following corrections supersede it.

The unchanged production build was measured at base SHA
`4852921e10c86d637aa5f5b95e2ffef219358d24` in Chromium with a fixed
1280x720 viewport and cache-disabled cold contexts. The short fixtures seeded
3 and 51 rows, not 2 and 50. The boot capture shows 3 and 50 because the
window is capped. Neither timing qualifies as the short control. Tool-heavy reload
medians were 622.4 ms for 300 operations and 627.4 ms for 2000 operations;
task-switch return medians were 1953.4 ms and 2244.8 ms. All tool-heavy
direct windows carried 50 boot rows. Only the WebSocket `message.list`
requests were classified as uncursored latest reads. The HTTP probe stored
paths without query strings and counted bytes without decoding response pages.

Before rerunning, preserve attempt 1 outside Playwright's cleared output
directory with its hashes. Repair only the neutral measurement fixture:
assert persisted and boot counts; join HTTP requests to responses and CDP
initiators by session, cursor, caller, returned count and next cursor.
Correlate sentinel triggers and continuation pages. Arm before navigation,
sample every frame including absent targets, require visible intersection
and correct placement, and introduce no scroll input. Record attempt 2
separately. Until then neither traversal nor its absence is established.

Attempt 1 runner command (completion did not establish either criterion):

```bash
(cd apps/web && KANDEV_BASE_SHA=4852921e10c86d637aa5f5b95e2ffef219358d24 pnpm e2e:run --host --reuse-build --project chromium tests/chat/conversation-baseline.spec.ts)
```

Attempt 1 was preserved privately before the runner reset its output.

```json
[
  {
    "id": "short-before",
    "attempt": 1,
    "revision": "4852921e10c86d637aa5f5b95e2ffef219358d24",
    "digest": "bed42f70bece79c7a40dbf613bb683b08b1754dadf800247c052052a27375835",
    "observed": "Five direct Chromium loads per prose fixture recorded medians of 954.6 ms for 2 rows and 1273.0 ms for 50 rows with the unchanged boot window.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/conversation-first-52LLGmKP/attempt-1/short-before.json"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/conversation-first-52LLGmKP/attempt-1/short-before.json": "c13dee83c195502ed659e43862d49385a3567d29bfe157f32a0c51cff6e34dba"
    },
    "verdict": "blocked"
  },
  {
    "id": "before-reload",
    "attempt": 1,
    "revision": "4852921e10c86d637aa5f5b95e2ffef219358d24",
    "digest": "bed42f70bece79c7a40dbf613bb683b08b1754dadf800247c052052a27375835",
    "observed": "Running 300 and 2000-operation fixtures showed no message.list before, after, or around cursors. Reload and switch used latest 100-row reads with 50 boot rows; repeated raw traversal was not reproduced.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/conversation-first-52LLGmKP/attempt-1/before-reload.json"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/conversation-first-52LLGmKP/attempt-1/before-reload.json": "3502cded98caa4bc5724cd17f03e34f816636532e42729acaed1b8cabcc19ac4"
    },
    "verdict": "blocked"
  },
  {
    "id":"short-before","attempt":2,"revision":"4852921e10c86d637aa5f5b95e2ffef219358d24 with measurement-only changes","digest":"85bc84f4a3533dce20b39210ca7a05faa2932b4a79e834f423000c38ecb6fd32",
    "resolution":"Count prompt and final exactly once and assert persisted and boot totals.",
    "observed":"Five samples per size. Median first correct frame 863.1 ms (2), 1087.8 ms (50).",
    "verdict":"pass",
    "evidence":["~/.cache/kdev-control/runs/conversation-first-52LLGmKP/attempt-2/verified/short-before.json"],
    "review":{
      "desktop/short-direct":{"capture":"~/.cache/kdev-control/runs/conversation-first-52LLGmKP/attempt-2/verified/short-2-run-1.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"Single prompt and answer, no paging control.","visual":"Latest marker fully visible below the preparation row."},
      "desktop/full-boot-window":{"capture":"~/.cache/kdev-control/runs/conversation-first-52LLGmKP/attempt-2/verified/short-50-run-1.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"One column with contiguous final rows.","visual":"Final text visible above the completion footer without clipping."}
    },
    "sha256":{
      "~/.cache/kdev-control/runs/conversation-first-52LLGmKP/attempt-2/verified/short-before.json":"f1231432b1a69213f94e01e1cafc44b7e076855fc5af642ea5dad0709949d0ec",
      "~/.cache/kdev-control/runs/conversation-first-52LLGmKP/attempt-2/verified/short-2-run-1.png":"bad3b8f0f7503953894152a5c1685423581686a4e3685bae76406988654d937f",
      "~/.cache/kdev-control/runs/conversation-first-52LLGmKP/attempt-2/verified/short-50-run-1.png":"ed2787a85923e4d91d5d279765586081ded712082394820495c60d4e3d58c1d8"
    }
  },
  {
    "id":"before-reload","attempt":2,"revision":"4852921e10c86d637aa5f5b95e2ffef219358d24 with measurement-only changes","digest":"85bc84f4a3533dce20b39210ca7a05faa2932b4a79e834f423000c38ecb6fd32",
    "resolution":"Capture HTTP query and response by request ID, verify sentinel batch and cursor against app debug events, await complete batches, sample from document start.",
    "observed":"Five reloads each: 11 GETs (206 older rows) or 96 GETs (1907 older rows), 360.625px displacement in both. No scroll input. Diagnostic reproduction, not product acceptance.",
    "verdict":"pass",
    "evidence":["~/.cache/kdev-control/runs/conversation-first-52LLGmKP/attempt-2/verified/before-reload.json"],
    "review":{
      "desktop/before-reload":{"capture":"~/.cache/kdev-control/runs/conversation-first-52LLGmKP/attempt-2/verified/tool-300-reload-1.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"One collapsed group after loading; no expanded tool bodies.","visual":"Settled 300 count and latest marker are visible. Frame samples expose earlier movement."},
      "desktop/before-switch":{"capture":"~/.cache/kdev-control/runs/conversation-first-52LLGmKP/attempt-2/verified/tool-2000-switch-1-switch-return.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"Single summary preserved on return.","visual":"2000 count and latest marker are readable above the composer."}
    },
    "sha256":{
      "~/.cache/kdev-control/runs/conversation-first-52LLGmKP/attempt-2/verified/before-reload.json":"109f90a9398e08bc4f24be84b325e2aed67f1dadfaec10f94bc00a685a983656",
      "~/.cache/kdev-control/runs/conversation-first-52LLGmKP/attempt-2/verified/tool-300-reload-1.png":"98cdd0c2278860e73947617581f6286381eeb34b436c9faaf85073caa1c6f05e",
      "~/.cache/kdev-control/runs/conversation-first-52LLGmKP/attempt-2/verified/tool-2000-switch-1-switch-return.png":"fa395e0e272da8ab9d591b009195986ea3792b806d6b1ee95b276e73fa9db8cc"
    }
  },
  {
    "id":"short-before","attempt":3,"revision":"4852921e10c86d637aa5f5b95e2ffef219358d24 with measurement-only changes","digest":"3b0847c7fdeea19f97562398f2fe44bf368779e9ccde5a6a1c6ed0d3cdfbb2da",
    "resolution":"Repeat in a separate clone with document-scoped socket attribution and an atomic traffic snapshot.",
    "observed":"Five correct paints each; 933.7 ms for 2 rows and 1173.3 ms for 50 rows. Boot row counts match both fixtures.",
    "verdict":"pass",
    "evidence":["~/.cache/kdev-control/runs/conversation-first-52LLGmKP/base-recheck.iPFyu4RI/passing-evidence/short-before.json"],
    "review":{
      "desktop/short-direct":{"capture":"~/.cache/kdev-control/runs/conversation-first-52LLGmKP/base-recheck.iPFyu4RI/passing-evidence/short-2-run-1.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"One prompt and answer in a single transcript.","visual":"Latest marker visible below preparation."},
      "desktop/full-boot-window":{"capture":"~/.cache/kdev-control/runs/conversation-first-52LLGmKP/base-recheck.iPFyu4RI/passing-evidence/short-50-run-1.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"One window ending with the final answer.","visual":"Latest marker visible above the completion footer."}
    },
    "sha256":{
      "~/.cache/kdev-control/runs/conversation-first-52LLGmKP/base-recheck.iPFyu4RI/passing-evidence/short-before.json":"bda2d1efac2358093caca8d638ff0eddb2515a30bcd0f85f0aa0b29f846f12b2",
      "~/.cache/kdev-control/runs/conversation-first-52LLGmKP/base-recheck.iPFyu4RI/passing-evidence/short-2-run-1.png":"dea4d34ab42d7f8ea52255e0db392ab9b5cf7d4a7cc5ebe1ab12a553dbc39006",
      "~/.cache/kdev-control/runs/conversation-first-52LLGmKP/base-recheck.iPFyu4RI/passing-evidence/short-50-run-1.png":"7882640124b39e8b390024fa0e5539b4887acefac3f5acd8350bf4ff825f20bc"
    }
  },
  {
    "id":"before-reload","attempt":3,"revision":"4852921e10c86d637aa5f5b95e2ffef219358d24 with measurement-only changes","digest":"3b0847c7fdeea19f97562398f2fe44bf368779e9ccde5a6a1c6ed0d3cdfbb2da",
    "resolution":"Exclude outgoing document socket reads from the incoming reload and stop admitting new traffic at snapshot time.",
    "observed":"Each reload issued 11 or 96 older requests with 360.625 px movement; first-correct medians were 763.6 and 719.2 ms. Chromium baseline command passed both cases.",
    "verdict":"pass",
    "evidence":["~/.cache/kdev-control/runs/conversation-first-52LLGmKP/base-recheck.iPFyu4RI/passing-evidence/before-reload.json"],
    "review":{
      "desktop/before-reload":{"capture":"~/.cache/kdev-control/runs/conversation-first-52LLGmKP/base-recheck.iPFyu4RI/passing-evidence/tool-300-reload-1.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"Single collapsed tool run after settling.","visual":"Latest marker visible after recorded displacement."},
      "desktop/before-switch":{"capture":"~/.cache/kdev-control/runs/conversation-first-52LLGmKP/base-recheck.iPFyu4RI/passing-evidence/tool-2000-switch-1-switch-return.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"Single collapsed run on task return.","visual":"Count and latest marker readable above the composer."}
    },
    "sha256":{
      "~/.cache/kdev-control/runs/conversation-first-52LLGmKP/base-recheck.iPFyu4RI/passing-evidence/before-reload.json":"644294e2621414d8b3abc5beb35fd061cbaec055d6dab4f6b397a417df2ceea0",
      "~/.cache/kdev-control/runs/conversation-first-52LLGmKP/base-recheck.iPFyu4RI/passing-evidence/tool-300-reload-1.png":"8dc926d3963fc5e24fa07093c5248abf389697585c61038b8c76ad3ee666cb9d",
      "~/.cache/kdev-control/runs/conversation-first-52LLGmKP/base-recheck.iPFyu4RI/passing-evidence/tool-2000-switch-1-switch-return.png":"efdcf65a42a5f548cfcfc4834426861bcca67092ddb1ebd1c2e4fa0904f2171d"
    }
  }
]
```
