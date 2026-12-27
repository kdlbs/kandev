---
id: "01-align-headers"
specification_version: 1
title: "Align headers and fit PR links"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-UI-CHANGES-ROOTS-001
acceptance_criteria:
  - AC-UI-CHANGES-ROOTS-001.5
  - AC-UI-CHANGES-ROOTS-001.7
  - AC-UI-CHANGES-ROOTS-001.8
system_design:
  - ../../specs/ui/system-design/changes-repository-sections.md
---

# Task 01: Align headers and fit PR links

## Summary

Keep repository rows flush and aligned. Move excess links into counted overflow.

## In scope

Replace old gap assertions first. Remove repository padding and band styling.
Align disclosure and text without moving files. Fit whole icon-number anchors
and expose all remaining PRs via the shared responsive menu.

## Out of scope

PR routing, provider calls, toolbar and history layout.

## Acceptance

- Align chevrons and names with dots and section labels within one CSS pixel.
- Keep neighboring root rows flush and all links reachable on one line.
- Preserve focus, root state, link destinations and accessible status.

## ASCII UI preview

UI-01, Task > Changes, scrolling under the fixed toolbar. Geometry and links
scenarios cover AC-UI-CHANGES-ROOTS-001.5, AC-UI-CHANGES-ROOTS-001.7 and
AC-UI-CHANGES-ROOTS-001.8. Numbers and names are examples.

```text
Before                       After, wide
 v master   #15380 Open      v master     P #15380  P #15381  M #15378
#15381 Open #15378 Merged    * UNSTAGED
-------------------------    * COMMITS
* UNSTAGED                   > kandev
                             > plugin

After, narrow dock or phone    +2 menu
v long-repo...  P #15380 +2    P #15381   Fix spacing
* STAGED                       M #15378   Update tree
* COMMITS
```

P and M represent linked PR and merge icons. Keep the two columns aligned
and rows flush. Hide the link area when empty. Use a phone bottom sheet
with independent touch targets and a desktop anchored menu.

[Combined preview](plan.md#ascii-ui-preview)

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "docs/specs/ui/requirements/changes-repository-sections.md",
    "docs/specs/ui/system-design/changes-repository-sections.md",
    "apps/web/components/task/changes-root-header.tsx",
    "apps/web/components/task/changes-root-pull-requests.ts",
    "apps/web/components/task/changes-panel-group-header.tsx",
    "apps/web/components/task/changes-timeline-model.ts",
    "apps/web/components/task/changes-timeline-working-tree.tsx",
    "apps/web/components/task/changes-timeline-repository-spacing.test.ts",
    "apps/web/components/task/changes-timeline-working-tree.test.tsx",
    "apps/web/e2e/tests/git/changes-panel-roots.ts",
    "apps/web/e2e/tests/git/changes-panel-narrow-dock.ts",
    "apps/web/e2e/tests/git/changes-panel-multi-repo-indent.spec.ts",
    "apps/web/e2e/tests/task/mobile-changes-panel.spec.ts"
  ],
  "scenarios": [
    {
      "id": "geometry",
      "ac": ["AC-UI-CHANGES-ROOTS-001.7"],
      "owner": "01-align-headers",
      "setup": "Three roots with staged and unstaged files, history and one long name, no PRs",
      "action": "Collapse two, then all, scroll and reopen",
      "expected": "No band, border or gap between adjacent headers. Centers and text starts align within 1px. Files retain indentation.",
      "check": "Vitest spacing and both Playwright projects measuring DOM bounds and comparing UI-01 captures",
      "surfaces": ["desktop/mixed","desktop/collapsed","desktop/restored","phone/mixed","phone/collapsed","phone/restored"]
    },
    {
      "id": "links",
      "ac": ["AC-UI-CHANGES-ROOTS-001.5","AC-UI-CHANGES-ROOTS-001.8"],
      "owner": "01-align-headers",
      "setup": "Long root with open, merged, draft and closed PRs plus enough links for double-digit overflow",
      "action": "Resize wide to narrow, open inline and overflow links by keyboard or touch, dismiss, widen and refresh to one link",
      "expected": "Single line with accurate count, all URLs reachable once, accessible statuses, no root toggle or horizontal scroll. Focus returns and inline links recover.",
      "check": "Vitest working tree and both Playwright projects checking anchors, focus, row bounds, 44px touch targets and UI-01 captures",
      "surfaces": ["desktop/inline","desktop/menu","desktop/recovered","phone/inline","phone/menu","phone/recovered"]
    }
  ]
}
```

## Verification

Run the focused tests and retain logs and screenshots for both scenarios.
Review each capture for alignment and independent controls.

```bash
(cd apps/web && pnpm exec vitest run components/task/changes-timeline-repository-spacing.test.ts components/task/changes-timeline-working-tree.test.tsx)
(cd apps/web && CAPTURE_PR_ASSETS=1 pnpm e2e:run --project chromium tests/git/changes-panel-multi-repo-indent.spec.ts)
(cd apps/web && CAPTURE_PR_ASSETS=1 pnpm e2e:run --project mobile-chrome tests/task/mobile-changes-panel.spec.ts)
```

## Files likely touched

See scenario inputs. Include all changed locale files in inputs before verification.

## Dependencies

None.

## Risks

Reserve overflow width before placing links. Verify shrinking while the menu
is open cannot strand keyboard focus or cover a section action after dismissal.

## Parallelism

sequential

## Inputs

[Repository requirements](../../specs/ui/requirements/changes-repository-sections.md)
and [responsive rendering](../../specs/ui/system-design/changes-repository-sections.md#responsive-rendering).

## Results

The initial tests exposed the old 4px gap and visible status words.
The first desktop reload restored a PR tab, so the test now waits for the dock.
The first phone run found a lost folder inset. Moving that inset to the folder
preserves the section alignment. Repeated the focused checks above with
verified builds and the repository actions case on mobile-chrome.

```json
[
  {
    "id": "geometry",
    "attempt": 1,
    "revision": "3907ce20af09d46d9e832c2dc33e0de746dc0772 + working tree",
    "digest": "eb5ba78ce628606061fe163bb787ea47348b9a9e65ec9365c04605c492fd0b5f",
    "observed": "Three-root model and two-root browser fixtures passed. Adjacent rows meet at 0px, both columns align within 1px and phone folders retain their inset.",
    "evidence": [
      ".kandev/proof/headers/unit.log",
      ".kandev/proof/headers/desktop.log",
      ".kandev/proof/headers/phone.log"
    ],
    "review": {
      "desktop/mixed": {
        "capture": ".kandev/proof/headers/desktop/changes-panel-multi-repo-indent--root-gap-mixed.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "One root stays open while the other collapses.",
        "visual": "The two names start in the same column."
      },
      "desktop/collapsed": {
        "capture": ".kandev/proof/headers/desktop/changes-panel-multi-repo-indent--root-gap-collapsed.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Both PR links remain available.",
        "visual": "The two rows meet without a rule or spacer."
      },
      "desktop/restored": {
        "capture": ".kandev/proof/headers/desktop/changes-panel-multi-repo-indent--root-gap-restored.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Both trees reopen with the original actions.",
        "visual": "Dots and labels align with disclosure centers and names. Folders remain indented."
      },
      "phone/mixed": {
        "capture": ".kandev/proof/headers/phone/mobile-changes-panel--root-gap-mixed.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "One root stays open while the other collapses.",
        "visual": "The two names start in the same column."
      },
      "phone/collapsed": {
        "capture": ".kandev/proof/headers/phone/mobile-changes-panel--root-gap-collapsed.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Both PR links remain available.",
        "visual": "The two rows meet without a rule or spacer."
      },
      "phone/restored": {
        "capture": ".kandev/proof/headers/phone/mobile-changes-panel--root-gap-restored.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Both trees reopen with the original actions.",
        "visual": "Dots and labels align with disclosure centers and names. Folders remain indented."
      }
    },
    "sha256": {
      ".kandev/proof/headers/unit.log": "af94f02881ba0bd5a767b8736bc433e90116b76bf371c5373e53986e38de0d1c",
      ".kandev/proof/headers/desktop.log": "a1d63b6bba2bf9a70e445f350c76b0d0ef14a1dd01b056d25f92f6706f5bbf7d",
      ".kandev/proof/headers/phone.log": "4fa1926ab5d01436bfe66764ed779bdc4d7846ce03a7fa4a0329515930877e86",
      ".kandev/proof/headers/desktop/changes-panel-multi-repo-indent--root-gap-mixed.png": "f25e1f317398d2350225c07da9df9893b262ad8314d92bc60cb299b359aab3b1",
      ".kandev/proof/headers/desktop/changes-panel-multi-repo-indent--root-gap-collapsed.png": "e9a16f8f81e51bf2b3e43bb2f52cbcd92a0c33e26c9a74b25a84d7b1f7d9e956",
      ".kandev/proof/headers/desktop/changes-panel-multi-repo-indent--root-gap-restored.png": "05f7f4a108de5b6dd44471485232a451469d5891603c2911f16dfa70e1cb6311",
      ".kandev/proof/headers/phone/mobile-changes-panel--root-gap-mixed.png": "f1cecc74f84148405ae53ed88672b07911a1cd06fbc0f4eb66de713500c77d68",
      ".kandev/proof/headers/phone/mobile-changes-panel--root-gap-collapsed.png": "9a2f5e0b175bae03c6246c89ea2f4b6bb12b4d305e5193347bfbc29bb5a79ff4",
      ".kandev/proof/headers/phone/mobile-changes-panel--root-gap-restored.png": "45c84f9aa8ec00f427219a60e700ebcc2a5c6f6ab0545c346815a3a01eb84c2d"
    },
    "verdict": "pass"
  },
  {
    "id": "links",
    "attempt": 1,
    "revision": "3907ce20af09d46d9e832c2dc33e0de746dc0772 + working tree",
    "digest": "eb5ba78ce628606061fe163bb787ea47348b9a9e65ec9365c04605c492fd0b5f",
    "observed": "All 16 targets appeared once. Keyboard and touch opened the expected inline and menu URLs with intercepted destinations. The desktop dock reduced and restored links at 194px and 450px. Single-link rendering was checked separately.",
    "evidence": [
      ".kandev/proof/headers/unit.log",
      ".kandev/proof/headers/desktop.log",
      ".kandev/proof/headers/phone.log"
    ],
    "review": {
      "desktop/inline": {
        "capture": ".kandev/proof/headers/desktop/changes-panel-multi-repo-indent--links-inline.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Direct links precede a counted menu.",
        "visual": "The long name truncates without clipping numbers."
      },
      "desktop/menu": {
        "capture": ".kandev/proof/headers/desktop/changes-panel-multi-repo-indent--links-menu.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The remaining targets have numbers and titles. The menu opens beside the count.",
        "visual": "Status icons and text align across the list."
      },
      "desktop/recovered": {
        "capture": ".kandev/proof/headers/desktop/changes-panel-multi-repo-indent--links-recovered.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Focus returns to the count without collapsing the tree.",
        "visual": "The focus outline stays within the panel."
      },
      "phone/inline": {
        "capture": ".kandev/proof/headers/phone/mobile-changes-panel--links-inline.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Direct links precede a counted menu.",
        "visual": "The long name truncates without clipping numbers."
      },
      "phone/menu": {
        "capture": ".kandev/proof/headers/phone/mobile-changes-panel--links-menu.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The remaining targets have numbers and titles. The phone uses a scrollable sheet.",
        "visual": "Status icons and text align across the list."
      },
      "phone/recovered": {
        "capture": ".kandev/proof/headers/phone/mobile-changes-panel--links-recovered.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Focus returns to the count without collapsing the tree.",
        "visual": "The focus outline stays within the panel."
      }
    },
    "sha256": {
      ".kandev/proof/headers/unit.log": "af94f02881ba0bd5a767b8736bc433e90116b76bf371c5373e53986e38de0d1c",
      ".kandev/proof/headers/desktop.log": "a1d63b6bba2bf9a70e445f350c76b0d0ef14a1dd01b056d25f92f6706f5bbf7d",
      ".kandev/proof/headers/phone.log": "4fa1926ab5d01436bfe66764ed779bdc4d7846ce03a7fa4a0329515930877e86",
      ".kandev/proof/headers/desktop/changes-panel-multi-repo-indent--links-inline.png": "8f20b3a433004899d163cbce1426e8ea01985e3c54b47ff641c722570a744491",
      ".kandev/proof/headers/desktop/changes-panel-multi-repo-indent--links-menu.png": "8a20c9162be3b8d9ab1ceaa6767fa6bce22bc162b6f599bfe26581a6655508cd",
      ".kandev/proof/headers/desktop/changes-panel-multi-repo-indent--links-recovered.png": "d60bb96b51ce24bcc8833e7491fb078efeed45a05c8f79dc9c008ed2e1fbc40b",
      ".kandev/proof/headers/phone/mobile-changes-panel--links-inline.png": "49c1f39c129e8d352291709e5f8fa2ab30bf6b18232195d3238ed74fc4f93cee",
      ".kandev/proof/headers/phone/mobile-changes-panel--links-menu.png": "34dd96e3058c90211360eb981a992ad2b2ac2156123333cc55fb257972e0a331",
      ".kandev/proof/headers/phone/mobile-changes-panel--links-recovered.png": "bdffef8c18b5129dde179cf09c450d34103355da78943691457dfe3a53bdd4cf"
    },
    "verdict": "pass"
  },
  {
    "id": "geometry",
    "attempt": 2,
    "revision": "b168d5f79b64fccd7948d7db308e8fa977aae11d",
    "digest": "7cc173663b722cb9fb8e81533a4519061b5ae4c7235bde284fd1bf0f7590b747",
    "resolution": "Preserved focus when an inline link moves into overflow and when the final overflow trigger is removed. Aligned the reserved-width note with ml-26 and documented the fitting count. Refreshed focused evidence on the fixup commit.",
    "evidence": [
      ".kandev/proof/headers/unit-fixup.log",
      ".kandev/proof/headers/desktop-fixup.log",
      ".kandev/proof/headers/phone-fixup.log"
    ],
    "sha256": {
      ".kandev/proof/headers/unit-fixup.log": "c9ac43bebf4f91b64a691d2b93800333ee28a7b5c58cae3cc6475f41a1f1494a",
      ".kandev/proof/headers/desktop-fixup.log": "d7eb23a9e05501a766dbb2e769933caed70992ffb1ecbb247592f607731b0611",
      ".kandev/proof/headers/phone-fixup.log": "2095ab15a55c318090f8832ff497650f171911245d669d41a41bfc38ba85b4a5",
      ".kandev/proof/headers/desktop/root-gap-mixed.png": "6feae40e32d8cc939a31992557b20a2e0658efd83ea21643c57136351eab2c6b",
      ".kandev/proof/headers/desktop/root-gap-collapsed.png": "96737225f6943d2579b4241a090bc7f69df0bb4cec1e6c01fc59ec272737b23b",
      ".kandev/proof/headers/desktop/root-gap-restored.png": "141148af3419cf1a236db5566c913dbf9b99b8d801be692d4fe59a28791530d8",
      ".kandev/proof/headers/desktop/links-inline.png": "8f20b3a433004899d163cbce1426e8ea01985e3c54b47ff641c722570a744491",
      ".kandev/proof/headers/desktop/links-menu.png": "a46470ed4104603d38a57e69c2d7223e9044fcda70ec74c77961f8518f9e16cc",
      ".kandev/proof/headers/desktop/links-recovered.png": "0c3cc8cfbe6afab72180d3082f79564a35de17a232edd1ce91a0fa0ca60303e9",
      ".kandev/proof/headers/phone/root-gap-mixed.png": "a539a217f3a2f636151ae69d6ff34286cd35cc9cf5b76d165a545240379a9b20",
      ".kandev/proof/headers/phone/root-gap-collapsed.png": "58fd8eb886fbc1e6be24f9ca9d2c26c09bc93a4ec547db75863edbfeb942a3d5",
      ".kandev/proof/headers/phone/root-gap-restored.png": "db6488acd5ea03e03a79669b1cc0bcbd0d92157c995bfc43d3ef66e031cc1d5f",
      ".kandev/proof/headers/phone/links-inline.png": "49c1f39c129e8d352291709e5f8fa2ab30bf6b18232195d3238ed74fc4f93cee",
      ".kandev/proof/headers/phone/links-menu.png": "34dd96e3058c90211360eb981a992ad2b2ac2156123333cc55fb257972e0a331",
      ".kandev/proof/headers/phone/links-recovered.png": "bdffef8c18b5129dde179cf09c450d34103355da78943691457dfe3a53bdd4cf"
    },
    "verdict": "pass",
    "observed": "The focused unit tests and both browser journeys passed on the fixup commit. Adjacent repository rows remain flush, section markers align with disclosure centers and text starts, and folder indentation remains intact.",
    "review": {
      "desktop/mixed": {
        "capture": ".kandev/proof/headers/desktop/root-gap-mixed.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "One root stays open while the other collapses.",
        "visual": "Repository labels and section content remain aligned."
      },
      "desktop/collapsed": {
        "capture": ".kandev/proof/headers/desktop/root-gap-collapsed.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Both PR links remain available.",
        "visual": "The two rows meet without a rule or spacer."
      },
      "desktop/restored": {
        "capture": ".kandev/proof/headers/desktop/root-gap-restored.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Both trees reopen with the original actions.",
        "visual": "Dots and labels align; folders retain their inset."
      },
      "phone/mixed": {
        "capture": ".kandev/proof/headers/phone/root-gap-mixed.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "One root stays open while the other collapses.",
        "visual": "Repository labels and section content remain aligned."
      },
      "phone/collapsed": {
        "capture": ".kandev/proof/headers/phone/root-gap-collapsed.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Both PR links remain available.",
        "visual": "The two rows meet without a rule or spacer."
      },
      "phone/restored": {
        "capture": ".kandev/proof/headers/phone/root-gap-restored.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Both trees reopen with the original actions.",
        "visual": "Dots and labels align; folders retain their inset."
      }
    }
  },
  {
    "id": "links",
    "attempt": 2,
    "revision": "b168d5f79b64fccd7948d7db308e8fa977aae11d",
    "digest": "7cc173663b722cb9fb8e81533a4519061b5ae4c7235bde284fd1bf0f7590b747",
    "resolution": "Preserved focus when an inline link moves into overflow and when the final overflow trigger is removed. Aligned the reserved-width note with ml-26 and documented the fitting count. Refreshed focused evidence on the fixup commit.",
    "evidence": [
      ".kandev/proof/headers/unit-fixup.log",
      ".kandev/proof/headers/desktop-fixup.log",
      ".kandev/proof/headers/phone-fixup.log"
    ],
    "sha256": {
      ".kandev/proof/headers/unit-fixup.log": "c9ac43bebf4f91b64a691d2b93800333ee28a7b5c58cae3cc6475f41a1f1494a",
      ".kandev/proof/headers/desktop-fixup.log": "d7eb23a9e05501a766dbb2e769933caed70992ffb1ecbb247592f607731b0611",
      ".kandev/proof/headers/phone-fixup.log": "2095ab15a55c318090f8832ff497650f171911245d669d41a41bfc38ba85b4a5",
      ".kandev/proof/headers/desktop/root-gap-mixed.png": "6feae40e32d8cc939a31992557b20a2e0658efd83ea21643c57136351eab2c6b",
      ".kandev/proof/headers/desktop/root-gap-collapsed.png": "96737225f6943d2579b4241a090bc7f69df0bb4cec1e6c01fc59ec272737b23b",
      ".kandev/proof/headers/desktop/root-gap-restored.png": "141148af3419cf1a236db5566c913dbf9b99b8d801be692d4fe59a28791530d8",
      ".kandev/proof/headers/desktop/links-inline.png": "8f20b3a433004899d163cbce1426e8ea01985e3c54b47ff641c722570a744491",
      ".kandev/proof/headers/desktop/links-menu.png": "a46470ed4104603d38a57e69c2d7223e9044fcda70ec74c77961f8518f9e16cc",
      ".kandev/proof/headers/desktop/links-recovered.png": "0c3cc8cfbe6afab72180d3082f79564a35de17a232edd1ce91a0fa0ca60303e9",
      ".kandev/proof/headers/phone/root-gap-mixed.png": "a539a217f3a2f636151ae69d6ff34286cd35cc9cf5b76d165a545240379a9b20",
      ".kandev/proof/headers/phone/root-gap-collapsed.png": "58fd8eb886fbc1e6be24f9ca9d2c26c09bc93a4ec547db75863edbfeb942a3d5",
      ".kandev/proof/headers/phone/root-gap-restored.png": "db6488acd5ea03e03a79669b1cc0bcbd0d92157c995bfc43d3ef66e031cc1d5f",
      ".kandev/proof/headers/phone/links-inline.png": "49c1f39c129e8d352291709e5f8fa2ab30bf6b18232195d3238ed74fc4f93cee",
      ".kandev/proof/headers/phone/links-menu.png": "34dd96e3058c90211360eb981a992ad2b2ac2156123333cc55fb257972e0a331",
      ".kandev/proof/headers/phone/links-recovered.png": "bdffef8c18b5129dde179cf09c450d34103355da78943691457dfe3a53bdd4cf"
    },
    "verdict": "pass",
    "observed": "All 16 targets appeared once. Desktop keyboard resizing moved focus from a removed inline link to the root toggle, and deleting the remaining hidden PRs returned focus from +N to the root toggle. The desktop and phone journeys passed with all URLs reachable and accurate overflow counts.",
    "review": {
      "desktop/inline": {
        "capture": ".kandev/proof/headers/desktop/links-inline.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Direct links precede a counted menu.",
        "visual": "The long name truncates without clipping numbers."
      },
      "desktop/menu": {
        "capture": ".kandev/proof/headers/desktop/links-menu.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The remaining targets have numbers and titles.",
        "visual": "Status icons and text align across the list."
      },
      "desktop/recovered": {
        "capture": ".kandev/proof/headers/desktop/links-recovered.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Focus remains in the repository header after resize.",
        "visual": "The focus outline stays within the panel."
      },
      "phone/inline": {
        "capture": ".kandev/proof/headers/phone/links-inline.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Direct links precede a counted menu.",
        "visual": "The long name truncates without clipping numbers."
      },
      "phone/menu": {
        "capture": ".kandev/proof/headers/phone/links-menu.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The remaining targets have numbers and titles.",
        "visual": "The phone uses a scrollable sheet."
      },
      "phone/recovered": {
        "capture": ".kandev/proof/headers/phone/links-recovered.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Focus remains available after overflow interaction.",
        "visual": "Status icons and text align across the list."
      }
    }
  }
]
```
