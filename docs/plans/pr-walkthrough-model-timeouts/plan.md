---
created: 2026-12-02
status: done
requirements:
  - REQ-UI-PR-WALKTHROUGH-001
system_design:
  - ../../specs/ui/system-design/pr-walkthrough.md
legacy_specs: []
---

# Implementation plan for PR walkthrough model timeouts

## Evidence

The OpenCode step reached the runner's 600-second deadline on all three
pull requests. In each attempt, GitHub recorded an advisory generation
warning and skipped publication and linking.

| Pull request | Attempt | OpenCode duration | Job log |
| --- | --- | --- | --- |
| #5619 | 1 and 3 | 10m 00s each | [First attempt](https://github.com/kdlbs/kandev/actions/runs/46714405870/job/142882413452), [Third attempt](https://github.com/kdlbs/kandev/actions/runs/46714405870/job/143101682698) |
| #5621 | 1 and 2 | 10m 00s each | [First attempt](https://github.com/kdlbs/kandev/actions/runs/46683149132/job/142769756051), [Second attempt](https://github.com/kdlbs/kandev/actions/runs/46683149132/job/143091803861) |
| #5627 | 1 | 10m 01s | [Generation job](https://github.com/kdlbs/kandev/actions/runs/46724649816/job/142919147530) |

Retained artifacts for #5619 on an earlier head and #5627 show 11 eligible
free models. Each run tried only `opencode/deepseek-v4.1-flash-free`.
OpenCode v1.19.3 kept making inference calls and reading files. The draft
remained empty. The runner recorded a deadline and no provider error.
[Earlier #5619 run](https://github.com/kdlbs/kandev/actions/runs/46676104971),
[#5627 diagnostic artifact](https://github.com/kdlbs/kandev/actions/runs/46724649816/artifacts/15529689518)

The third #5619 attempt found 10 eligible free models. DeepSeek wrote a
draft but reached the deadline without a render receipt. The runner
recorded a single attempt and no provider error.
[#5619 diagnostic artifact](https://github.com/kdlbs/kandev/actions/runs/46714405870/artifacts/15555243968)

The failed runs used the trusted workflow checkout. The workflow, runner,
and setup action have the same Git blobs at the recorded workflow SHAs
(`9f67912249a2` and `dd314bc875d2`) and the investigation's main revision
(`0a7a2dc1deb8`). The repair belongs on the trusted base branch.

Some other attempts ended after GitHub reported a runner shutdown. Their logs
record cancellation and their durations differ from the deadline cases.
[#5619 second attempt](https://github.com/kdlbs/kandev/actions/runs/46714405870/job/143093667485),
[#5621 older run](https://github.com/kdlbs/kandev/actions/runs/46679140057/job/142755301116)

A fresh #5627 run and the third #5621 attempt published and linked their
walkthroughs for the same heads. Both public URLs returned HTTP 200 with a
non-empty HTML body.
[#5621 walkthrough](https://walkthrough.kandev.ai/pr/5621/5c961f35cce5.html),
[#5627 walkthrough](https://walkthrough.kandev.ai/pr/5627/f8cc70bb78ec.html)

Successful DeepSeek runs took 6m 12s to 9m 59s in the sampled jobs. Those
durations support a full 10-minute window per model.
[6m 12s run](https://github.com/kdlbs/kandev/actions/runs/46773076143/job/143091389307),
[9m 59s run](https://github.com/kdlbs/kandev/actions/runs/46715821426/job/142887463224)

## Repair

The runner gives each candidate up to 10 minutes within one 22-minute
deadline. This leaves time for two full model attempts, discovery, and process
cleanup. The GitHub step gets 23 minutes and the generation job gets 37.
Successful runs finish as soon as the runner verifies their output.

When a free model times out, the runner stops its process group and tries the
next eligible free model. The same deadline applies to a clean retry of that
model after an incomplete zero exit. The Go fallback requires successful
discovery and either an empty free list or a recognized provider error from
every free candidate.

The workflow uses the model policy in the existing fallback decision. The
prompt includes PR identity, the patch, and the context manifest. Agents can
read bounded head files and the trusted checkout. Some free models retain or
train on this context. OpenCode Go Muse Spark 1.3 Contributor permits training.
[Existing owner decision](../../decisions/2026-10-28-pr-walkthrough-model-fallback.md),
[OpenCode model privacy](https://opencode.ai/docs/console/models/#privacy),
[Go model privacy](https://opencode.ai/docs/console/go/#privacy)

## Verification

The current runner reproduced the gap locally with two fake free models. The
first produced continuous log activity without a receipt and consumed the
shared deadline. The second rendered and verified when selected on its own.
The baseline runner suite passed 45 tests and the workflow contract suite
passed 31 tests.

The work order uses the real renderer and verifier with fake OpenCode
processes. Its cases cover model rotation, the total deadline, cleanup,
publication gating, and the conditions for the Go attempt.

A fresh eligible event on the deployed workflow revision provides live proof.
The run must verify the exact head, upload the HTML, and link its public URL.
An Actions rerun uses the original event SHA and ref.
[GitHub rerun behavior](https://docs.github.com/en/actions/how-tos/manage-workflow-runs/re-run-workflows-and-jobs)

## Work order

- [x] [Task 01 for bounded model attempts](task-01-bound-model-attempts.md)

## Verification results

- `python3 .github/scripts/pr-walkthrough-runner_test.py`: 52 tests pass,
  including free-model timeout rotation, the per-model deadline inside the
  shared deadline, pre-launch rotation when cleanup crosses the model deadline,
  timeout-rotation summary reporting and descendant cleanup, Go eligibility
  after a timeout, timeout cleanup, and summary reporting.
- `python3 .github/scripts/pr-walkthrough-workflow-contract_test.py`: 31 tests
  pass with the 23-minute step and 37-minute job budgets.
- `python3 .github/scripts/lint-action-pinning_test.py`: 9 tests pass.
- `python3 scripts/list-docs.py validate`: 475 decisions and 2172
  specifications validated.
- `python3 scripts/lint-spec-files.py --all`: all specification files passed.
- `git diff --check`: clean.
- A later eligible Actions run on the deployed revision must confirm live
  rotation between free models and public delivery. Local fake processes cannot
  prove provider behavior.

## Risks

Runs that need a fallback can occupy a runner longer. Free models can share
quota limits and can all fail within the time budget. Retained artifacts
establish why the observed attempts ended. They cannot establish how an
untried model will perform under the same Actions credentials.
