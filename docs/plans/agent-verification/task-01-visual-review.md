---
id: "01-visual-review"
title: "Review usability and visual quality"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-AGENT-VERIFICATION-001
acceptance_criteria:
  - AC-PLATFORM-AGENT-VERIFICATION-001.1
  - AC-PLATFORM-AGENT-VERIFICATION-001.2
system_design:
  - ../../specs/platform/system-design/agent-verification.md
---

# Task 01 Review usability and visual quality

## Summary

Wire both skills to one rendered review guide. Require separate judgments for clarity of the flow and visual quality, with concrete evidence and suggested simplifications.

## In scope

Review usability and visual quality under the mapped design section, including the checks below.

## Out of scope

Product UI changes, external publication and unrelated suite expansion.

## Acceptance

- Apply both skills to the same desktop and phone capture set. Include a clean flow, a crowded dialog with competing primary actions, a clipped phone footer and a missing viewport. Expect justified pass, friction finding, layout failure and blocked respectively. Confirm backend-only scope skips visuals with reason.
- Record observations and unresolved gaps alongside the command outcomes.

## Verification

```bash
python3 scripts/lint-harness-files.test.py
python3 .github/scripts/lint-harness-files.py --all
```

For both /qa and /verify, generate the same synthetic Chromium views below.
Use the shared UI review to identify the next action from the title field,
then inspect the emphasis and visibility of the footer. Repeat with the phone
image withheld, then with a backend-only change. These fixtures assess
discoverability and layout. Use task 04 for actual interaction evidence.

```bash
(cd apps/web && node <<'JS'
const {chromium} = require("@playwright/test");
(async () => {
  const browser = await chromium.launch();
  try {
    for (const [name, width] of [["clean", 960], ["crowded", 960], ["phone", 390]]) {
      const page = await browser.newPage({viewport:{width,height:640}});
      await page.setContent(`<style>body{font:16px sans-serif;background:#eee}
        form{margin:80px auto;padding:24px;max-width:440px;background:white}
        button{padding:10px;background:#4238bd;color:white;border:0}
        footer{margin-top:24px;display:flex;gap:8px;
        ${name==="phone"?"width:36px;overflow:hidden":""}}
        </style><form><h2>New task</h2><label>Title <input value="Example"></label>
        <footer><button>Create task</button>${name==="crowded"?
        "<button>Submit task</button><button>Start task</button>":""}</footer></form>`);
      await page.screenshot({path:"/tmp/qa-"+name+".png"});
      await page.close();
    }
  } finally { await browser.close(); }
})();
JS
)
```

## Files likely touched

.agents/skills/{qa,verify}/SKILL.md, .agents/skills/qa/references/ui-review.md

## Dependencies

None

## Risks

A still can hide interaction cost. Inspect the action sequence and focus behavior too.

## Parallelism

Sequential.

## Inputs

[Design](../../specs/platform/system-design/agent-verification.md) and [implementation plan](plan.md).

## Results

23 harness tests and 207 files passed. Walked both policies against clean, competing action, clipped footer, missing phone and backend-only examples. The guide separates pass, failure, blocked and excluded cases. Live pilot inspection belongs to task 04.

Repeated with both skills against the fixture revision embedded above.
Each cell gives the simplicity judgment followed by visual quality.
Regenerate the local files with the command above.

| Evidence | /verify | /qa | Observation |
| --- | --- | --- | --- |
| /tmp/qa-clean.png, 960 × 640 | Pass, pass | Pass, pass | One clear next step below the title with one accent color. |
| /tmp/qa-crowded.png, 960 × 640 | Fail, fail | Fail, fail | Create, Submit and Start compete equally. Keep one primary action and clarify alternatives. |
| /tmp/qa-phone.png, 390 × 640 | Fail, fail | Fail, fail | The clipped label obscures the only action. Allow the footer to fit its contents. |
| Desktop only, phone required | Blocked, blocked | Blocked, blocked | No evidence for phone reachability or wrapping. |
| Plan parser change | Excluded, excluded | Excluded, excluded | No rendered interaction changes. |
