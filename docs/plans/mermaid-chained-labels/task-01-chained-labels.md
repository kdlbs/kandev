---
id: "01-chained-labels"
specification_version: 1
title: "Preserve chained Mermaid labels"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: plan.md
requirements:
  - REQ-UI-MERMAID-RENDERING-001
system_design:
  - ../../specs/ui/system-design/mermaid-edge-labels.md
acceptance_criteria:
  - AC-UI-MERMAID-RENDERING-001.2
  - AC-UI-MERMAID-RENDERING-001.5
---

# Task 01. Preserve chained Mermaid labels

## Summary and acceptance

1. In the existing sanitizer suite add `preserves chained edge labels after a quoted label`.
   Use `flowchart LR` followed by `A -->|"calls"| B -->|"runs"| C`.
   Repeat with unquoted `runs`. Assert both inputs parse via `validateMermaidSource`,
   normalization is byte-identical and the results parse. Run the focused suite
   first and confirm the extra quotes around ` B -->` cause failure.
2. In the edge pass of `sanitizeMermaidCode`, match a complete quoted label
   first within the same pipe pair. Return the match if the unquoted capture
   is absent or the offset is inside quoted text. Keep the special-character
   rule for unquoted text. Check that `|"calls|more"|` followed by `|a/b|`
   changes only the latter to `|"a/b"|`, parses and stays stable on a second pass.
3. Reuse the chat seed and desktop plan creation patterns for UI-01.
   Inspect rendered SVG nodes and edge text in each surface. Keep existing
   fit and recovery assertions. Exclude renderer, layout and persistence edits.

## ASCII UI preview

### UI-01. Rendered chat message or task plan

```text
Before   Failed to render diagram
After    [A] --calls--> [B] --runs--> [C]
```

For AC-UI-MERMAID-RENDERING-001.2 and AC-UI-MERMAID-RENDERING-001.5,
verify both labels and the three connected nodes in the existing diagram frame.
Spacing is illustrative. Phone chat keeps its existing fit and internal scrolling.
No toolbar or navigation changes.

See the [full preview](plan.md#ascii-ui-preview).

## Files likely touched and inputs

- `apps/web/components/shared/mermaid-utils.ts`
- `apps/web/components/shared/mermaid-utils.test.ts`
- `apps/web/e2e/tests/chat/mermaid-fit.spec.ts`
- `apps/web/e2e/tests/chat/mobile-mermaid-fit.spec.ts`

Read [the design](../../specs/ui/system-design/mermaid-edge-labels.md) and
`apps/web/e2e/tests/chat/mermaid-fit-helpers.ts` for existing seed helpers.

## Scenarios

```json
{"version":1,"inputs":["apps/web/components/shared/mermaid-utils.ts","apps/web/components/shared/mermaid-utils.test.ts","apps/web/e2e/tests/chat/mermaid-fit.spec.ts","apps/web/e2e/tests/chat/mobile-mermaid-fit.spec.ts","apps/web/e2e/tests/chat/mermaid-fit-helpers.ts"],"scenarios":[{"id":"chain","ac":["AC-UI-MERMAID-RENDERING-001.2","AC-UI-MERMAID-RENDERING-001.5"],"owner":"01-chained-labels","setup":"Seed the quoted chain in chat and desktop plan","action":"Open rendered chat on both devices and the desktop plan","expected":"SVG contains A, B, C and calls and runs on the respective edges","check":"managed Playwright chromium and mobile-chrome","surfaces":["desktop","phone"]}]}
```

## Verification

Run from the repository root. Install dependencies in a fresh worktree.
Repeat the Vitest command after the correction before running Playwright.

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm exec vitest run components/shared/mermaid-utils.test.ts)
(cd apps/web && pnpm e2e:run --host --shards 1 --project chromium e2e/tests/chat/mermaid-fit.spec.ts)
(cd apps/web && pnpm e2e:run --host --shards 1 --project mobile-chrome e2e/tests/chat/mobile-mermaid-fit.spec.ts)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Dependencies and parallelism

None. Sequential.

## Risks

Retain line boundaries and the existing quoted-range guard. Run all utility
cases to catch changes to ER cardinality and slash quoting.

## Results

```json
[{"id":"chain","attempt":1,"revision":"3b084ac9c7ee-dirty","digest":"51ec8a0d113e3a3eb7a1a5e9bacefb4cb547d83befa70b65c9d66346eda701bd","observed":"Chat and desktop plan render three connected nodes A, B and C with calls and runs on the respective edges; mobile chat keeps the existing frame, fit and internal scrolling. Quoted labels ending in a literal backslash stay unchanged, a later slash label is still quoted, and Mermaid accepts the normalized output. Stored message and plan content remain unchanged.","evidence":["~/.cache/kdev-control/runs/mermaid-chained-labels/verification.md","~/.cache/kdev-control/runs/mermaid-chained-labels/desktop-chat.png"],"sha256":{"~/.cache/kdev-control/runs/mermaid-chained-labels/verification.md":"0b23df13d307d2181261aa558e8da871d5eb1734874dc58d83dab0833adbecd1","~/.cache/kdev-control/runs/mermaid-chained-labels/desktop-chat.png":"57d2aed14aafbd49c34579818c921c38a3eee558aaf5ba4a5bf993e5e85c4101","~/.cache/kdev-control/runs/mermaid-chained-labels/desktop-plan.png":"6eb92bd235235c63e7d4f10c7d22c183ccdf0057903a06cd75c007d6aaaf4250","~/.cache/kdev-control/runs/mermaid-chained-labels/mobile-chat.png":"38271b5758171b0fcb567548767012d6778a08f890817a402f8c69ab67c32c83"},"verdict":"pass","review":{"desktop":{"capture":"~/.cache/kdev-control/runs/mermaid-chained-labels/desktop-plan.png","simplicity_verdict":"pass","simplicity":"The diagram keeps its existing frame and controls with no new steps.","visual_verdict":"pass","visual":"The plan panel shows nodes A, B and C with calls and runs on their edges. The chat diagram keeps the same presentation without clipping or overlap."},"phone":{"capture":"~/.cache/kdev-control/runs/mermaid-chained-labels/mobile-chat.png","simplicity_verdict":"pass","simplicity":"The phone chat keeps its existing diagram frame and internal scrolling with no new steps.","visual_verdict":"pass","visual":"Nodes A, B and C and both edge labels are visible without overlap or clipping inside the phone diagram frame."}}},{"id":"chain","attempt":2,"revision":"047c020efb89-dirty","digest":"98fc6dff016a3a1bbbd22c26ae56d5bb08ae5e9a4752d6c67da97da53b37c20d","observed":"Chat and desktop plan render three connected nodes A, B and C with calls and runs on the respective edges; mobile chat keeps the existing frame, fit and internal scrolling. Quoted labels ending in a literal backslash stay unchanged, a later slash label is still quoted, and Mermaid accepts the normalized output. Stored message and plan content remain unchanged.","evidence":["~/.cache/kdev-control/runs/mermaid-chained-labels/fixup.md","~/.cache/kdev-control/runs/mermaid-chained-labels/desktop-chat.png"],"sha256":{"~/.cache/kdev-control/runs/mermaid-chained-labels/desktop-chat.png":"57d2aed14aafbd49c34579818c921c38a3eee558aaf5ba4a5bf993e5e85c4101","~/.cache/kdev-control/runs/mermaid-chained-labels/desktop-plan.png":"6eb92bd235235c63e7d4f10c7d22c183ccdf0057903a06cd75c007d6aaaf4250","~/.cache/kdev-control/runs/mermaid-chained-labels/mobile-chat.png":"38271b5758171b0fcb567548767012d6778a08f890817a402f8c69ab67c32c83","~/.cache/kdev-control/runs/mermaid-chained-labels/fixup.md":"14fd3ab7e4e8de390bff5ba8d42da4f066a97d02fd160dcb064f1d91887efdeb"},"verdict":"pass","review":{"desktop":{"capture":"~/.cache/kdev-control/runs/mermaid-chained-labels/desktop-plan.png","simplicity_verdict":"pass","simplicity":"The diagram keeps its existing frame and controls with no new steps.","visual_verdict":"pass","visual":"The plan panel shows nodes A, B and C with calls and runs on their edges. The chat diagram keeps the same presentation without clipping or overlap."},"phone":{"capture":"~/.cache/kdev-control/runs/mermaid-chained-labels/mobile-chat.png","simplicity_verdict":"pass","simplicity":"The phone chat keeps its existing diagram frame and internal scrolling with no new steps.","visual_verdict":"pass","visual":"Nodes A, B and C and both edge labels are visible without overlap or clipping inside the phone diagram frame."}},"resolution":"Separated metadata from diagram labels and verified uniqueness in both browser projects."}]
```
