---
id: "01-preserve-position"
specification_version: 1
title: "Preserve reading position"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: plan.md
requirements:
  - REQ-UI-TRANSCRIPT-AUTO-SCROLL-001
system_design:
  - ../../specs/ui/system-design/transcript-auto-scroll.md
acceptance_criteria:
  - AC-UI-TRANSCRIPT-AUTO-SCROLL-001.24
---

# Task 01: Preserve reading position

## Summary

First demonstrate that expanding Thinking triggers bottom follow. Then
pause it before rendering and protect the root from native bottom anchoring.

## In scope

Use the transcript coordinator and a local context callback. Cancel active
motion and pending resize requests. Restore ordinary policy at the actual
bottom, on explicit latest navigation and on session change.

## Out of scope

Other toggles, new preferences, provider events and Markdown parsing.

## Acceptance

- Expansion and collapse keep the reachable header steady through every frame.
- Code keeps its height through highlighting, including wrapped lines.
- Delayed output respects reading and disabled states. Return to latest restores
  enabled follow, including after a collapse that lands at the bottom.
- No preference change, stale callbacks or cross-session effects.

## ASCII UI preview

UI-01: Task Chat, desktop and phone, AC-UI-TRANSCRIPT-AUTO-SCROLL-001.24

```text
Collapsed           Current jump        Proposed open       After collapse
> Thinking ...      | late detail       v Thinking ...      > Thinking ...
  Reply               Reply             | first detail        Reply
                                        | more detail
[Composer]          [Composer]          [Composer]          [Composer]
```

The header keeps its vertical position. Text and spacing are illustrative.
Keep the desktop panel and the existing full-height phone Chat tab from
TaskLayout. Tap or click the same inline header to read in context. Keep
one scrolling transcript, native touch interaction, existing targets, fixed
composer and safe-area clearance. Verify UI-01 in both auto-scroll suites.

See the [combined preview](plan.md#ascii-ui-preview).

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/components/task/chat/messages/thinking-message.tsx",
    "apps/web/components/task/chat/messages/expandable-row.tsx",
    "apps/web/components/task/chat/messages/thinking-message.test.tsx",
    "apps/web/components/task/chat/message-list-native.tsx",
    "apps/web/components/task/chat/message-list-native-scroll.ts",
    "apps/web/components/task/chat/chat-scroll-motion.ts",
    "apps/web/components/task/chat/chat-motion.tsx",
    "apps/web/app/globals.css",
    "apps/web/components/editors/shiki/shiki-code-block.tsx",
    "apps/web/components/task/chat/use-chat-scroll-motion.ts",
    "apps/web/components/task/chat/use-chat-scroll-motion.test.tsx",
    "apps/web/e2e/tests/chat/auto-scroll-toggle.spec.ts",
    "apps/web/e2e/tests/chat/mobile-auto-scroll-toggle.spec.ts",
    "apps/web/e2e/tests/chat/reading-stability-helpers.ts",
    "apps/web/e2e/tests/chat/mobile-markdown-wrap.spec.ts",
    "apps/web/e2e/fixtures/test-base.ts"
  ],
  "scenarios": [
    {
      "id": "interrupt",
      "ac": [
        "AC-UI-TRANSCRIPT-AUTO-SCROLL-001.24"
      ],
      "owner": "01-preserve-position",
      "setup": "Queued motion and resize while following",
      "action": "Invoke inspection before resize delivery then release a blocker",
      "expected": "No stale bottom writes or pause in a replacement session",
      "check": "Vitest hook test with controlled frames",
      "surfaces": []
    },
    {
      "id": "expand",
      "ac": [
        "AC-UI-TRANSCRIPT-AUTO-SCROLL-001.24"
      ],
      "owner": "01-preserve-position",
      "setup": "Overflowing chat at bottom with visible multiline Thinking and short reply",
      "action": "Click or tap to expand, stream additional detail, collapse and reopen",
      "expected": "Header stays within 1 CSS px on every reachable frame, text below wrapped code also stays within 1 CSS px through highlighting",
      "check": "Playwright frame trace and UI-01 review with motion on, off and reduced",
      "surfaces": [
        "desktop/expanded",
        "desktop/collapsed",
        "phone/expanded",
        "phone/collapsed"
      ]
    },
    {
      "id": "recover",
      "ac": [
        "AC-UI-TRANSCRIPT-AUTO-SCROLL-001.24"
      ],
      "owner": "01-preserve-position",
      "setup": "Earlier reading position and disabled preference in separate runs",
      "action": "Expand, receive output, return via Jump to latest, append again",
      "expected": "Reading holds until navigation and only enabled follows later output",
      "check": "Playwright header bounds, toggle state and bottom gap, UI-01 review",
      "surfaces": [
        "desktop/reading",
        "desktop/returned",
        "phone/reading",
        "phone/returned"
      ]
    }
  ]
}
```

## Verification

Run the named tests from the [plan](plan.md#tests). For expand, capture
the failing header trace before editing production code. Start sampling
before the click or tap through layout settlement and fresh output. Check
the maximum excursion from the original coordinate, including direction
changes. The highest risk is a transient jump despite a stable final frame.
If rapid reversals persist, trace scroll writes and content height together
before claiming resolution. For recover, include collapse to a shorter
scroll range and manual return to bottom. Check the actual toggle and next
reply. Retain frame traces and desktop and phone captures for each state
and compare to UI-01 using the shared UI review. Run interrupt independently
of browser geometry.

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm exec vitest run components/task/chat/use-chat-scroll-motion.test.tsx components/task/chat/messages/thinking-message.test.tsx)
(cd apps/web && pnpm e2e:run --host --shards 1 --project chromium tests/chat/auto-scroll-toggle.spec.ts)
(cd apps/web && pnpm e2e:run --host --shards 1 --project mobile-chrome tests/chat/mobile-auto-scroll-toggle.spec.ts)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.test.py
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Files likely touched

- `apps/web/components/task/chat/messages/thinking-message.tsx`
- `apps/web/components/task/chat/messages/thinking-message.test.tsx`
- `apps/web/components/task/chat/message-list-native.tsx`
- `apps/web/components/task/chat/message-list-native-scroll.ts`
- `apps/web/components/task/chat/use-chat-scroll-motion.ts`
- `apps/web/components/task/chat/chat-motion.tsx`
- `apps/web/app/globals.css`
- `apps/web/components/editors/shiki/shiki-code-block.tsx`
- `apps/web/components/task/chat/use-chat-scroll-motion.test.tsx`
- `apps/web/e2e/tests/chat/auto-scroll-toggle.spec.ts`
- `apps/web/e2e/tests/chat/mobile-auto-scroll-toggle.spec.ts`
- `apps/web/e2e/tests/chat/reading-stability-helpers.ts`

## Dependencies

None.

## Risks

Native anchoring can bypass motion cancellation. Check the immediate path
with a visible bottom sentinel and verify that session replacement releases
suppression.

## Parallelism

sequential

## Inputs

Use the linked design's Reading expanded thinking section, existing
mobile-markdown-wrap.spec.ts fixture and reading-stability-helpers.ts.

## Results

```json
[
  {
    "id": "interrupt",
    "attempt": 1,
    "revision": "5c7be37b66 + working tree",
    "digest": "3745de9ba0c39a1a81c703df2d89f7fa30df4a5c781e07f308e5a92421315607",
    "observed": "The hook had no inspection action in the initial Vitest run.",
    "evidence": [
      "~/.cache/kdev-control/runs/thinking-5c7be/red.txt"
    ],
    "verdict": "fail",
    "sha256": {
      "~/.cache/kdev-control/runs/thinking-5c7be/red.txt": "ffe514fae0be03a31f44bcc85e4407c78e0254648d1daf925857b99b33ac27af"
    }
  },
  {
    "id": "expand",
    "attempt": 1,
    "revision": "5c7be37b66 + working tree",
    "digest": "3745de9ba0c39a1a81c703df2d89f7fa30df4a5c781e07f308e5a92421315607",
    "observed": "Chromium moved the row by 1111 CSS px with animations enabled, disabled and reduced.",
    "evidence": [
      "~/.cache/kdev-control/runs/thinking-5c7be/red.txt"
    ],
    "verdict": "fail",
    "sha256": {
      "~/.cache/kdev-control/runs/thinking-5c7be/red.txt": "ffe514fae0be03a31f44bcc85e4407c78e0254648d1daf925857b99b33ac27af"
    }
  },
  {
    "id": "interrupt",
    "attempt": 2,
    "revision": "5c7be37b66 + working tree",
    "digest": "40d5c83a42ef1b6d2e6bcf1182bb2ebe40e56e44cf3d7e67fe4e6e5e1a817402",
    "observed": "The hook drops the queued resize and animation, resumes at bottom and clears inspection on session change.",
    "evidence": [
      "~/.cache/kdev-control/runs/thinking-5c7be/original/unit.txt"
    ],
    "verdict": "pass",
    "resolution": "Pause queued follow and suppress the bottom anchor before the Thinking row changes height.",
    "sha256": {
      "~/.cache/kdev-control/runs/thinking-5c7be/original/unit.txt": "3505f752c86165d0ccf326ccf450af044946de08d65d37b3c6c5b5fdd290482c"
    }
  },
  {
    "id": "expand",
    "attempt": 2,
    "revision": "5c7be37b66 + working tree",
    "digest": "40d5c83a42ef1b6d2e6bcf1182bb2ebe40e56e44cf3d7e67fe4e6e5e1a817402",
    "observed": "All six browser configurations held the Thinking row within one CSS pixel through expansion, output and collapse.",
    "evidence": [
      "~/.cache/kdev-control/runs/thinking-5c7be/original/frames.json",
      "~/.cache/kdev-control/runs/thinking-5c7be/original/browser.txt"
    ],
    "verdict": "pass",
    "resolution": "Pause queued follow and suppress the bottom anchor before the Thinking row changes height.",
    "review": {
      "desktop/collapsed": {
        "capture": "~/.cache/kdev-control/runs/thinking-5c7be/original/desktop/collapsed.png",
        "simplicity_verdict": "pass",
        "simplicity": "The same header closes the block.",
        "visual_verdict": "pass",
        "visual": "The preview and reply are back in place."
      },
      "desktop/expanded": {
        "capture": "~/.cache/kdev-control/runs/thinking-5c7be/original/desktop/expanded.png",
        "simplicity_verdict": "pass",
        "simplicity": "One activation reveals the reasoning below the same header.",
        "visual_verdict": "pass",
        "visual": "The first lines fit between the header and composer."
      },
      "phone/collapsed": {
        "capture": "~/.cache/kdev-control/runs/thinking-5c7be/original/phone/collapsed.png",
        "simplicity_verdict": "pass",
        "simplicity": "The same header closes the block.",
        "visual_verdict": "pass",
        "visual": "The preview and reply are back in place."
      },
      "phone/expanded": {
        "capture": "~/.cache/kdev-control/runs/thinking-5c7be/original/phone/expanded.png",
        "simplicity_verdict": "pass",
        "simplicity": "One activation reveals the reasoning below the same header.",
        "visual_verdict": "pass",
        "visual": "The first lines fit between the header and composer."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/thinking-5c7be/original/frames.json": "b0a421abbbd846b08d80fdbe80f1561ac8f9525a7044a4d738fbb044ff0b0857",
      "~/.cache/kdev-control/runs/thinking-5c7be/original/browser.txt": "ccc32360e0a82de356eff90dd3d38d0a708de3deda0b3bc2133a206cc0aeb3f2",
      "~/.cache/kdev-control/runs/thinking-5c7be/original/desktop/collapsed.png": "b1a46357aed44c0e6dfd03a0f94849e0f749ccc47a2660ae2767d0c575b2a033",
      "~/.cache/kdev-control/runs/thinking-5c7be/original/desktop/expanded.png": "0c941322109cee26924eb17b322a3702854dc9c5293e0b6c85235bb99e02a90b",
      "~/.cache/kdev-control/runs/thinking-5c7be/original/phone/collapsed.png": "9db3a8f8dc559672555da187502ac03c4f8470cbb664fe793b380d2af5ed403c",
      "~/.cache/kdev-control/runs/thinking-5c7be/original/phone/expanded.png": "a90a6dd3f020e8babc032bf802336f8c012198a4301622c6d333b597b848ff05"
    }
  },
  {
    "id": "recover",
    "attempt": 1,
    "revision": "5c7be37b66 + working tree",
    "digest": "40d5c83a42ef1b6d2e6bcf1182bb2ebe40e56e44cf3d7e67fe4e6e5e1a817402",
    "observed": "Collapse at the end, scrolling back to bottom and Jump to latest restored enabled following. Disabled sessions remained frozen after new output.",
    "evidence": [
      "~/.cache/kdev-control/runs/thinking-5c7be/original/frames.json",
      "~/.cache/kdev-control/runs/thinking-5c7be/original/browser.txt"
    ],
    "verdict": "pass",
    "review": {
      "desktop/reading": {
        "capture": "~/.cache/kdev-control/runs/thinking-5c7be/original/desktop/reading.png",
        "simplicity_verdict": "pass",
        "simplicity": "New output needs no corrective scrolling.",
        "visual_verdict": "pass",
        "visual": "The visible detail stays clear of the composer."
      },
      "desktop/returned": {
        "capture": "~/.cache/kdev-control/runs/thinking-5c7be/original/desktop/returned.png",
        "simplicity_verdict": "pass",
        "simplicity": "Jump to latest restores access to the newest reply.",
        "visual_verdict": "pass",
        "visual": "The last reply is visible above the composer."
      },
      "phone/reading": {
        "capture": "~/.cache/kdev-control/runs/thinking-5c7be/original/phone/reading.png",
        "simplicity_verdict": "pass",
        "simplicity": "New output needs no corrective scrolling.",
        "visual_verdict": "pass",
        "visual": "The visible detail stays clear of the composer."
      },
      "phone/returned": {
        "capture": "~/.cache/kdev-control/runs/thinking-5c7be/original/phone/returned.png",
        "simplicity_verdict": "pass",
        "simplicity": "Jump to latest restores access to the newest reply.",
        "visual_verdict": "pass",
        "visual": "The last reply is visible above the composer."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/thinking-5c7be/original/frames.json": "b0a421abbbd846b08d80fdbe80f1561ac8f9525a7044a4d738fbb044ff0b0857",
      "~/.cache/kdev-control/runs/thinking-5c7be/original/browser.txt": "ccc32360e0a82de356eff90dd3d38d0a708de3deda0b3bc2133a206cc0aeb3f2",
      "~/.cache/kdev-control/runs/thinking-5c7be/original/desktop/reading.png": "71688c6c12f3b73d644460f469efa155e782f878779cab0dbcd0b62e9747551e",
      "~/.cache/kdev-control/runs/thinking-5c7be/original/desktop/returned.png": "efa5b022fb228f6d2b121dc324980414c68859e46fb669bd3206fda267116d1d",
      "~/.cache/kdev-control/runs/thinking-5c7be/original/phone/reading.png": "c1e0e6dab1a80d2538bd17e2f54454f838f31e082bc8b9ace2f21c36dc7b763e",
      "~/.cache/kdev-control/runs/thinking-5c7be/original/phone/returned.png": "30c8ec43ea52ab2c57455a4963220ad5455d3e7977fb3c4a86bc8e0c09588b43"
    }
  },
  {
    "id": "interrupt",
    "attempt": 3,
    "revision": "5c7be37b66 + working tree",
    "digest": "7f062b79830e47a437f13096d12bf2d4e62ec4208d15e0e8e25ee32b2b6e000f",
    "observed": "The hook drops the queued resize and animation, resumes at bottom and clears inspection on session change.",
    "evidence": [
      "~/.cache/kdev-control/runs/thinking-5c7be/first/unit.txt"
    ],
    "verdict": "pass",
    "resolution": "Moved the inspection callback into useInspectionPause to satisfy the function size check. Repeated the browser and unit checks.",
    "sha256": {
      "~/.cache/kdev-control/runs/thinking-5c7be/first/unit.txt": "6f486a8e46d4a97e2f369615423eb94797151227c37e40cd30541cd579ae211f"
    }
  },
  {
    "id": "expand",
    "attempt": 3,
    "revision": "5c7be37b66 + working tree",
    "digest": "7f062b79830e47a437f13096d12bf2d4e62ec4208d15e0e8e25ee32b2b6e000f",
    "observed": "All six browser configurations held the Thinking row within one CSS pixel through expansion, output and collapse.",
    "evidence": [
      "~/.cache/kdev-control/runs/thinking-5c7be/first/frames.json",
      "~/.cache/kdev-control/runs/thinking-5c7be/first/browser.txt"
    ],
    "verdict": "pass",
    "resolution": "Moved the inspection callback into useInspectionPause to satisfy the function size check. Repeated the browser and unit checks.",
    "review": {
      "desktop/collapsed": {
        "capture": "~/.cache/kdev-control/runs/thinking-5c7be/first/desktop/collapsed.png",
        "simplicity_verdict": "pass",
        "simplicity": "The same header closes the block.",
        "visual_verdict": "pass",
        "visual": "The preview and reply are back in place."
      },
      "desktop/expanded": {
        "capture": "~/.cache/kdev-control/runs/thinking-5c7be/first/desktop/expanded.png",
        "simplicity_verdict": "pass",
        "simplicity": "One activation reveals the reasoning below the same header.",
        "visual_verdict": "pass",
        "visual": "The first lines fit between the header and composer."
      },
      "phone/collapsed": {
        "capture": "~/.cache/kdev-control/runs/thinking-5c7be/first/phone/collapsed.png",
        "simplicity_verdict": "pass",
        "simplicity": "The same header closes the block.",
        "visual_verdict": "pass",
        "visual": "The preview and reply are back in place."
      },
      "phone/expanded": {
        "capture": "~/.cache/kdev-control/runs/thinking-5c7be/first/phone/expanded.png",
        "simplicity_verdict": "pass",
        "simplicity": "One activation reveals the reasoning below the same header.",
        "visual_verdict": "pass",
        "visual": "The first lines fit between the header and composer."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/thinking-5c7be/first/frames.json": "56ca9f8a479e2152d10f952132ba23bd76bd1f3589557d7de93cb2f35365e354",
      "~/.cache/kdev-control/runs/thinking-5c7be/first/browser.txt": "1b113dd84a25af410a4d06cde9d49816553cdf3a1bc92935ae73391474faefaf",
      "~/.cache/kdev-control/runs/thinking-5c7be/first/desktop/collapsed.png": "e3c298046a440e6707317de3fe7b060a439932f79139b30180407afc08a44b1b",
      "~/.cache/kdev-control/runs/thinking-5c7be/first/desktop/expanded.png": "653feb8e8553bd8ea97a8fe73e828040ac38c6f11c4438f111e827f98c2282fa",
      "~/.cache/kdev-control/runs/thinking-5c7be/first/phone/collapsed.png": "9db3a8f8dc559672555da187502ac03c4f8470cbb664fe793b380d2af5ed403c",
      "~/.cache/kdev-control/runs/thinking-5c7be/first/phone/expanded.png": "a90a6dd3f020e8babc032bf802336f8c012198a4301622c6d333b597b848ff05"
    }
  },
  {
    "id": "recover",
    "attempt": 2,
    "revision": "5c7be37b66 + working tree",
    "digest": "7f062b79830e47a437f13096d12bf2d4e62ec4208d15e0e8e25ee32b2b6e000f",
    "observed": "Collapse at the end, scrolling back to bottom and Jump to latest restored enabled following. Disabled sessions remained frozen after new output.",
    "evidence": [
      "~/.cache/kdev-control/runs/thinking-5c7be/first/frames.json",
      "~/.cache/kdev-control/runs/thinking-5c7be/first/browser.txt"
    ],
    "verdict": "pass",
    "review": {
      "desktop/reading": {
        "capture": "~/.cache/kdev-control/runs/thinking-5c7be/first/desktop/reading.png",
        "simplicity_verdict": "pass",
        "simplicity": "New output needs no corrective scrolling.",
        "visual_verdict": "pass",
        "visual": "The visible detail stays clear of the composer."
      },
      "desktop/returned": {
        "capture": "~/.cache/kdev-control/runs/thinking-5c7be/first/desktop/returned.png",
        "simplicity_verdict": "pass",
        "simplicity": "Jump to latest restores access to the newest reply.",
        "visual_verdict": "pass",
        "visual": "The last reply is visible above the composer."
      },
      "phone/reading": {
        "capture": "~/.cache/kdev-control/runs/thinking-5c7be/first/phone/reading.png",
        "simplicity_verdict": "pass",
        "simplicity": "New output needs no corrective scrolling.",
        "visual_verdict": "pass",
        "visual": "The visible detail stays clear of the composer."
      },
      "phone/returned": {
        "capture": "~/.cache/kdev-control/runs/thinking-5c7be/first/phone/returned.png",
        "simplicity_verdict": "pass",
        "simplicity": "Jump to latest restores access to the newest reply.",
        "visual_verdict": "pass",
        "visual": "The last reply is visible above the composer."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/thinking-5c7be/first/frames.json": "56ca9f8a479e2152d10f952132ba23bd76bd1f3589557d7de93cb2f35365e354",
      "~/.cache/kdev-control/runs/thinking-5c7be/first/browser.txt": "1b113dd84a25af410a4d06cde9d49816553cdf3a1bc92935ae73391474faefaf",
      "~/.cache/kdev-control/runs/thinking-5c7be/first/desktop/reading.png": "629474159407192020e25e674e8053dd1d8903269b6234b57a93ecbca80e57d0",
      "~/.cache/kdev-control/runs/thinking-5c7be/first/desktop/returned.png": "247a8fd919fbfcce4ec7e8c5f7bcd48b5875d6f1a1bf453ca2cd0c6ea29eabb8",
      "~/.cache/kdev-control/runs/thinking-5c7be/first/phone/reading.png": "c1e0e6dab1a80d2538bd17e2f54454f838f31e082bc8b9ace2f21c36dc7b763e",
      "~/.cache/kdev-control/runs/thinking-5c7be/first/phone/returned.png": "30c8ec43ea52ab2c57455a4963220ad5455d3e7977fb3c4a86bc8e0c09588b43"
    },
    "resolution": "Moved the inspection callback into useInspectionPause to satisfy the function size check. Repeated the browser and unit checks."
  },
  {
    "id": "interrupt",
    "attempt": 4,
    "revision": "0ff5da4efd + regression tests",
    "digest": "027ddda5991cc0a52fb3f75cec26851a1cd92a914c7eef1408599d0259f7fe8b",
    "observed": "Re-enabling without new content triggered follow. The desktop row moved 1111 CSS pixels.",
    "evidence": [
      "~/.cache/kdev-control/runs/thinking-5c7be/toggle-red.txt"
    ],
    "verdict": "fail",
    "sha256": {
      "~/.cache/kdev-control/runs/thinking-5c7be/toggle-red.txt": "136a5ef7136b5fda70eac6bc9121cc6f6dcd48d1764b8773ee7c9df472f21717"
    },
    "resolution": "Extended the test to reproduce review comment 4976020211."
  },
  {
    "id": "recover",
    "attempt": 3,
    "revision": "0ff5da4efd + regression tests",
    "digest": "027ddda5991cc0a52fb3f75cec26851a1cd92a914c7eef1408599d0259f7fe8b",
    "observed": "Re-enabling without new content triggered follow. The desktop row moved 1111 CSS pixels.",
    "evidence": [
      "~/.cache/kdev-control/runs/thinking-5c7be/toggle-red.txt"
    ],
    "verdict": "fail",
    "sha256": {
      "~/.cache/kdev-control/runs/thinking-5c7be/toggle-red.txt": "136a5ef7136b5fda70eac6bc9121cc6f6dcd48d1764b8773ee7c9df472f21717"
    },
    "resolution": "Extended the test to reproduce review comment 4976020211."
  },
  {
    "id": "interrupt",
    "attempt": 5,
    "revision": "0ff5da4efd + working tree",
    "digest": "e5de9f0c50b1cab1ed7b99c209d07ec47b0f9bc9c783324eadd1bc6e7f8108b0",
    "observed": "The hook drops the queued resize and animation, resumes at bottom and clears inspection on session change.",
    "evidence": [
      "~/.cache/kdev-control/runs/thinking-5c7be/toggle/unit.txt"
    ],
    "verdict": "pass",
    "resolution": "Keep inspection across preference changes and only resume at the measured bottom. Repeated all checks including the toggle round trip.",
    "sha256": {
      "~/.cache/kdev-control/runs/thinking-5c7be/toggle/unit.txt": "72f176f6109e52d080628e18656f8d56319dfaaec70f860aaa38e998cd4f2d5d"
    }
  },
  {
    "id": "expand",
    "attempt": 4,
    "revision": "0ff5da4efd + working tree",
    "digest": "e5de9f0c50b1cab1ed7b99c209d07ec47b0f9bc9c783324eadd1bc6e7f8108b0",
    "observed": "All six browser configurations held the Thinking row within one CSS pixel through expansion, output and collapse.",
    "evidence": [
      "~/.cache/kdev-control/runs/thinking-5c7be/toggle/frames.json",
      "~/.cache/kdev-control/runs/thinking-5c7be/toggle/browser.txt"
    ],
    "verdict": "pass",
    "resolution": "Keep inspection across preference changes and only resume at the measured bottom. Repeated all checks including the toggle round trip.",
    "review": {
      "desktop/collapsed": {
        "capture": "~/.cache/kdev-control/runs/thinking-5c7be/toggle/desktop/collapsed.png",
        "simplicity_verdict": "pass",
        "simplicity": "The same header closes the block.",
        "visual_verdict": "pass",
        "visual": "The preview and reply are back in place."
      },
      "desktop/expanded": {
        "capture": "~/.cache/kdev-control/runs/thinking-5c7be/toggle/desktop/expanded.png",
        "simplicity_verdict": "pass",
        "simplicity": "One activation reveals the reasoning below the same header.",
        "visual_verdict": "pass",
        "visual": "The first lines fit between the header and composer."
      },
      "phone/collapsed": {
        "capture": "~/.cache/kdev-control/runs/thinking-5c7be/toggle/phone/collapsed.png",
        "simplicity_verdict": "pass",
        "simplicity": "The same header closes the block.",
        "visual_verdict": "pass",
        "visual": "The preview and reply are back in place."
      },
      "phone/expanded": {
        "capture": "~/.cache/kdev-control/runs/thinking-5c7be/toggle/phone/expanded.png",
        "simplicity_verdict": "pass",
        "simplicity": "One activation reveals the reasoning below the same header.",
        "visual_verdict": "pass",
        "visual": "The first lines fit between the header and composer."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/thinking-5c7be/toggle/frames.json": "16493803aec21d8f339308084d6de3a3391cc7a4f66f4fd50a98d6238bbc2ce6",
      "~/.cache/kdev-control/runs/thinking-5c7be/toggle/browser.txt": "5b65daaef34ef9389962f619dfacbddad95a659a9491800202d908a23963892a",
      "~/.cache/kdev-control/runs/thinking-5c7be/toggle/desktop/collapsed.png": "8db6a27bd924b261f059832bb65ebe8ccfd57a6319288c3164461bd300a77ced",
      "~/.cache/kdev-control/runs/thinking-5c7be/toggle/desktop/expanded.png": "5fdfd5a00b08c69f2a090a232e7eb6b1f52ca67be54e2adf64aaaf47c3af9b7f",
      "~/.cache/kdev-control/runs/thinking-5c7be/toggle/phone/collapsed.png": "9db3a8f8dc559672555da187502ac03c4f8470cbb664fe793b380d2af5ed403c",
      "~/.cache/kdev-control/runs/thinking-5c7be/toggle/phone/expanded.png": "a90a6dd3f020e8babc032bf802336f8c012198a4301622c6d333b597b848ff05"
    }
  },
  {
    "id": "recover",
    "attempt": 4,
    "revision": "0ff5da4efd + working tree",
    "digest": "e5de9f0c50b1cab1ed7b99c209d07ec47b0f9bc9c783324eadd1bc6e7f8108b0",
    "observed": "Collapse at the end, scrolling back to bottom and Jump to latest restored enabled following. Disabled sessions remained frozen after new output.",
    "evidence": [
      "~/.cache/kdev-control/runs/thinking-5c7be/toggle/frames.json",
      "~/.cache/kdev-control/runs/thinking-5c7be/toggle/browser.txt"
    ],
    "verdict": "pass",
    "review": {
      "desktop/reading": {
        "capture": "~/.cache/kdev-control/runs/thinking-5c7be/toggle/desktop/reading.png",
        "simplicity_verdict": "pass",
        "simplicity": "New output needs no corrective scrolling.",
        "visual_verdict": "pass",
        "visual": "The visible detail stays clear of the composer."
      },
      "desktop/returned": {
        "capture": "~/.cache/kdev-control/runs/thinking-5c7be/toggle/desktop/returned.png",
        "simplicity_verdict": "pass",
        "simplicity": "Jump to latest restores access to the newest reply.",
        "visual_verdict": "pass",
        "visual": "The last reply is visible above the composer."
      },
      "phone/reading": {
        "capture": "~/.cache/kdev-control/runs/thinking-5c7be/toggle/phone/reading.png",
        "simplicity_verdict": "pass",
        "simplicity": "New output needs no corrective scrolling.",
        "visual_verdict": "pass",
        "visual": "The visible detail stays clear of the composer."
      },
      "phone/returned": {
        "capture": "~/.cache/kdev-control/runs/thinking-5c7be/toggle/phone/returned.png",
        "simplicity_verdict": "pass",
        "simplicity": "Jump to latest restores access to the newest reply.",
        "visual_verdict": "pass",
        "visual": "The last reply is visible above the composer."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/thinking-5c7be/toggle/frames.json": "16493803aec21d8f339308084d6de3a3391cc7a4f66f4fd50a98d6238bbc2ce6",
      "~/.cache/kdev-control/runs/thinking-5c7be/toggle/browser.txt": "5b65daaef34ef9389962f619dfacbddad95a659a9491800202d908a23963892a",
      "~/.cache/kdev-control/runs/thinking-5c7be/toggle/desktop/reading.png": "2984b2e54ec68cb0a1e7ce1cc2f6004ca128da0094baf07aa95302c4cfcbe448",
      "~/.cache/kdev-control/runs/thinking-5c7be/toggle/desktop/returned.png": "a3103dd670bb1b718210e24130a508d2c755d89cfe30c53dc89437f66302baea",
      "~/.cache/kdev-control/runs/thinking-5c7be/toggle/phone/reading.png": "c1e0e6dab1a80d2538bd17e2f54454f838f31e082bc8b9ace2f21c36dc7b763e",
      "~/.cache/kdev-control/runs/thinking-5c7be/toggle/phone/returned.png": "30c8ec43ea52ab2c57455a4963220ad5455d3e7977fb3c4a86bc8e0c09588b43"
    },
    "resolution": "Keep inspection across preference changes and only resume at the measured bottom. Repeated all checks including the toggle round trip."
  },
  {
    "id": "expand",
    "attempt": 5,
    "revision": "dc7e5695bd + regression test",
    "digest": "2fed919e7d5f9ef906015c664aa3b4dfc522ee33d18bcf164b1a918fee1e7c8f",
    "observed": "The paragraph below wrapped TypeScript shifted from 607.125px to 622.125px as highlighting loaded.",
    "evidence": [
      "~/.cache/kdev-control/runs/thinking-5c7be/code-red.txt"
    ],
    "verdict": "fail",
    "sha256": {
      "~/.cache/kdev-control/runs/thinking-5c7be/code-red.txt": "92881c2d70c64ae59821b8ee97d359b1fbb62f312ca3e0e16f4eef2df94416ce"
    },
    "resolution": "Measured text inside the block independently from the header."
  },
  {
    "id": "interrupt",
    "attempt": 6,
    "revision": "dc7e5695bd + working tree",
    "digest": "71847415a06eda22ce080d13968f8331fc04713dd199433b371ff2c633331931",
    "observed": "The hook drops the queued resize and animation, resumes at bottom and clears inspection on session change.",
    "evidence": [
      "~/.cache/kdev-control/runs/thinking-5c7be/unit.txt"
    ],
    "verdict": "pass",
    "resolution": "Use identical code metrics before and after highlighting. Repeated all checks with wrapped TypeScript.",
    "sha256": {
      "~/.cache/kdev-control/runs/thinking-5c7be/unit.txt": "60bb2e8bcbbe28c35ca4479032d5d8ad90818d5ea55fcf26f7dadfb88592f8e8"
    }
  },
  {
    "id": "expand",
    "attempt": 6,
    "revision": "dc7e5695bd + working tree",
    "digest": "71847415a06eda22ce080d13968f8331fc04713dd199433b371ff2c633331931",
    "observed": "All six browser configurations held the Thinking row within one CSS pixel through expansion, output and collapse. Text after code remained within one pixel through highlighting and font loading.",
    "evidence": [
      "~/.cache/kdev-control/runs/thinking-5c7be/frames.json",
      "~/.cache/kdev-control/runs/thinking-5c7be/browser.txt"
    ],
    "verdict": "pass",
    "resolution": "Use identical code metrics before and after highlighting. Repeated all checks with wrapped TypeScript.",
    "review": {
      "desktop/collapsed": {
        "capture": "~/.cache/kdev-control/runs/thinking-5c7be/desktop/collapsed.png",
        "simplicity_verdict": "pass",
        "simplicity": "The same header closes the block.",
        "visual_verdict": "pass",
        "visual": "The preview and reply are back in place."
      },
      "desktop/expanded": {
        "capture": "~/.cache/kdev-control/runs/thinking-5c7be/desktop/expanded.png",
        "simplicity_verdict": "pass",
        "simplicity": "One activation reveals the reasoning below the same header.",
        "visual_verdict": "pass",
        "visual": "The first lines fit between the header and composer."
      },
      "phone/collapsed": {
        "capture": "~/.cache/kdev-control/runs/thinking-5c7be/phone/collapsed.png",
        "simplicity_verdict": "pass",
        "simplicity": "The same header closes the block.",
        "visual_verdict": "pass",
        "visual": "The preview and reply are back in place."
      },
      "phone/expanded": {
        "capture": "~/.cache/kdev-control/runs/thinking-5c7be/phone/expanded.png",
        "simplicity_verdict": "pass",
        "simplicity": "One activation reveals the reasoning below the same header.",
        "visual_verdict": "pass",
        "visual": "The first lines fit between the header and composer."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/thinking-5c7be/frames.json": "0dfe0c7534ae3fd03af84df453427a2d918d87850b8a78a5f055d49fc434614a",
      "~/.cache/kdev-control/runs/thinking-5c7be/browser.txt": "06ceea3a50017cd3883318706f8db6012a3b33b3c7ed87fc763aac5c4fd54146",
      "~/.cache/kdev-control/runs/thinking-5c7be/desktop/collapsed.png": "7fbcb3c08157d5526a457403fd21018e01735b05e42404e4cb5a975572bf4736",
      "~/.cache/kdev-control/runs/thinking-5c7be/desktop/expanded.png": "b7496909d29bc1b8776400d01fd6e83de455a99f3d8884de910ca0f4dfe8dbd2",
      "~/.cache/kdev-control/runs/thinking-5c7be/phone/collapsed.png": "9db3a8f8dc559672555da187502ac03c4f8470cbb664fe793b380d2af5ed403c",
      "~/.cache/kdev-control/runs/thinking-5c7be/phone/expanded.png": "52cbc6b727b497a8c4e53a5472d898fb39ea2e51aef31de3cc24a52ba9b24c55"
    }
  },
  {
    "id": "recover",
    "attempt": 5,
    "revision": "dc7e5695bd + working tree",
    "digest": "71847415a06eda22ce080d13968f8331fc04713dd199433b371ff2c633331931",
    "observed": "Collapse at the end, scrolling back to bottom and Jump to latest restored enabled following. Disabled sessions remained frozen after new output.",
    "evidence": [
      "~/.cache/kdev-control/runs/thinking-5c7be/frames.json",
      "~/.cache/kdev-control/runs/thinking-5c7be/browser.txt"
    ],
    "verdict": "pass",
    "review": {
      "desktop/reading": {
        "capture": "~/.cache/kdev-control/runs/thinking-5c7be/desktop/reading.png",
        "simplicity_verdict": "pass",
        "simplicity": "New output needs no corrective scrolling.",
        "visual_verdict": "pass",
        "visual": "The visible detail stays clear of the composer."
      },
      "desktop/returned": {
        "capture": "~/.cache/kdev-control/runs/thinking-5c7be/desktop/returned.png",
        "simplicity_verdict": "pass",
        "simplicity": "Jump to latest restores access to the newest reply.",
        "visual_verdict": "pass",
        "visual": "The last reply is visible above the composer."
      },
      "phone/reading": {
        "capture": "~/.cache/kdev-control/runs/thinking-5c7be/phone/reading.png",
        "simplicity_verdict": "pass",
        "simplicity": "New output needs no corrective scrolling.",
        "visual_verdict": "pass",
        "visual": "The visible detail stays clear of the composer."
      },
      "phone/returned": {
        "capture": "~/.cache/kdev-control/runs/thinking-5c7be/phone/returned.png",
        "simplicity_verdict": "pass",
        "simplicity": "Jump to latest restores access to the newest reply.",
        "visual_verdict": "pass",
        "visual": "The last reply is visible above the composer."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/thinking-5c7be/frames.json": "0dfe0c7534ae3fd03af84df453427a2d918d87850b8a78a5f055d49fc434614a",
      "~/.cache/kdev-control/runs/thinking-5c7be/browser.txt": "06ceea3a50017cd3883318706f8db6012a3b33b3c7ed87fc763aac5c4fd54146",
      "~/.cache/kdev-control/runs/thinking-5c7be/desktop/reading.png": "6b653de475636c8850a1949f627daa2eb68c9dc5676fef3cc4714875fdbfc676",
      "~/.cache/kdev-control/runs/thinking-5c7be/desktop/returned.png": "c604c166137254e092633593e69e176e906f6b990a6d6a91729ee0d08687365d",
      "~/.cache/kdev-control/runs/thinking-5c7be/phone/reading.png": "1f9d3a25c36f30146bf5e0a9f8ad6204693e5752f8f5ee857ac299c4e34139af",
      "~/.cache/kdev-control/runs/thinking-5c7be/phone/returned.png": "38b8b37ec92a417b473beef2ebd876ec4f6a0938bc9ad8e7b9fff7797dd12aac"
    },
    "resolution": "Use identical code metrics before and after highlighting. Repeated all checks with wrapped TypeScript."
  }
]
```
