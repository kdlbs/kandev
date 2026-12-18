# Independent review report

Use for assigned review and delivery of a complete versioned package. Keep
the report and raw files in a private directory under
`~/.cache/kdev-control/runs/`. Keep the reviewed files read-only.
Replace the example package, baseline and report path with the assigned ones.

```bash
python3 scripts/plan.py handoff docs/plans/verification-handoffs --phase implement --base origin/main --json
python3 scripts/review-handoff.py docs/plans/verification-handoffs --base origin/main --report ~/.cache/kdev-control/runs/example/review.json --json
```

Record the first command's identity before checking the candidate. A changed
identity needs fresh review. For every returned order and scenario, include
the exact surface keys in layouts. Use an empty object for nonvisual work.
Run a separate adversarial probe and name the changed action, input or
observation. Use optional `input` text on both the scenario and probe when
varying the data. Use a distinct reviewer artifact for each proof and capture,
with its actual SHA-256. Use distinct visible synthetic data for each
state so the captures can be distinguished.
If every scenario is delivery-gated, submit empty `orders` and independently
probe a local prerequisite of a named deferred scenario with a different
action. Keep the delivery obligation open. Delivery requires matching proof
kinds (default local). Schedule simulations before Delivery.
Do not recycle implementation output. Open the artifacts. The script checks
structure and hashes and cannot establish authorship or judge the experience.

If the implementation handoff lists `carried_obligations`, include an exact
matching `deferred_obligations` array in the review input. Include every
implement- and review-gated scenario, required judgments and a distinct
adversarial probe. Hosted, staging and device scenarios require matching
`proof_kind`. Keep the complete approved JSON output, including
`reviewed_attempt_counts`, `outstanding_delivery_obligations` and
`reviewed_scenarios`, for delivery:

```bash
python3 scripts/review-handoff.py docs/plans/verification-handoffs --base origin/main --report ~/.cache/kdev-control/runs/example/review.json --json > ~/.cache/kdev-control/runs/example/approved-review.json
python3 scripts/plan.py handoff docs/plans/verification-handoffs --phase delivery --base origin/main --report ~/.cache/kdev-control/runs/example/approved-review.json --json
```

The delivery command revalidates the full approved report and reviewed inputs,
then checks every carried obligation. Require exit zero and `action=complete`;
do not remove fields or replace the report with a short approval note.

This example illustrates a single scenario. Replace the sample values and
hash placeholders. Record failed or unavailable checks as fail or blocked.
Keep each issue in findings until corrected, then include its correction,
independent recheck and distinct proof. Retain the original failing report.

```json
{
  "version": 1,
  "identity": "<implementation identity>",
  "judgments": {
    "correctness": {"verdict":"pass","reason":"Cancel returned to the board"},
    "coverage": {"verdict":"pass","reason":"The only required state was exercised"},
    "regression": {"verdict":"pass","reason":"The clipping assertion failed before the fix and passed afterward"},
    "evidence": {"verdict":"pass","reason":"Inspected the matching captures and API log"}
  },
  "orders": {
    "01-draft": {
      "cancel": {
        "action":"Tap Cancel with the keyboard open",
        "expected":"No new task",
        "observed":"Board and API totals stayed unchanged",
        "verdict":"pass",
        "proof":{"path":"~/.cache/kdev-control/runs/example/api.txt","sha256":"<hash>"},
        "layouts":{
          "phone/overlay":{
            "environment":"Chromium 390x844 simulated keyboard",
            "capture":{"path":"~/.cache/kdev-control/runs/example/phone.png","sha256":"<hash>"},
            "simplicity":{"verdict":"pass","reason":"One visible dismissal action"},
            "visual":{"verdict":"pass","reason":"Full label above the keyboard"},
            "clipped":false,"obstructed":false,"reachable":true,
            "control_bottom":471,"visible_bottom":544
          }
        },
        "findings":[{
          "issue":"Cancel was covered","correction":"Moved footer above keyboard",
          "recheck":"Tapped the unobscured button","verdict":"pass",
          "proof":{"path":"~/.cache/kdev-control/runs/example/recheck.txt","sha256":"<hash>"}
        }]
      }
    }
  },
  "probe":{
    "order":"01-draft","scenario":"cancel","action":"Press Escape while editing",
    "expected":"Draft remains","observed":"Title stayed intact","verdict":"pass",
    "proof":{"path":"~/.cache/kdev-control/runs/example/escape.txt","sha256":"<hash>"}
  }
}
```

Measure the relevant control or content and visible boundary in CSS pixels
from the layout viewport top. Require the second command to exit zero and
return `action=approved`. Report unresolved issues and retain Review otherwise.
Never send private paths or captures to a public PR.
