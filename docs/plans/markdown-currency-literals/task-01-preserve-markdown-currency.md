---
id: "01-preserve-markdown-currency"
specification_version: 1
title: "Preserve formatted Markdown currency"
status: "done"
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-UI-MARKDOWN-MATH-001
  - REQ-UI-MARKDOWN-MATH-002
acceptance_criteria:
  - AC-UI-MARKDOWN-MATH-001.1
  - AC-UI-MARKDOWN-MATH-001.2
  - AC-UI-MARKDOWN-MATH-001.3
  - AC-UI-MARKDOWN-MATH-001.6
  - AC-UI-MARKDOWN-MATH-002.1
  - AC-UI-MARKDOWN-MATH-002.2
  - AC-UI-MARKDOWN-MATH-002.3
  - AC-UI-MARKDOWN-MATH-002.4
  - AC-UI-MARKDOWN-MATH-002.5
  - AC-UI-MARKDOWN-MATH-002.6
system_design:
  - ../../specs/ui/system-design/markdown-math.md
---

# Task 01: Preserve Formatted Markdown Currency

## Summary

Keep literal dollar amounts readable in shared Markdown by validating
single-dollar pairs before the parser accepts them. Preserve the upstream
math syntax and make task-mention protection use the configured renderer
semantics.

## In scope

- Install and guard `remark-math` through `remarkMathCompat`. Use the same
  configured plugin in both callers. Move the inline whitespace check into
  the guard and retain the standalone double-dollar display transform.
- Add the failing rendered regression first. Extend existing tokenizer,
  task-mention, shared renderer, and browser coverage where needed.
- Update the existing [Markdown math reference](../../public/sessions-and-review.md#render-math-in-markdown)
  with the formatted currency example and keep the escape syntax guidance.

## Out of scope

- Message storage and API changes, agent instructions, and sanitizer policy changes.
- New parsing dependencies or layout and interaction changes.

## Acceptance

- The reported paragraph renders two exact `<strong>` prices and ordinary
  intervening prose on desktop and phone. A valid inline formula appended to
  that paragraph renders as the only formula in it.
- Existing whitespace, escapes, code, display math, sanitizer, source mapping,
  and motion checks pass. The task-mention parser protects genuine math and
  allows mention substitution between formatted prices.

## ASCII UI preview

### UI-01: Currency prose in completed assistant chat

```text
That leaves [$123.45: bold], or about [$67/day: bold].
```

See the [before/after preview](plan.md#ui-01-currency-prose-in-completed-assistant-chat).
Same paragraph structure on both viewports. Phone wrapping uses the existing
chat content width. Brackets annotate the sketch for `AC-UI-MARKDOWN-MATH-002.6`.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/pnpm-lock.yaml",
    "apps/web/package.json",
    "apps/web/lib/markdown/remark-math-compat.ts",
    "apps/web/lib/markdown/remark-math-compat-tokenizer.ts",
    "apps/web/lib/markdown/remark-math-compat-link-probe.ts",
    "apps/web/lib/markdown/remark-math-compat-prose-context.ts",
    "apps/web/lib/markdown/remark-math-compat.test.ts",
    "apps/web/lib/markdown/remark-math-compat-currency-boundary-cases.ts",
    "apps/web/lib/markdown/remark-math-compat-currency-prose-link-cases.ts",
    "apps/web/lib/tasks/task-mention-markdown.ts",
    "apps/web/lib/tasks/task-mention-markdown.test.ts",
    "apps/web/components/shared/markdown-components.tsx",
    "apps/web/components/shared/markdown-components.test.tsx",
    "apps/web/components/shared/memoized-markdown.tsx",
    "apps/web/components/shared/markdown-math-renderers.test.tsx",
    "apps/web/components/shared/markdown-math-renderers-prose-boundary.test.tsx",
    "apps/web/components/task/markdown-preview-content.tsx",
    "apps/web/components/task/markdown-preview-content.math.test.tsx",
    "apps/web/e2e/tests/chat/markdown-math.spec.ts",
    "apps/web/e2e/tests/chat/mobile-markdown-math.spec.ts",
    "docs/public/sessions-and-review.md"
  ],
  "scenarios": [
    {
      "id": "formatted-currency",
      "owner": "01-preserve-markdown-currency",
      "ac": [
        "AC-UI-MARKDOWN-MATH-001.1",
        "AC-UI-MARKDOWN-MATH-001.3",
        "AC-UI-MARKDOWN-MATH-001.6",
        "AC-UI-MARKDOWN-MATH-002.4",
        "AC-UI-MARKDOWN-MATH-002.6"
      ],
      "setup": "Use the reported bold prices followed by an inline equation in one assistant paragraph. Include invalid TeX followed by prose and later valid math in both chat fixtures; use the same currency paragraph in the existing sanitized file preview fixture. The same reply contains an immediate link with a dollar destination, a code span in an immediate link label, and a sized bracket formula after a currency connector. Add immediate links with escaped destination parentheses and a `]` inside a code span in the label; also render half-open intervals `$2[0,1)$` and `$2\\left[0,1\\right)$` after the price connector. Also render `Cost: ($100 and $200, and $2 [f](0,1]$).` and `Cost: $100 and $200[read `export V=]$HOME`](/pricing).` as independent assistant paragraphs.",
      "action": "Render the raw currency paragraph, then continue through invalid TeX and later valid math. Open the saved reply on desktop and phone and the preview on desktop.",
      "expected": "Both exact currency amounts are bold, intervening prose is ordinary text, and the intended equation alone is math in that paragraph. Invalid TeX does not hide surrounding prose or later formulas. The preview retains existing safety behavior. The links remain usable, the embedded code remains code, and the sized formula renders in full beside literal prices. Both half-open interval expressions remain a single formula. The escaped destination resolves with its literal close parenthesis, and the code label retains `export V=]$HOME` as code without producing math. The outside closing parenthesis remains prose after the formula, and the directly attached link keeps its `/pricing` destination and inline-code label without creating math.",
      "check": "Run the named Vitest renderer regression, the existing motion and sanitizer cases, and the extended Chromium and mobile-chrome specs. Inspect the completed reply and preview captures. Inspect the exact link destinations, code node, and sized formula in desktop chat and Pixel 5 chat captures. Run the exact escaped-link and code-label cases and the two half-open interval cases in parser, ReactMarkdown, desktop, and Pixel 5 coverage. Assert the outer-parenthesized formula and directly attached code link in the desktop Chromium and Pixel 5 chat cases.",
      "surfaces": ["desktop/chat", "phone/chat", "desktop/file-preview"]
    },
    {
      "id": "math-syntax-compatibility",
      "owner": "01-preserve-markdown-currency",
      "ac": [
        "AC-UI-MARKDOWN-MATH-001.1",
        "AC-UI-MARKDOWN-MATH-001.2",
        "AC-UI-MARKDOWN-MATH-002.1",
        "AC-UI-MARKDOWN-MATH-002.2",
        "AC-UI-MARKDOWN-MATH-002.3"
      ],
      "setup": "Use numeric and ordinary TeX, a compact currency range, escaped dollar text, code spans and fences, whitespace-adjacent pairs, and the existing display formulas. Parse each reviewer boundary as its own paragraph: plain currency before ($x^2$), formatted currency before ($x^2$), inline code `$HOME` after currency, and link `[$item](/manual)` after currency. Also cover whitespace-prefixed and signed prices, a padded dollar pair, `$2x$` immediately after a formatted price, three formatted prices before parenthesized math, plain or whitespace-prefixed currency before `*$x^2$*`, `_$x^2$_`, and `“$x^2$”`, plus GFM `~~$x^2$~~` and `~$x^2$~`. Include a bare GFM URL containing `$item` before a later formula. Include `$2[x+1]$`, `$2\\%$`, `$2\\{x\\}$`, and `$2~x$` after prices, including after `and` and `or` price connectors and after the formatted `and` example; retain the ordinary-prose `about` and `tends to` controls. Include the single-line `e2e:message` task description with escaped backslashes and literal `\\n` line breaks. Include `$2x$` followed by LF, CRLF, and tab boundaries in one paragraph; keep `$100$`, `$x$2`, the original currency source range, and both shared-plugin consumers covered. Include the exact single-line parser source `Cost: $100 and $200\\\\nCost: $100 and $200. Read `export V=$HOME` before proceeding.`; its separator is two literal characters. Run that parse-and-transform input in a child process with a timeout. Also protect a simple-title task mention inside `$2[x + @Review estimate]$` after currency and after the `and` connector. Also parse these separate paragraphs: `Cost: $100 and $200 [pricing guide](/docs/$item).`, `Cost: $100 and $200 [read `export V=$HOME`](/pricing).`, and `Cost: $100 and $200, and $2\\left[x+1\\right]$ is the multiplier.` Assert literal prices, complete link labels and destinations, inline code, and the complete sized TeX source. Include the same sized formula with `@Review estimate` inside for the task-mention consumer. Also parse `Cost: $100 and $200, and $2[0,1)$ is a scaled interval.` and the sized `\\left[0,1\\right)` variant. Parse immediate links with an escaped `\\)` destination and with `]$HOME` inside an inline-code label. Add spaced integer and decimal numeric brackets after currency, plus decimal-price links with an escaped destination parenthesis and `]$HOME` inside an inline-code label. Also parse separate paragraphs `$2 [f](x)$` and `$2 [0,1](x)$` after currency, a hyphenated link label with an escaped destination parenthesis and `$item`, and a reference link whose label contains `$`. Add decimal-price links with an angle destination containing `)` and `$item`, and a quoted title containing `)` and `$item`; verify their complete destinations and labels. Also parse `$2 [f](0,1]$` as a complete formula despite its unmatched parenthesis, and protect `@Review estimate` inside `$2 [f](0, @Review estimate]$` in the shared task-mention consumer. Include exact separate paragraphs `Cost: ($100 and $200, and $2 [f](0,1]$).` and `Cost: $100 and $200[read `export V=]$HOME`](/pricing).`; compare the boundary with the prose parenthesis retained and the code label attached directly to the second price. Include the same outer-parenthesized TeX with `@Review estimate` inside its source range. Also render these independent paragraphs: `Compare the plans ($100 and $200[pricing](/reports/[latest]$)).`, `Compare the plans ($100 and $200 [pricing](/reports/[latest]$)).`, and `Cost: \\($100 and $200, and $2 [f](0,1]$ ).`. Also parse `Compare the plans ($100 and $200 [pricing](/reports/[latest]$) for details).` and `Compare the plans ($100 and $200 [pricing](/reports/[latest]$) ).` so the complete link remains intact before the separate prose close. Count a `&#40;` opener around the same unmatched-factor formula. Keep code-span and link-destination parentheses out of the prose-group context. Also parse separate paragraphs with a bracketed-dollar link followed by an escaped prose close, literal `R&D` before the prose close, `R&D ` as a passing control, and `&#41;` as a decoded closer. Also parse `Cost: ($100 and $200, and $2 [f](0,1]$ ). Compare $[0,1)$ for details.` and a balanced `$f(1)$` control after the same currency formula.  Also parse both prose groups with a bracketed-dollar destination and later currency: `Compare the plans ($100 and $200 [pricing](/reports/[latest]$), or $300). Add $400 if needed.` and the same paragraph with `$ 300`. The complete link must survive when the later native math pair is rejected by the shared boundary rule. Retain the real `$[0,1)$` lookahead control. Also parse both prose groups with a bracketed-dollar destination and later currency: `Compare the plans ($100 and $200 [pricing](/reports/[latest]$), or $300). Add $400 if needed.` and the same paragraph with `$ 300`. The complete link must survive when the later native math pair is rejected by the shared boundary rule. Retain the genuine `$[0,1)$` lookahead control.",
      "action": "Parse fixtures with the configured shared plugin and run the existing shared Markdown tests.",
      "expected": "Valid math retains its node type and source slice after plain or formatted currency, including `$2x$`, `$2[x+1]$` after `and` and `or` connectors, `$2\\%$`, `$2\\{x\\}$`, and `$2~x$` at an ambiguous boundary. The exact numeric bracket formula remains math after a price comparison or a formatted price followed by `and`. A rejected currency boundary cannot reopen as math or consume a later formula, code span, link, bare GFM URL, or single- or double-tilde strikethrough opener. A failed construct probe advances the tokenizer once, so the single-line escaped task description terminates. Negative micromark line-ending and tab sentinels use whitespace flanking semantics and never reach `String.fromCodePoint`; LF, CRLF, and tab inputs render without exceptions. Currency, code, escapes, whitespace-adjacent single-dollar pairs, `$100$`, and `$x$2` retain their existing meaning and source positions. The literal backslash-n source parses and transforms before the bounded child timeout; the code span remains active. The simple-title task mention stays inside the numeric TeX range and is not substituted, including after a price connector. Immediate links after currency preserve their Markdown destinations and code labels without producing math. Sized `\\left[...\\right]` TeX remains one complete formula, and a task mention inside it remains protected. Half-open intervals with plain and sized TeX delimiters remain math despite the unmatched square bracket. Immediate links with escaped destination parentheses and bracket punctuation in code labels retain complete destinations, labels, and inline code, with no false math. `$2 [x+1]$` and `$2.5 [x+1]$` remain math under the same rule, and the decimal point alone does not choose Markdown syntax. Decimal-price links retain their complete destination, label, and code span. Spaced `$2 [f](x)$` and `$2 [0,1](x)$` remain math; the hyphenated escaped-destination link and `$`-bearing reference label remain complete links without false math. The outer prose `)` stays outside `$2 [f](0,1]$` even though it could close a Markdown link-like group, and the link without whitespace remains a complete `/pricing` link with inline code `export V=]$HOME` and no math. A complete `/reports/[latest]$` destination remains in its link, whether or not a space separates `$200` from the label, and the link close remains separate from the outer prose close. The escaped literal `\\(` and a decoded `&#40;` open prose grouping. `$2 [f](0,1]$` remains one formula with its trailing prose `)` outside the formula even though the TeX factor has an unmatched parenthesis. Parentheses inside code spans and link destinations do not affect prose grouping. Parser-confirmed character escapes and references contribute their decoded parenthesis to prose grouping; an invalid reference such as `&D` resumes at the current character so its following `)` is counted. A later valid inline formula is skipped as a complete native math range during the link-boundary scan, so its internal `)` cannot close an earlier prose group or create a false link. Both later-price paragraphs keep every amount as literal currency, retain the complete `/reports/%5Blatest%5D$` link, and produce no false math. A prospective math range rejected by the shared eligibility guard is scanned as prose so the outer `)` closes the group; genuine interval math remains a complete skipped range.",
      "check": "Assert real parsed nodes and source slices in remark-math-compat.test.ts and ReactMarkdown output in markdown-math-renderers-prose-boundary.test.tsx for both connector examples and the formatted-price conjunction. Run the exact one-line messageScript task-description probe with a timeout to verify it terminates. Reuse task-mention coverage for both shared consumers. Include a child-process timeout regression for the exact parser-only source and exact `Review estimate` task-mention assertions after ordinary prose and the `and` connector. Assert exact source slices and node shapes for the two immediate links, the nested code span, and sized TeX in both consumers. Assert exact math source for both interval variants and exact link/code nodes for escaped destinations and code labels in the configured parser and shared ReactMarkdown renderer. Assert both spaced numeric formulas, link-like TeX factors, the hyphenated escaped-destination link, the dollar-bearing reference link, decimal-price link/code cases, and exact angle-destination and quoted-title links in parser and ReactMarkdown tests. Assert `$2 [f](0,1]$` remains one formula and the exact `@Review estimate` source remains protected inside that range; exercise the rendered cases in desktop Chromium and Pixel 5 chat. Assert both exact outputs and source offsets in parser and ReactMarkdown tests, protect the task mention inside the outer-parenthesized formula, and render both exact cases in desktop Chromium and Pixel 5 chat. Assert the exact complete link destination and no formula for both parenthesized links, including when words or whitespace separate the link close from the prose close; assert the formula source slice and outside prose close for the escaped-opener case, plus the code/destination parenthesis control, in the configured parser and ReactMarkdown renderer. Exercise the exact chat paragraphs in desktop Chromium and Pixel 5 chat. Assert the exact link destination and visible trailing text for escaped, ampersand, spaced, and decoded-reference closes. Assert two separate math source slices for the unmatched-factor formula followed by `$[0,1)$`, no link, and a passing balanced `$f(1)$` control in the parser, renderer, desktop Chromium, and Pixel 5 chat cases. Add parser and ReactMarkdown assertions for both later-price paragraphs, the exact link destination, and zero math nodes; retain the genuine interval control. Exercise both exact paragraphs in desktop Chromium and Pixel 5 chat and assert the links remain and no KaTeX is emitted.",
      "surfaces": []
    },
    {
      "id": "source-range-compatibility",
      "owner": "01-preserve-markdown-currency",
      "ac": [
        "AC-UI-MARKDOWN-MATH-001.1",
        "AC-UI-MARKDOWN-MATH-002.1",
        "AC-UI-MARKDOWN-MATH-002.2",
        "AC-UI-MARKDOWN-MATH-002.3",
        "AC-UI-MARKDOWN-MATH-002.5",
        "AC-UI-MARKDOWN-MATH-002.6"
      ],
      "setup": "Put a resolvable task mention between two prices and the same mention inside genuine math after conventional, whitespace-prefixed, sign-prefixed, three-price, and connector-led ranges. Include `$2[x + @Review estimate]$` after the `and` connector. Use the existing display formula line and chat motion fixtures. Include `Cost: $100 and $200, and $2\\left[x + @Review estimate\\right]$ is the multiplier.` and assert that no task token appears inside its formula source. Include `Cost: $100 and $200, and $2[0, @Review estimate)$ is a scaled interval.` and the sized `\\left[0, @Review estimate\\right)` variant. Also protect `@Review estimate` inside `$2 [x + @Review estimate]$`, `$2.5 [x + @Review estimate]$`, and `$2 [f](x) + @Review estimate$` after the price connector. Also put a resolved `@Review estimate` inside `Cost: ($100 and $200, and $2 [f](0, @Review estimate]$).`. Also protect resolved `@Review estimate` inside `Cost: \\($100 and $200, and $2 [f](0, @Review estimate]$ ).` and `Cost: &#40;$100 and $200, and $2 [f](0, @Review estimate]$ ).`. Also protect a resolved `@Review estimate` inside `Cost: ($100 and $200, and $2 [f](0,1]$ ). Compare $[0, @Review estimate)$ for details.`.",
      "action": "Prepare task mentions, map a preview selection to source lines, and render the incoming formula with text animation enabled.",
      "expected": "Only the prose mention is substituted. Formula source line anchors and surrounding-text animation retain their original boundaries. A resolved task mention inside either half-open interval remains part of the formula source and is not substituted. Both integer and decimal spaced bracket formulas retain the original task mention inside their source ranges, including after a parenthesized TeX factor. A closing prose parenthesis after the formula does not end its shared math source range; the resolved task mention remains within that formula and is not substituted. Escaped and decoded character-reference prose openers are counted while the task mention remains within the exact math source range and is not substituted. The complete later interval formula remains in its source range, and its resolved task mention is not substituted even though the interval contains a closing parenthesis.",
      "check": "Run task-mention-markdown.test.ts, markdown-preview-content.math.test.tsx, and the existing chat motion case in markdown-math-renderers.test.tsx. Assert zero task-reference tokens and unchanged source for both interval variants using the shared task-mention parser. Assert both spaced integer and decimal task-mention cases remain unsubstituted, including the parenthesized-factor case. Add the exact `$2 [f](x) + @Review estimate$` case to prove the mention remains inside the formula range. Assert zero task-reference tokens and unchanged formula source for the outer-parenthesized unmatched-factor case. Assert zero task-reference tokens and unchanged source for the mention inside the escaped-opener and decoded-character-reference formulas in the shared task-mention parser. Assert unchanged source and zero task-reference tokens for the later half-open interval formula after the unmatched-factor formula.",
      "surfaces": []
    }
  ]
}
```

## Verification

From the repository root, install workspace dependencies with
`(cd apps && pnpm install --frozen-lockfile)` if the worktree is fresh.
Add the regression in `markdown-math-renderers.test.tsx` and run the first
command before altering the parser. The failure should show a KaTeX element
in the currency paragraph and missing `<strong>` amounts. Run all commands
again after the fix.

```bash
(cd apps/web && pnpm exec vitest run components/shared/markdown-math-renderers.test.tsx -t 'renders bold currency followed by inline math')
(cd apps/web && pnpm exec vitest run lib/markdown/remark-math-compat.test.ts lib/markdown/remark-math-compat-currency-boundary-cases.ts lib/tasks/task-mention-markdown.test.ts components/shared/markdown-components.test.tsx components/shared/markdown-math-renderers.test.tsx components/shared/markdown-math-renderers-prose-boundary.test.tsx components/task/markdown-preview-content.math.test.tsx)
(cd apps/web && pnpm run typecheck)
(cd apps/web && pnpm exec oxlint -c oxlint.config.mjs --deny-warnings lib/markdown/remark-math-compat.ts lib/markdown/remark-math-compat-tokenizer.ts lib/markdown/remark-math-compat-link-probe.ts lib/markdown/remark-math-compat-prose-context.ts lib/markdown/remark-math-compat.test.ts lib/markdown/remark-math-compat-currency-boundary-cases.ts lib/markdown/remark-math-compat-currency-prose-link-cases.ts lib/tasks/task-mention-markdown.ts lib/tasks/task-mention-markdown.test.ts components/shared/markdown-components.tsx components/shared/markdown-math-renderers.test.tsx components/shared/markdown-math-renderers-prose-boundary.test.tsx e2e/tests/chat/markdown-math.spec.ts e2e/tests/chat/mobile-markdown-math.spec.ts)
(cd apps/web && pnpm run lint)
(cd apps/web && pnpm exec prettier --check lib/markdown/remark-math-compat.ts lib/markdown/remark-math-compat-tokenizer.ts lib/markdown/remark-math-compat-link-probe.ts lib/markdown/remark-math-compat-prose-context.ts lib/markdown/remark-math-compat.test.ts lib/markdown/remark-math-compat-currency-boundary-cases.ts lib/markdown/remark-math-compat-currency-prose-link-cases.ts lib/tasks/task-mention-markdown.ts lib/tasks/task-mention-markdown.test.ts components/shared/markdown-components.tsx components/shared/markdown-math-renderers.test.tsx components/shared/markdown-math-renderers-prose-boundary.test.tsx e2e/tests/chat/markdown-math.spec.ts e2e/tests/chat/mobile-markdown-math.spec.ts)
CAPTURE_PR_ASSETS=1 scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run --project chromium e2e/tests/chat/markdown-math.spec.ts -- --retries=0
CAPTURE_PR_ASSETS=1 scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run --no-build --project chromium e2e/tests/chat/markdown-math.spec.ts -- --retries=0
CAPTURE_PR_ASSETS=1 scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run --no-build --project mobile-chrome e2e/tests/chat/mobile-markdown-math.spec.ts -- --retries=0
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
node --test scripts/validate-public-docs.test.mjs
node scripts/validate-public-docs.mjs
git diff --check
python3 scripts/plan.py validate docs/plans/markdown-currency-literals
python3 scripts/plan.py handoff docs/plans/markdown-currency-literals --phase implement --base 7e9761fcedf91cc8d2e5dfa4e009829efc49150f --json
```

The fourth independent Review recheck also requires the exact GFM
strikethrough-after-currency case and rendered LF, CRLF, and tab cases. Keep
these in the parser and shared chat renderer suites so the negative tokenizer
sentinels and the later formula boundary are exercised directly.

The highest-risk case is currency and a real formula sharing one paragraph.
Use the existing mock-agent script and wait for the full reply before opening
the chat. Within the assistant paragraph, assert exact bold text, visible
prose, and one math node containing the appended equation. Extend the existing
file-preview fixture with the same paragraph. After the managed browser runs,
inspect and record the desktop and phone chat and desktop preview captures.
Check readability and wrapping in the current scroll owner and record the
separate simplicity and visual observations required by the
[UI review](../../../.agents/skills/qa/references/ui-review.md).

## Review correction

The source is the blocking Review finding on dirty candidate
`7e9761fcedf91cc8d2e5dfa4e009829efc49150f`, returned to the existing
implementer for correction. It identified four separate-paragraph cases where
a rejected currency pair's second dollar reopened math and consumed the later
formula, inline code, or link. The fix records that source offset as ineligible
for math reopening during the same parse. No acceptance criterion is replaced;
the correction satisfies `AC-UI-MARKDOWN-MATH-001.1`,
`AC-UI-MARKDOWN-MATH-002.1`, `.2`, `.3`, and `.6`.

Repeat the five-file focused Vitest suite, web typecheck and targeted Oxlint,
desktop Chromium and mobile-chrome Markdown math specs, specification
validation and lint, public-doc tests and validation, and `git diff --check`.
The attempt 2 Results entry links the test-first failure, current logs,
inspected captures and hashes. Independent Review remains open.

## Follow-up Review correction

The second independent recheck source is
`review-nwnodooa/provisional-edge-probe.jsonl`, against the same dirty base
revision. It showed that the previous digit-pair state missed `$ 100 and
$200` and `$-10.00 and $200`, so each still reopened a later `($x^2$)` as
false math. The adjacent cases found a whitespace-padded dollar pair before
a formula, a valid `$2x$` formula immediately after a formatted price, and an
odd count of formatted prices before formula. These cases are separate
paragraphs in both the parser and shared-renderer tests, and the task-mention
consumer also exercises the currency boundaries.

The tokenizer retains rejected closing offsets for the current parse and
checks a retry at each such offset before accepting a candidate that reaches
Markdown syntax. The check must keep legitimate `$2x$` math at that offset.
This correction comes from the independent Review finding and replaces no
acceptance criteria. Repeat the focused consumer suite, typecheck, targeted
Oxlint, desktop and phone E2E, package validation, spec validation and lint,
public-doc validation, and diff check. Attempt 3 records the red reproduction,
green logs, captures, hashes, changed files, and Review-open disposition.

## Third follow-up Review correction

The third independent recheck, documented in
`/root/.cache/kdev-control/runs/markdown-currency-literals/review-nwnodooa/returned-810ff609/recheck.md`,
found false math ranges when a later formula followed currency inside single
or underscore emphasis, or curly quotes. The candidate consumed the opening
delimiter and left the intended formula unrendered. Add the exact separate-
paragraph examples, including whitespace-prefixed currency, to the real
tokenizer and shared renderer coverage. The retry boundary uses opening
Unicode punctuation, quote marks, code ticks, and CommonMark emphasis flanking
to identify an inline opener while leaving numeric math after ordinary prose
eligible. No AC changes; this implements existing literal-currency and
inline-math criteria. Rerun the five-file focused Vitest suite, typecheck,
targeted Oxlint, desktop and phone Markdown math E2E, package/spec/public-doc
validation, and `git diff --check`. Preserve each failed attempt and return
the new evidence to the same reviewer while Review remains open.

## Fourth follow-up Review correction

The fourth Review recheck, recorded in attempt 11, found `RangeError` failures
after LF, CRLF, and tab sentinels and a reopened price range before GFM
strikethrough. The shared tokenizer now maps negative micromark sentinels to
whitespace for flanking and recognizes `~~` as a delimiter run. Exact parser,
shared-renderer, and task-mention cases retain the intended formula and strike
markup. This correction replaces no acceptance criteria; attempt 5 preserves
the reviewer report, initial failures, rechecks, and hashes.

## Fifth follow-up Review correction

The fifth independent Review recheck came from session
`9bd706dc-e265-47dc-b81d-d40fa10b8abd`, against dirty base
`7e9761fcedf91cc8d2e5dfa4e009829efc49150f`. Its authoritative probe is
`/root/.cache/kdev-control/runs/markdown-currency-literals/review-nwnodooa/returned-f764a85c/adjacent-draft-review.jsonl`
(SHA-256 source prefix `8bf98fbf0513c1668a814f0fa267109acf5e018dedafb43d5e26083fd65d9b5e`).
The exact code-span body, inline-link destination, and URI-autolink examples
were parsed as false math after currency, removing the Markdown constructs.
The same message noted the earlier line-break input had failed in Chromium and
Pixel 5 task routes.

The shared retry check now examines an active code span, link destination, or
URI autolink in the tokenizer candidate prefix before it can accept a dollar
inside that construct. Parser, rendered component, and task-mention tests cover
all three examples; desktop and phone task-route assertions cover the code,
link destination, autolink, soft line break, and visible following message. The
GFM strikethrough, whitespace and signed prices, padded dollar, valid numeric
math, original offsets, and both consumers remain covered. This correction
changes no acceptance criteria. Keep Review open and return the new evidence to
the same reviewer. Attempt 6 records this correction and its fresh checks.

## Sixth follow-up Review correction

The sixth independent Review finding came from session
`9bd706dc-e265-47dc-b81d-d40fa10b8abd`, against dirty base
`7e9761fcedf91cc8d2e5dfa4e009829efc49150f`. The exact probe is
`/root/.cache/kdev-control/runs/markdown-currency-literals/review-nwnodooa/returned-d221653a/additional-probe.jsonl`
(SHA-256 `df1db1f65d4eb7625954de4e97701e3cffcf499aa2274429b3778f7e65c14a40`)
and the matching renderer snapshot is
`/root/.cache/kdev-control/runs/markdown-currency-literals/review-nwnodooa/returned-d221653a/snapshot.json`
(SHA-256 `ed9d4f92e82c5ef0aac16788ad98e9695bb9f5715c4cdf18bf76e209d2170d5f`).
It found a false math range after currency before single-tilde GFM
strikethrough and a dollar inside a bare GFM URL. The shared retry now checks
the active parser's registered text constructs using micromark's `effects.check`
and leaves successful syntax to the configured Markdown parser. The exact
single-tilde and URL-with-later-formula examples are covered in parser,
ReactMarkdown, task-mention, desktop, and phone tests. No acceptance criterion
is replaced. Rerun the five-file focused Vitest suite, typecheck, targeted
Oxlint, Prettier, Chromium and mobile-chrome specs, package/spec/public-doc
validation, and `git diff --check`. Preserve the initial failures and return
fresh evidence to the same reviewer while Review remains open.

The reviewer recheck against implementation identity
`d221653a35fc4318c4c5b0d626407f528ed916073fc3e771c0333ca6f755a524` still
reproduced the single-tilde GFM strike and bare GFM URL regressions. The exact
base/candidate evidence is
`/root/.cache/kdev-control/runs/markdown-currency-literals/review-nwnodooa/returned-d221653a/additional-probe.jsonl`
(SHA-256 `df1db1f65d4eb7625954de4e97701e3cffcf499aa2274429b3778f7e65c14a40`)
and
`/root/.cache/kdev-control/runs/markdown-currency-literals/review-nwnodooa/returned-d221653a/snapshot.json`
(SHA-256 `ed9d4f92e82c5ef0aac16788ad98e9695bb9f5715c4cdf18bf76e209d2170d5f`).

The shared retry rule now asks the active micromark parser to check its
registered text constructs with `effects.check`; this lets GFM strikethrough
and protocol autolinks retain their configured behavior. The exact
single-tilde and bare-URL paragraphs, both with and without a later formula,
are covered by parser and shared ReactMarkdown assertions. Side-by-side
renderer evidence records all 26 prior controls and six additional GFM cases
passing with parser SHA
`acb331f9137844001d5657c3cd553819ccaef7f381c43c14d6d572beeb546714`.
The updated five-file focused suite passes 110 tests; typecheck, lint,
formatting, docs checks, and phone chat and file-preview E2E pass. The phone
capture was inspected.

Desktop chat remains blocked before the Markdown assertions. The fresh
Chromium build succeeded, but the light-theme task route timed out twice
without mounting `session-chat`; the dark-theme route was interrupted after
the same route issue appeared. The browser log reports
`task environment executor type unavailable`. The route/environment owner is
not identified in the available logs. This still blocks the desktop chat
acceptance check; rerun the Chromium chat spec when the task route mounts its
session panel, then inspect the desktop chat capture. No acceptance criterion
is replaced. Attempt 7 records current outputs and the blocker.

## Seventh follow-up Review correction

The seventh independent Review finding came from session
`9bd706dc-e265-47dc-b81d-d40fa10b8abd`, against dirty base
`7e9761fcedf91cc8d2e5dfa4e009829efc49150f`. Its authoritative report and
probes are under
`/root/.cache/kdev-control/runs/markdown-currency-literals/review-nwnodooa/returned-acb331f9/`.
It found that retry checks interpreted TeX brackets and escapes as Markdown
inside valid `$2[x+1]$` and `$2\%$` formulas, and that rendering the exact
single-line task description generated by `messageScript` stalled. The first
retry adjustment restored those formulas but regressed the three-formatted-
price case; excluding character escapes alone did not stop the task-description
stall. The final guard excludes character escapes from Markdown probes inside
math and, when a construct probe fails, advances the math tokenizer on that
code point before rewrapping the state. This preserves the accepted price and
math controls while terminating the escaped task-description parse.

Exact parser, shared ReactMarkdown/KaTeX, and task-mention regressions cover
numeric bracket math, escaped percent and braces, TeX spacing, the one-line
task description, `$100$`, `$2x$`, `$x$2`, original source offsets, currency
fixtures, and both consumers. The five-file focused Vitest suite passes 126
tests; web typecheck, full and targeted Oxlint, and Prettier pass. The
production E2E build passed; final Chromium chat and preview passed all three
tests, and Pixel 5 chat and preview passed both tests with retries disabled.
The E2E assertions restore composer focus. I inspected the desktop light/dark,
preview, and Pixel 5 captures for readability, formula wrapping, control
visibility, and overflow. Specification validation and lint, public-doc tests
and validation, and `git diff --check` pass. The full attempt 1-7 history is
archived in `workorder-before-attempt-8.md`; attempt 8 records all current
checks, captures, hashes, and the original timeout evidence. No acceptance
criterion is replaced. Review remains open for the same reviewer.

## Eighth follow-up Review correction

The eighth independent Review report came from session
`9bd706dc-e265-47dc-b81d-d40fa10b8abd`, against tokenizer SHA
`acb331f9137844001d5657c3cd553819ccaef7f381c43c14d6d572beeb546714`.
The exact parser-only source and base/candidate outputs are preserved in
`/root/.cache/kdev-control/runs/markdown-currency-literals/review-nwnodooa/returned-acb331f9/parse-only-confirmation.jsonl`;
the task-mention mismatch is in `task-mention-numeric-probe.jsonl` in that
folder. The previous candidate stalled with a literal backslash-n between two
currency fragments, and substituted `@Review estimate` inside
`$2[x + @Review estimate]$`.

The attempt 8 tokenizer change already advances the math tokenizer once when
a registered Markdown construct check fails. The current parser SHA
`e84e0a437a1c5b3e470ac5c644872a477b9777184f5dad89a91033f529a9c956` returns
for the exact source under a three-second bounded parser-only comparison, and
both baseline/current task-mention probes protect the formula. Added a bounded
child-process parser regression with a ten-second timeout, plus an exact
simple-title mention case. No production parser change or acceptance-criteria
replacement was needed. Attempt 9 records the focused suite, exact probes,
checks, and hashes; keep Review open for the same reviewer.

## Tenth follow-up Review correction

The tenth independent Review finding came from session
`9bd706dc-e265-47dc-b81d-d40fa10b8abd`, against tokenizer SHA
`6b74efda578758605c7e975546c8257e7a6f3e35602640b756ee7c36ed5f5ae7`.
Its exact renderer and task-mention probes are under
`/root/.cache/kdev-control/runs/markdown-currency-literals/review-nwnodooa/returned-6b74efda/`.
It found that a connector after a price pair could make a numeric bracket
formula's `[x+1]` look like a Markdown link label. The formula was then left
literal, and the corresponding `@Review estimate` was substituted in the
task-mention consumer.

The retry now tracks a numeric prefix and its balanced bracket group. Within
that group the shared tokenizer skips Markdown construct checks, while still
checking constructs outside it. Exact parser, ReactMarkdown, and task-mention
regressions cover `and`, `or`, the formatted-price conjunction, and the
simple-title mention after `and`. The red run records all seven expected
failures before the correction; the focused shared-consumer suite passes 141
tests after it. Desktop Chromium passes the light chat, dark chat, and preview
cases; Pixel 5 mobile-chrome passes chat and preview. Both shared consumers,
earlier math and currency controls, source offsets, code/link/GFM behavior,
and the bounded parser fixture remain covered. This correction replaces no
acceptance criteria; Review remains open for the same reviewer.

## Twelfth follow-up Review correction

The independent Review recheck from session
`9bd706dc-e265-47dc-b81d-d40fa10b8abd` reported two failures on tokenizer SHA
`3839fb220edc0f93c1661336d1aa2d4c7c0c1c601889da8044869e6aeb32a285`:
currency followed by plain or sized half-open interval math lost its formula
and let a task mention escape the math source; immediate links failed when a
destination contained an escaped `)` or a code-span label contained `]$HOME`.
The exact independent parser and task-mention probes are in the returned
`3839fb22` evidence folder. The shared retry now permits the closing dollar
of half-open intervals and delegates Markdown link destinations and code-span
punctuation to micromark. The fix preserves prior numeric, GFM, code, link,
offset, and both-consumer behavior. No acceptance criterion was replaced.

The exact red parser and task-mention regressions failed before the correction;
the corrected five-file focused suite passes 158 tests. Typecheck, full lint,
targeted Oxlint, Prettier, specification validation/lint, public-doc tests and
validation, and `git diff --check` pass. Chromium passes light chat, dark chat,
and preview (3); Pixel 5 mobile-chrome passes chat and preview (2). The
desktop and phone captures were inspected. Several initial browser runs exposed
only test locator issues with hidden internal links, destination text, and two
code links sharing a URL; those logs are retained in attempt 12 and the final
browser run passes. Evidence and hashes are in
`/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-25/`.
Review remains open for the same reviewer.

## Thirteenth follow-up Review correction

The thirteenth independent Review finding, from session
`9bd706dc-e265-47dc-b81d-d40fa10b8abd`, cites tokenizer SHA
`f8391582ab48455e3f47cc0edfa4c13d75ba56b7e56f79a196b3ae71eea80c0a` and
the probes in `review-nwnodooa/returned-f8391582/`. It found that `$2
[x+1]$` after currency lost math and task-mention protection, while decimal
currency before escaped-destination links or links with `]$HOME` inside a code
label lost their Markdown structure. The shared retry now tracks the bracket
label and following destination boundary for both integer and decimal
prefixes. Regression coverage includes `$2 [x+1]$`, the passing control
`$2.5 [x+1]$`, task mentions inside both, and decimal prices before both link
forms. No acceptance criterion is replaced.

Attempt 13 passes the five-file focused suite (167 tests), typecheck, full and
targeted Oxlint, Prettier, desktop Chromium (3) and Pixel 5 mobile-chrome (2).
The final desktop and phone screenshots were inspected; formulas and links
remain readable, and the composer and Done action remain reachable. Logs,
captures, the exact reviewer probes, and hashes are recorded in Work Order
Results attempt 13. Return updated evidence to the same reviewer; Review
remains open.

## Fourteenth follow-up Review correction

The next independent Review finding came from session
`9bd706dc-e265-47dc-b81d-d40fa10b8abd` against tokenizer SHA
`ab5192e7877c6dae6587b02c93b6c644c3a11bc2abac794d37b9b95666969c31`. Its
authoritative probes are
`/root/.cache/kdev-control/runs/markdown-currency-literals/review-nwnodooa/returned-ab5192e7/math-operator-and-link-label-probe.jsonl`
and
`/root/.cache/kdev-control/runs/markdown-currency-literals/review-nwnodooa/returned-ab5192e7/task-mention-math-label-probe.jsonl`.
It found that the numeric-bracket retry used `+` and `-` inside a label to
decide whether the construct was TeX, losing `$2 [f](x)$` and
`$2 [0,1](x)$` while preserving the operator-bearing `[f+g]` control. It also
lost a decimal-price link whose label contains a hyphen and parsed the dollar
inside a reference-link label as math. The correction removes the operator
guess, tracks escaped parentheses in a following group, retains a closing
dollar after a complete TeX factor, and returns dollars inside the link label
or destination to Markdown. The task-mention case
`$2 [f](x) + @Review estimate$` verifies that the shared source range remains
protected. This addresses existing math and Markdown compatibility criteria;
no acceptance criterion is replaced. Attempt 14 records the red failure,
focused checks, and desktop and Pixel 5 rechecks. Review remains open for the
same reviewer.

## Latest Review correction (attempt 17)

The current Review finding, against tokenizer SHA
`e5ee30e30ca88e85930ed61ff14609180468e7eac37cbb06661a387637762480` and helper
SHA `f24906437c30bb960fdd025c42408317f5db5cd276e2743ba6d2bbb59d97540e`, found
that a prose close after `$2 [f](0,1]$` could be consumed as a link boundary,
a dollar inside `/reports/[latest]$` could be treated as math, and an
unmatched backtick in a link label prevented the later destination from being
recognized. The shared tokenizer now uses the configured link construct to
distinguish a verified destination from a formula close, keeps an outer prose
parenthesis outside the math source, and treats a failed inline-code span in a
label as literal text before validating the complete link. Exact parser,
ReactMarkdown, desktop, phone, and task-mention cases cover the three findings
and retain the no-space, angle-destination, closed-code-label, and formula
source controls. These changes refine the existing compatibility criteria;
no acceptance criterion is replaced. Return updated evidence to the same
reviewer and keep Review open.

## Eighteenth follow-up Review correction

The eighteenth independent Review finding came from session
`9bd706dc-e265-47dc-b81d-d40fa10b8abd`, against attempt 17 package identity
`0c887247f19a7a66610febcfbe073d2f1f0d6037ec8c43085d6c9f891f1a1358` and
shared tokenizer entry SHA
`e5ee30e30ca88e85930ed61ff14609180468e7eac37cbb06661a387637762480`. Its
pinned comparison is
`/root/.cache/kdev-control/runs/markdown-currency-literals/review-nwnodooa/returned-145fc2c4/parenthesized-link-probe.jsonl`.
The report found that link destination dollars were consumed as false math
when a complete link closed before an independent prose `)`, and that the
escaped literal `\(` was missed when computing prose context for valid
numeric TeX with an unmatched factor parenthesis. The same source range must
remain protected from task-mention substitution. The correction uses actual
prose tokens, including `characterEscape`, while keeping code spans and link
destinations outside prose depth; a validated link's close is compared with
the independent prose-group close. Exact parser, ReactMarkdown, desktop,
phone, and task-mention regressions preserve both findings and the earlier
attempt 17 controls. No acceptance criterion is replaced. Review remains open
for the same reviewer.

## Nineteenth follow-up Review correction

The nineteenth independent Review finding came from session
`9bd706dc-e265-47dc-b81d-d40fa10b8abd`, against attempt 18 package identity
`20d750bc701021b5ff21d90d1d4e1d1c03b2bae0af69da4b638dc0693a70a370` and
tokenizer helper SHA `8f0b17d194a34ba89a56be4f92fab52b5a0602722655ee4ee48a4e21c2d8d6d5`.
Its same-dependency comparison is
`/root/.cache/kdev-control/runs/markdown-currency-literals/review-nwnodooa/returned-8f0b17d1/link-trailing-prose-probe.jsonl`.
It found that a dollar inside a complete Markdown destination was still
treated as math when words or whitespace appeared between the link's closing
parenthesis and a separate prose-group close. It also found that the prose
scanner did not count the decoded opener in `&#40;` before a valid numeric
formula with an unmatched factor parenthesis. The retry now checks for the
outer prose close after the parsed link while skipping configured Markdown
constructs, and counts decoded parenthesis references in existing prose
context. Parser, ReactMarkdown, desktop, Pixel 5, and task-mention regressions
preserve the complete link and formula source ranges. These cases refine
`AC-UI-MARKDOWN-MATH-001.1`, `AC-UI-MARKDOWN-MATH-002.1`,
`AC-UI-MARKDOWN-MATH-002.2`, `AC-UI-MARKDOWN-MATH-002.3`,
`AC-UI-MARKDOWN-MATH-002.5`, and `AC-UI-MARKDOWN-MATH-002.6`; no
acceptance criterion is replaced. Return updated evidence to the same
reviewer and keep Review open.

## Twentieth follow-up Review correction

The twentieth independent Review finding came from session
`9bd706dc-e265-47dc-b81d-d40fa10b8abd`, against attempt 19 package identity
`3eac3ab50ed3811859a76ef81b9539536d3f2859e80c39960f128080b9d0f277` and
link probe SHA `4bcec284737c47e50daaf9ec0d348c05761de573da19b2392407a44e0180c155`.
Its same-dependency comparison is
`/root/.cache/kdev-control/runs/markdown-currency-literals/review-nwnodooa/returned-3312f6d0/prose-close-tokenization-probe.jsonl`.
The findings were that escaped and decoded prose closes were not both
recognized during the link boundary check, failed character references could
consume the next prose character, and a parenthesis inside later TeX could be
mistaken for a prose close. The retry now probes the registered character
escape, character reference, and original math tokenizer constructs while
scanning. Parser, ReactMarkdown, desktop, Pixel 5, and task-mention regressions
cover the exact reports and the escaped, R&D, reference, interval, and
balanced-formula controls. This refines `AC-UI-MARKDOWN-MATH-001.1`,
`AC-UI-MARKDOWN-MATH-002.1`, `AC-UI-MARKDOWN-MATH-002.2`,
`AC-UI-MARKDOWN-MATH-002.3`, `AC-UI-MARKDOWN-MATH-002.5`, and
`AC-UI-MARKDOWN-MATH-002.6`; no acceptance criterion is replaced.
Return updated evidence to the same reviewer and keep Review open.

## Twenty-first follow-up Review correction

The twenty-first independent Review finding came from session
`9bd706dc-e265-47dc-b81d-d40fa10b8abd`, against attempt 20 handoff identity
`f1925bc243f91d8adf1b0d77da1c9f0580e430dbf90ad58fc87fd3fe95ac2122`.
Its same-dependency comparison is
`/root/.cache/kdev-control/runs/markdown-currency-literals/review-nwnodooa/returned-5a9140a3/prices-around-prose-close-probe.jsonl`.
The retry lookahead skipped a later pair that the shared inline-math guard
would reject, hiding the true prose close and dropping the earlier bracketed
destination link. The lookahead now applies the same nonrecursive math
eligibility check before skipping a prospective range, so it resumes scanning
prose at rejected openers while valid interval math remains atomic. Parser,
ReactMarkdown, desktop, Pixel 5, and task-mention cases cover the two later-
price variants and the genuine interval control. The prior attempt 20 proof
references to in-repository test files are repository-relative so the package
gate remains portable. These changes refine the existing math, link, and
source-range criteria; none are replaced. Return current evidence to the same
reviewer and keep Review open.

## Files likely touched

- `apps/web/lib/markdown/remark-math-compat.ts`, `apps/web/lib/markdown/remark-math-compat-tokenizer.ts`, and tests.
- `apps/web/lib/markdown/remark-math-compat-prose-context.ts` and
  `apps/web/lib/markdown/remark-math-compat-link-probe.ts`.
- `apps/web/lib/markdown/remark-math-compat-currency-prose-link-cases.ts`.
- `apps/web/lib/markdown/remark-math-compat-currency-boundary-cases.ts`.
- `apps/web/components/shared/markdown-components.tsx` and
  `apps/web/components/shared/markdown-math-renderers.test.tsx` and
  `apps/web/components/shared/markdown-math-renderers-prose-boundary.test.tsx`.
- `apps/web/lib/tasks/task-mention-markdown.ts` and its test.
- `apps/web/e2e/tests/chat/markdown-math.spec.ts` and
  `apps/web/e2e/tests/chat/mobile-markdown-math.spec.ts`.
- `docs/specs/ui/requirements/markdown-math.md` and
  `docs/specs/ui/system-design/markdown-math.md`.
- `docs/public/sessions-and-review.md` and this package's delivery status.

## Dependencies

None.

## Risks

Run the mixed paragraph checks through both real plugin registrations. A
wiring mismatch can restore bold output while still hiding a task mention in a
false math range. See the [plan risks](plan.md#risks).

## Results

Historical and attempt 17 Results details remain preserved byte-for-byte in
`/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-30/full-results-before-compaction-attempt-17.json`
(SHA-256 `6e0030e6d915fb37d0521b08502c8bc0b71dc81dd53babd4481daa66874bbb09`).
The full Results JSON through attempt 19 is archived byte-for-byte at
`/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-33/full-results-before-compaction-attempt-19.json`
(SHA-256 `1aa15bd3515fa87cf2e9590123ba94eae825519680481afd63ad40e88c606e51`). The pre-compaction Results JSON through attempt 20 is preserved at
`/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-34/full-results-through-attempt-20.json`
(SHA-256 `0b78b8785de8b64f23ab3958cde6ceed0e188766cfeddf3c734b6c6149ee3b60`). The compact history points to these archives; attempt 21 records the current correction.

```json
[
  {
    "id": "formatted-currency",
    "attempt": 1,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "07034b2e220f733477e16896c5392935066ad84953c97c0e36cf11e4c0c653a3",
    "verdict": "pass",
    "criteria_replaced": [],
    "criteria_addressed": [],
    "observed": "Full outcome, UI review, evidence, and hashes are preserved in the byte-for-byte Results archive.",
    "evidence": [
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-33/full-results-before-compaction-attempt-19.json"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-33/full-results-before-compaction-attempt-19.json": "1aa15bd3515fa87cf2e9590123ba94eae825519680481afd63ad40e88c606e51"
    }
  },
  {
    "id": "math-syntax-compatibility",
    "attempt": 1,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "07034b2e220f733477e16896c5392935066ad84953c97c0e36cf11e4c0c653a3",
    "verdict": "pass",
    "criteria_replaced": [],
    "criteria_addressed": [],
    "observed": "Full outcome, UI review, evidence, and hashes are preserved in the byte-for-byte Results archive.",
    "evidence": [
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-33/full-results-before-compaction-attempt-19.json"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-33/full-results-before-compaction-attempt-19.json": "1aa15bd3515fa87cf2e9590123ba94eae825519680481afd63ad40e88c606e51"
    }
  },
  {
    "id": "source-range-compatibility",
    "attempt": 1,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "07034b2e220f733477e16896c5392935066ad84953c97c0e36cf11e4c0c653a3",
    "verdict": "pass",
    "criteria_replaced": [],
    "criteria_addressed": [],
    "observed": "Full outcome, UI review, evidence, and hashes are preserved in the byte-for-byte Results archive.",
    "evidence": [
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-33/full-results-before-compaction-attempt-19.json"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-33/full-results-before-compaction-attempt-19.json": "1aa15bd3515fa87cf2e9590123ba94eae825519680481afd63ad40e88c606e51"
    }
  },
  {
    "id": "formatted-currency",
    "attempt": 2,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "ed9764a271d3b8b45f603146fceea231c4f99f098f713552243fd5a4166e5824",
    "verdict": "pass",
    "criteria_replaced": [],
    "criteria_addressed": [],
    "observed": "Full outcome, UI review, evidence, and hashes are preserved in the byte-for-byte Results archive.",
    "resolution": "See the complete archived attempt record.",
    "evidence": [
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-33/full-results-before-compaction-attempt-19.json"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-33/full-results-before-compaction-attempt-19.json": "1aa15bd3515fa87cf2e9590123ba94eae825519680481afd63ad40e88c606e51"
    }
  },
  {
    "id": "math-syntax-compatibility",
    "attempt": 2,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "ed9764a271d3b8b45f603146fceea231c4f99f098f713552243fd5a4166e5824",
    "verdict": "pass",
    "criteria_replaced": [],
    "criteria_addressed": [],
    "observed": "Full outcome, UI review, evidence, and hashes are preserved in the byte-for-byte Results archive.",
    "resolution": "See the complete archived attempt record.",
    "evidence": [
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-33/full-results-before-compaction-attempt-19.json"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-33/full-results-before-compaction-attempt-19.json": "1aa15bd3515fa87cf2e9590123ba94eae825519680481afd63ad40e88c606e51"
    }
  },
  {
    "id": "source-range-compatibility",
    "attempt": 2,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "ed9764a271d3b8b45f603146fceea231c4f99f098f713552243fd5a4166e5824",
    "verdict": "pass",
    "criteria_replaced": [],
    "criteria_addressed": [],
    "observed": "Full outcome, UI review, evidence, and hashes are preserved in the byte-for-byte Results archive.",
    "resolution": "See the complete archived attempt record.",
    "evidence": [
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-33/full-results-before-compaction-attempt-19.json"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-33/full-results-before-compaction-attempt-19.json": "1aa15bd3515fa87cf2e9590123ba94eae825519680481afd63ad40e88c606e51"
    }
  },
  {
    "id": "formatted-currency",
    "attempt": 3,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "095166afe38a2a96ee47d412722fc570a3c540b428fbda1060b73b2a14438a12",
    "verdict": "pass",
    "criteria_replaced": [],
    "criteria_addressed": [],
    "observed": "Full outcome, UI review, evidence, and hashes are preserved in the byte-for-byte Results archive.",
    "resolution": "See the complete archived attempt record.",
    "evidence": [
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-33/full-results-before-compaction-attempt-19.json"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-33/full-results-before-compaction-attempt-19.json": "1aa15bd3515fa87cf2e9590123ba94eae825519680481afd63ad40e88c606e51"
    }
  },
  {
    "id": "math-syntax-compatibility",
    "attempt": 3,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "095166afe38a2a96ee47d412722fc570a3c540b428fbda1060b73b2a14438a12",
    "verdict": "pass",
    "criteria_replaced": [],
    "criteria_addressed": [],
    "observed": "Full outcome, UI review, evidence, and hashes are preserved in the byte-for-byte Results archive.",
    "resolution": "See the complete archived attempt record.",
    "evidence": [
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-33/full-results-before-compaction-attempt-19.json"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-33/full-results-before-compaction-attempt-19.json": "1aa15bd3515fa87cf2e9590123ba94eae825519680481afd63ad40e88c606e51"
    }
  },
  {
    "id": "source-range-compatibility",
    "attempt": 3,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "095166afe38a2a96ee47d412722fc570a3c540b428fbda1060b73b2a14438a12",
    "verdict": "pass",
    "criteria_replaced": [],
    "criteria_addressed": [],
    "observed": "Full outcome, UI review, evidence, and hashes are preserved in the byte-for-byte Results archive.",
    "resolution": "See the complete archived attempt record.",
    "evidence": [
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-33/full-results-before-compaction-attempt-19.json"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-33/full-results-before-compaction-attempt-19.json": "1aa15bd3515fa87cf2e9590123ba94eae825519680481afd63ad40e88c606e51"
    }
  },
  {
    "id": "formatted-currency",
    "attempt": 4,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "c759ee120c8af5b53e86f61be09fd73c8f3d0f881ce8a44c822e674d01d78524",
    "verdict": "pass",
    "criteria_replaced": [],
    "criteria_addressed": [],
    "observed": "Full outcome, UI review, evidence, and hashes are preserved in the byte-for-byte Results archive.",
    "resolution": "See the complete archived attempt record.",
    "evidence": [
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-33/full-results-before-compaction-attempt-19.json"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-33/full-results-before-compaction-attempt-19.json": "1aa15bd3515fa87cf2e9590123ba94eae825519680481afd63ad40e88c606e51"
    }
  },
  {
    "id": "math-syntax-compatibility",
    "attempt": 4,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "c759ee120c8af5b53e86f61be09fd73c8f3d0f881ce8a44c822e674d01d78524",
    "verdict": "pass",
    "criteria_replaced": [],
    "criteria_addressed": [],
    "observed": "Full outcome, UI review, evidence, and hashes are preserved in the byte-for-byte Results archive.",
    "resolution": "See the complete archived attempt record.",
    "evidence": [
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-33/full-results-before-compaction-attempt-19.json"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-33/full-results-before-compaction-attempt-19.json": "1aa15bd3515fa87cf2e9590123ba94eae825519680481afd63ad40e88c606e51"
    }
  },
  {
    "id": "source-range-compatibility",
    "attempt": 4,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "c759ee120c8af5b53e86f61be09fd73c8f3d0f881ce8a44c822e674d01d78524",
    "verdict": "pass",
    "criteria_replaced": [],
    "criteria_addressed": [],
    "observed": "Full outcome, UI review, evidence, and hashes are preserved in the byte-for-byte Results archive.",
    "resolution": "See the complete archived attempt record.",
    "evidence": [
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-33/full-results-before-compaction-attempt-19.json"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-33/full-results-before-compaction-attempt-19.json": "1aa15bd3515fa87cf2e9590123ba94eae825519680481afd63ad40e88c606e51"
    }
  },
  {
    "id": "formatted-currency",
    "attempt": 5,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "39d31107d9e2151fec03261d654223be08e7d9351960cedbd50ed9d1c6cf3eb4",
    "verdict": "pass",
    "criteria_replaced": [],
    "criteria_addressed": [],
    "observed": "Full outcome, UI review, evidence, and hashes are preserved in the byte-for-byte Results archive.",
    "resolution": "See the complete archived attempt record.",
    "evidence": [
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-33/full-results-before-compaction-attempt-19.json"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-33/full-results-before-compaction-attempt-19.json": "1aa15bd3515fa87cf2e9590123ba94eae825519680481afd63ad40e88c606e51"
    }
  },
  {
    "id": "math-syntax-compatibility",
    "attempt": 5,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "39d31107d9e2151fec03261d654223be08e7d9351960cedbd50ed9d1c6cf3eb4",
    "verdict": "pass",
    "criteria_replaced": [],
    "criteria_addressed": [],
    "observed": "Full outcome, UI review, evidence, and hashes are preserved in the byte-for-byte Results archive.",
    "resolution": "See the complete archived attempt record.",
    "evidence": [
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-33/full-results-before-compaction-attempt-19.json"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-33/full-results-before-compaction-attempt-19.json": "1aa15bd3515fa87cf2e9590123ba94eae825519680481afd63ad40e88c606e51"
    }
  },
  {
    "id": "source-range-compatibility",
    "attempt": 5,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "39d31107d9e2151fec03261d654223be08e7d9351960cedbd50ed9d1c6cf3eb4",
    "verdict": "pass",
    "criteria_replaced": [],
    "criteria_addressed": [],
    "observed": "Full outcome, UI review, evidence, and hashes are preserved in the byte-for-byte Results archive.",
    "resolution": "See the complete archived attempt record.",
    "evidence": [
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-33/full-results-before-compaction-attempt-19.json"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-33/full-results-before-compaction-attempt-19.json": "1aa15bd3515fa87cf2e9590123ba94eae825519680481afd63ad40e88c606e51"
    }
  },
  {
    "id": "formatted-currency",
    "attempt": 6,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "94f11d4ba12b16bef5508f862b1211be728cb076768f8d28dac17ebed72e24a2",
    "verdict": "pass",
    "criteria_replaced": [],
    "criteria_addressed": [],
    "observed": "Full outcome, UI review, evidence, and hashes are preserved in the byte-for-byte Results archive.",
    "resolution": "See the complete archived attempt record.",
    "evidence": [
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-33/full-results-before-compaction-attempt-19.json"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-33/full-results-before-compaction-attempt-19.json": "1aa15bd3515fa87cf2e9590123ba94eae825519680481afd63ad40e88c606e51"
    }
  },
  {
    "id": "math-syntax-compatibility",
    "attempt": 6,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "94f11d4ba12b16bef5508f862b1211be728cb076768f8d28dac17ebed72e24a2",
    "verdict": "pass",
    "criteria_replaced": [],
    "criteria_addressed": [],
    "observed": "Full outcome, UI review, evidence, and hashes are preserved in the byte-for-byte Results archive.",
    "resolution": "See the complete archived attempt record.",
    "evidence": [
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-33/full-results-before-compaction-attempt-19.json"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-33/full-results-before-compaction-attempt-19.json": "1aa15bd3515fa87cf2e9590123ba94eae825519680481afd63ad40e88c606e51"
    }
  },
  {
    "id": "source-range-compatibility",
    "attempt": 6,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "94f11d4ba12b16bef5508f862b1211be728cb076768f8d28dac17ebed72e24a2",
    "verdict": "pass",
    "criteria_replaced": [],
    "criteria_addressed": [],
    "observed": "Full outcome, UI review, evidence, and hashes are preserved in the byte-for-byte Results archive.",
    "resolution": "See the complete archived attempt record.",
    "evidence": [
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-33/full-results-before-compaction-attempt-19.json"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-33/full-results-before-compaction-attempt-19.json": "1aa15bd3515fa87cf2e9590123ba94eae825519680481afd63ad40e88c606e51"
    }
  },
  {
    "id": "formatted-currency",
    "attempt": 7,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "24c35c922f6c8d1f4c6a2e1dd1511fef312d8ca6bfc46cac3eeb1fa334c56c31",
    "verdict": "blocked",
    "criteria_replaced": [],
    "criteria_addressed": [],
    "observed": "Full outcome, UI review, evidence, and hashes are preserved in the byte-for-byte Results archive.",
    "resolution": "See the complete archived attempt record.",
    "evidence": [
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-33/full-results-before-compaction-attempt-19.json"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-33/full-results-before-compaction-attempt-19.json": "1aa15bd3515fa87cf2e9590123ba94eae825519680481afd63ad40e88c606e51"
    }
  },
  {
    "id": "math-syntax-compatibility",
    "attempt": 7,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "24c35c922f6c8d1f4c6a2e1dd1511fef312d8ca6bfc46cac3eeb1fa334c56c31",
    "verdict": "pass",
    "criteria_replaced": [],
    "criteria_addressed": [],
    "observed": "Full outcome, UI review, evidence, and hashes are preserved in the byte-for-byte Results archive.",
    "resolution": "See the complete archived attempt record.",
    "evidence": [
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-33/full-results-before-compaction-attempt-19.json"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-33/full-results-before-compaction-attempt-19.json": "1aa15bd3515fa87cf2e9590123ba94eae825519680481afd63ad40e88c606e51"
    }
  },
  {
    "id": "source-range-compatibility",
    "attempt": 7,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "24c35c922f6c8d1f4c6a2e1dd1511fef312d8ca6bfc46cac3eeb1fa334c56c31",
    "verdict": "pass",
    "criteria_replaced": [],
    "criteria_addressed": [],
    "observed": "Full outcome, UI review, evidence, and hashes are preserved in the byte-for-byte Results archive.",
    "resolution": "See the complete archived attempt record.",
    "evidence": [
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-33/full-results-before-compaction-attempt-19.json"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-33/full-results-before-compaction-attempt-19.json": "1aa15bd3515fa87cf2e9590123ba94eae825519680481afd63ad40e88c606e51"
    }
  },
  {
    "id": "formatted-currency",
    "attempt": 8,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "8bfd15bfec91b8357e7ea8bf5ec39a51d3dd95affa6106595bd1a2217397e032",
    "verdict": "pass",
    "criteria_replaced": [],
    "criteria_addressed": [],
    "observed": "Full outcome, UI review, evidence, and hashes are preserved in the byte-for-byte Results archive.",
    "resolution": "See the complete archived attempt record.",
    "evidence": [
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-33/full-results-before-compaction-attempt-19.json"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-33/full-results-before-compaction-attempt-19.json": "1aa15bd3515fa87cf2e9590123ba94eae825519680481afd63ad40e88c606e51"
    }
  },
  {
    "id": "math-syntax-compatibility",
    "attempt": 8,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "8bfd15bfec91b8357e7ea8bf5ec39a51d3dd95affa6106595bd1a2217397e032",
    "verdict": "pass",
    "criteria_replaced": [],
    "criteria_addressed": [],
    "observed": "Full outcome, UI review, evidence, and hashes are preserved in the byte-for-byte Results archive.",
    "resolution": "See the complete archived attempt record.",
    "evidence": [
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-33/full-results-before-compaction-attempt-19.json"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-33/full-results-before-compaction-attempt-19.json": "1aa15bd3515fa87cf2e9590123ba94eae825519680481afd63ad40e88c606e51"
    }
  },
  {
    "id": "source-range-compatibility",
    "attempt": 8,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "8bfd15bfec91b8357e7ea8bf5ec39a51d3dd95affa6106595bd1a2217397e032",
    "verdict": "pass",
    "criteria_replaced": [],
    "criteria_addressed": [],
    "observed": "Full outcome, UI review, evidence, and hashes are preserved in the byte-for-byte Results archive.",
    "resolution": "See the complete archived attempt record.",
    "evidence": [
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-33/full-results-before-compaction-attempt-19.json"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-33/full-results-before-compaction-attempt-19.json": "1aa15bd3515fa87cf2e9590123ba94eae825519680481afd63ad40e88c606e51"
    }
  },
  {
    "id": "formatted-currency",
    "attempt": 9,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "f40871bc717b93a126a034d8c03982c33b4ef4e207dbf77bb812c1b0f5ce5abe",
    "verdict": "pass",
    "criteria_replaced": [],
    "criteria_addressed": [],
    "observed": "Full outcome, UI review, evidence, and hashes are preserved in the byte-for-byte Results archive.",
    "resolution": "See the complete archived attempt record.",
    "evidence": [
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-33/full-results-before-compaction-attempt-19.json"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-33/full-results-before-compaction-attempt-19.json": "1aa15bd3515fa87cf2e9590123ba94eae825519680481afd63ad40e88c606e51"
    }
  },
  {
    "id": "math-syntax-compatibility",
    "attempt": 9,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "f40871bc717b93a126a034d8c03982c33b4ef4e207dbf77bb812c1b0f5ce5abe",
    "verdict": "pass",
    "criteria_replaced": [],
    "criteria_addressed": [],
    "observed": "Full outcome, UI review, evidence, and hashes are preserved in the byte-for-byte Results archive.",
    "resolution": "See the complete archived attempt record.",
    "evidence": [
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-33/full-results-before-compaction-attempt-19.json"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-33/full-results-before-compaction-attempt-19.json": "1aa15bd3515fa87cf2e9590123ba94eae825519680481afd63ad40e88c606e51"
    }
  },
  {
    "id": "source-range-compatibility",
    "attempt": 9,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "f40871bc717b93a126a034d8c03982c33b4ef4e207dbf77bb812c1b0f5ce5abe",
    "verdict": "pass",
    "criteria_replaced": [],
    "criteria_addressed": [],
    "observed": "Full outcome, UI review, evidence, and hashes are preserved in the byte-for-byte Results archive.",
    "resolution": "See the complete archived attempt record.",
    "evidence": [
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-33/full-results-before-compaction-attempt-19.json"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-33/full-results-before-compaction-attempt-19.json": "1aa15bd3515fa87cf2e9590123ba94eae825519680481afd63ad40e88c606e51"
    }
  },
  {
    "id": "formatted-currency",
    "attempt": 10,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "35356c807d0661ac0760f7d79bb687f3bc54a3137b6acaa56b2efaf5347fad0e",
    "verdict": "pass",
    "criteria_replaced": [],
    "criteria_addressed": [],
    "observed": "Full outcome, UI review, evidence, and hashes are preserved in the byte-for-byte Results archive.",
    "resolution": "See the complete archived attempt record.",
    "evidence": [
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-33/full-results-before-compaction-attempt-19.json"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-33/full-results-before-compaction-attempt-19.json": "1aa15bd3515fa87cf2e9590123ba94eae825519680481afd63ad40e88c606e51"
    }
  },
  {
    "id": "math-syntax-compatibility",
    "attempt": 10,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "35356c807d0661ac0760f7d79bb687f3bc54a3137b6acaa56b2efaf5347fad0e",
    "verdict": "pass",
    "criteria_replaced": [],
    "criteria_addressed": [],
    "observed": "Full outcome, UI review, evidence, and hashes are preserved in the byte-for-byte Results archive.",
    "resolution": "See the complete archived attempt record.",
    "evidence": [
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-33/full-results-before-compaction-attempt-19.json"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-33/full-results-before-compaction-attempt-19.json": "1aa15bd3515fa87cf2e9590123ba94eae825519680481afd63ad40e88c606e51"
    }
  },
  {
    "id": "source-range-compatibility",
    "attempt": 10,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "35356c807d0661ac0760f7d79bb687f3bc54a3137b6acaa56b2efaf5347fad0e",
    "verdict": "pass",
    "criteria_replaced": [],
    "criteria_addressed": [],
    "observed": "Full outcome, UI review, evidence, and hashes are preserved in the byte-for-byte Results archive.",
    "resolution": "See the complete archived attempt record.",
    "evidence": [
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-33/full-results-before-compaction-attempt-19.json"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-33/full-results-before-compaction-attempt-19.json": "1aa15bd3515fa87cf2e9590123ba94eae825519680481afd63ad40e88c606e51"
    }
  },
  {
    "id": "formatted-currency",
    "attempt": 11,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "1aa15f056faaf805b813a3aac60d705c7ad42f416595a82a471dda62d9df8406",
    "verdict": "pass",
    "criteria_replaced": [],
    "criteria_addressed": [],
    "observed": "Full outcome, UI review, evidence, and hashes are preserved in the byte-for-byte Results archive.",
    "resolution": "See the complete archived attempt record.",
    "evidence": [
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-33/full-results-before-compaction-attempt-19.json"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-33/full-results-before-compaction-attempt-19.json": "1aa15bd3515fa87cf2e9590123ba94eae825519680481afd63ad40e88c606e51"
    }
  },
  {
    "id": "math-syntax-compatibility",
    "attempt": 11,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "1aa15f056faaf805b813a3aac60d705c7ad42f416595a82a471dda62d9df8406",
    "verdict": "pass",
    "criteria_replaced": [],
    "criteria_addressed": [],
    "observed": "Full outcome, UI review, evidence, and hashes are preserved in the byte-for-byte Results archive.",
    "resolution": "See the complete archived attempt record.",
    "evidence": [
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-33/full-results-before-compaction-attempt-19.json"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-33/full-results-before-compaction-attempt-19.json": "1aa15bd3515fa87cf2e9590123ba94eae825519680481afd63ad40e88c606e51"
    }
  },
  {
    "id": "source-range-compatibility",
    "attempt": 11,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "1aa15f056faaf805b813a3aac60d705c7ad42f416595a82a471dda62d9df8406",
    "verdict": "pass",
    "criteria_replaced": [],
    "criteria_addressed": [],
    "observed": "Full outcome, UI review, evidence, and hashes are preserved in the byte-for-byte Results archive.",
    "resolution": "See the complete archived attempt record.",
    "evidence": [
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-33/full-results-before-compaction-attempt-19.json"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-33/full-results-before-compaction-attempt-19.json": "1aa15bd3515fa87cf2e9590123ba94eae825519680481afd63ad40e88c606e51"
    }
  },
  {
    "id": "formatted-currency",
    "attempt": 12,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "84d0d707be00896bf0727f30a0ed213efbb4e920fa30c52d54b9dc1ee7664771",
    "verdict": "pass",
    "criteria_replaced": [],
    "criteria_addressed": [],
    "observed": "Full outcome, UI review, evidence, and hashes are preserved in the byte-for-byte Results archive.",
    "resolution": "See the complete archived attempt record.",
    "evidence": [
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-33/full-results-before-compaction-attempt-19.json"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-33/full-results-before-compaction-attempt-19.json": "1aa15bd3515fa87cf2e9590123ba94eae825519680481afd63ad40e88c606e51"
    }
  },
  {
    "id": "math-syntax-compatibility",
    "attempt": 12,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "84d0d707be00896bf0727f30a0ed213efbb4e920fa30c52d54b9dc1ee7664771",
    "verdict": "pass",
    "criteria_replaced": [],
    "criteria_addressed": [],
    "observed": "Full outcome, UI review, evidence, and hashes are preserved in the byte-for-byte Results archive.",
    "resolution": "See the complete archived attempt record.",
    "evidence": [
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-33/full-results-before-compaction-attempt-19.json"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-33/full-results-before-compaction-attempt-19.json": "1aa15bd3515fa87cf2e9590123ba94eae825519680481afd63ad40e88c606e51"
    }
  },
  {
    "id": "source-range-compatibility",
    "attempt": 12,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "84d0d707be00896bf0727f30a0ed213efbb4e920fa30c52d54b9dc1ee7664771",
    "verdict": "pass",
    "criteria_replaced": [],
    "criteria_addressed": [],
    "observed": "Full outcome, UI review, evidence, and hashes are preserved in the byte-for-byte Results archive.",
    "resolution": "See the complete archived attempt record.",
    "evidence": [
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-33/full-results-before-compaction-attempt-19.json"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-33/full-results-before-compaction-attempt-19.json": "1aa15bd3515fa87cf2e9590123ba94eae825519680481afd63ad40e88c606e51"
    }
  },
  {
    "id": "formatted-currency",
    "attempt": 13,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "4718b750fd63052e4ef0672925c5dd6b23213f4fa8381bbe99e60b1cabe404e7",
    "verdict": "pass",
    "criteria_replaced": [],
    "criteria_addressed": [],
    "observed": "Full outcome, UI review, evidence, and hashes are preserved in the byte-for-byte Results archive.",
    "resolution": "See the complete archived attempt record.",
    "evidence": [
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-33/full-results-before-compaction-attempt-19.json"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-33/full-results-before-compaction-attempt-19.json": "1aa15bd3515fa87cf2e9590123ba94eae825519680481afd63ad40e88c606e51"
    }
  },
  {
    "id": "math-syntax-compatibility",
    "attempt": 13,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "4718b750fd63052e4ef0672925c5dd6b23213f4fa8381bbe99e60b1cabe404e7",
    "verdict": "pass",
    "criteria_replaced": [],
    "criteria_addressed": [],
    "observed": "Full outcome, UI review, evidence, and hashes are preserved in the byte-for-byte Results archive.",
    "resolution": "See the complete archived attempt record.",
    "evidence": [
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-33/full-results-before-compaction-attempt-19.json"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-33/full-results-before-compaction-attempt-19.json": "1aa15bd3515fa87cf2e9590123ba94eae825519680481afd63ad40e88c606e51"
    }
  },
  {
    "id": "source-range-compatibility",
    "attempt": 13,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "4718b750fd63052e4ef0672925c5dd6b23213f4fa8381bbe99e60b1cabe404e7",
    "verdict": "pass",
    "criteria_replaced": [],
    "criteria_addressed": [],
    "observed": "Full outcome, UI review, evidence, and hashes are preserved in the byte-for-byte Results archive.",
    "resolution": "See the complete archived attempt record.",
    "evidence": [
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-33/full-results-before-compaction-attempt-19.json"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-33/full-results-before-compaction-attempt-19.json": "1aa15bd3515fa87cf2e9590123ba94eae825519680481afd63ad40e88c606e51"
    }
  },
  {
    "id": "formatted-currency",
    "attempt": 14,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "b07f06f2d702cf707e6342a7bf4b804fc033c2c3ed1f1c3d3e515ed2d1da4b23",
    "verdict": "pass",
    "criteria_replaced": [],
    "criteria_addressed": [],
    "observed": "Full outcome, UI review, evidence, and hashes are preserved in the byte-for-byte Results archive.",
    "resolution": "See the complete archived attempt record.",
    "evidence": [
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-33/full-results-before-compaction-attempt-19.json"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-33/full-results-before-compaction-attempt-19.json": "1aa15bd3515fa87cf2e9590123ba94eae825519680481afd63ad40e88c606e51"
    }
  },
  {
    "id": "math-syntax-compatibility",
    "attempt": 14,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "b07f06f2d702cf707e6342a7bf4b804fc033c2c3ed1f1c3d3e515ed2d1da4b23",
    "verdict": "pass",
    "criteria_replaced": [],
    "criteria_addressed": [],
    "observed": "Full outcome, UI review, evidence, and hashes are preserved in the byte-for-byte Results archive.",
    "resolution": "See the complete archived attempt record.",
    "evidence": [
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-33/full-results-before-compaction-attempt-19.json"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-33/full-results-before-compaction-attempt-19.json": "1aa15bd3515fa87cf2e9590123ba94eae825519680481afd63ad40e88c606e51"
    }
  },
  {
    "id": "source-range-compatibility",
    "attempt": 14,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "b07f06f2d702cf707e6342a7bf4b804fc033c2c3ed1f1c3d3e515ed2d1da4b23",
    "verdict": "pass",
    "criteria_replaced": [],
    "criteria_addressed": [],
    "observed": "Full outcome, UI review, evidence, and hashes are preserved in the byte-for-byte Results archive.",
    "resolution": "See the complete archived attempt record.",
    "evidence": [
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-33/full-results-before-compaction-attempt-19.json"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-33/full-results-before-compaction-attempt-19.json": "1aa15bd3515fa87cf2e9590123ba94eae825519680481afd63ad40e88c606e51"
    }
  },
  {
    "id": "formatted-currency",
    "attempt": 15,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "acd960ff890f99889066525609e1051915d4a124c9caad162f130359039bd887",
    "verdict": "pass",
    "criteria_replaced": [],
    "criteria_addressed": [],
    "observed": "Full outcome, UI review, evidence, and hashes are preserved in the byte-for-byte Results archive.",
    "resolution": "See the complete archived attempt record.",
    "evidence": [
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-33/full-results-before-compaction-attempt-19.json"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-33/full-results-before-compaction-attempt-19.json": "1aa15bd3515fa87cf2e9590123ba94eae825519680481afd63ad40e88c606e51"
    }
  },
  {
    "id": "math-syntax-compatibility",
    "attempt": 15,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "acd960ff890f99889066525609e1051915d4a124c9caad162f130359039bd887",
    "verdict": "pass",
    "criteria_replaced": [],
    "criteria_addressed": [],
    "observed": "Full outcome, UI review, evidence, and hashes are preserved in the byte-for-byte Results archive.",
    "resolution": "See the complete archived attempt record.",
    "evidence": [
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-33/full-results-before-compaction-attempt-19.json"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-33/full-results-before-compaction-attempt-19.json": "1aa15bd3515fa87cf2e9590123ba94eae825519680481afd63ad40e88c606e51"
    }
  },
  {
    "id": "source-range-compatibility",
    "attempt": 15,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "acd960ff890f99889066525609e1051915d4a124c9caad162f130359039bd887",
    "verdict": "pass",
    "criteria_replaced": [],
    "criteria_addressed": [],
    "observed": "Full outcome, UI review, evidence, and hashes are preserved in the byte-for-byte Results archive.",
    "resolution": "See the complete archived attempt record.",
    "evidence": [
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-33/full-results-before-compaction-attempt-19.json"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-33/full-results-before-compaction-attempt-19.json": "1aa15bd3515fa87cf2e9590123ba94eae825519680481afd63ad40e88c606e51"
    }
  },
  {
    "id": "formatted-currency",
    "attempt": 16,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "e989f84a6bf36d06b743f2b65887b76545ca5f378b4e59814897c945ba18b0a5",
    "verdict": "pass",
    "criteria_replaced": [],
    "criteria_addressed": [],
    "observed": "Full outcome, UI review, evidence, and hashes are preserved in the byte-for-byte Results archive.",
    "resolution": "See the complete archived attempt record.",
    "evidence": [
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-33/full-results-before-compaction-attempt-19.json"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-33/full-results-before-compaction-attempt-19.json": "1aa15bd3515fa87cf2e9590123ba94eae825519680481afd63ad40e88c606e51"
    }
  },
  {
    "id": "math-syntax-compatibility",
    "attempt": 16,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "e989f84a6bf36d06b743f2b65887b76545ca5f378b4e59814897c945ba18b0a5",
    "verdict": "pass",
    "criteria_replaced": [],
    "criteria_addressed": [],
    "observed": "Full outcome, UI review, evidence, and hashes are preserved in the byte-for-byte Results archive.",
    "resolution": "See the complete archived attempt record.",
    "evidence": [
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-33/full-results-before-compaction-attempt-19.json"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-33/full-results-before-compaction-attempt-19.json": "1aa15bd3515fa87cf2e9590123ba94eae825519680481afd63ad40e88c606e51"
    }
  },
  {
    "id": "source-range-compatibility",
    "attempt": 16,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "e989f84a6bf36d06b743f2b65887b76545ca5f378b4e59814897c945ba18b0a5",
    "verdict": "pass",
    "criteria_replaced": [],
    "criteria_addressed": [],
    "observed": "Full outcome, UI review, evidence, and hashes are preserved in the byte-for-byte Results archive.",
    "resolution": "See the complete archived attempt record.",
    "evidence": [
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-33/full-results-before-compaction-attempt-19.json"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-33/full-results-before-compaction-attempt-19.json": "1aa15bd3515fa87cf2e9590123ba94eae825519680481afd63ad40e88c606e51"
    }
  },
  {
    "id": "formatted-currency",
    "attempt": 17,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "4bee057efe9244a12d734ac4660cb47087db211094fbe64c5f5fd302b735c024",
    "verdict": "pass",
    "criteria_replaced": [],
    "criteria_addressed": [
      "AC-UI-MARKDOWN-MATH-001.1",
      "AC-UI-MARKDOWN-MATH-001.3",
      "AC-UI-MARKDOWN-MATH-001.6",
      "AC-UI-MARKDOWN-MATH-002.4",
      "AC-UI-MARKDOWN-MATH-002.6"
    ],
    "observed": "Full outcome, UI review, evidence, and hashes are preserved in the byte-for-byte Results archive.",
    "resolution": "See the complete archived attempt record.",
    "evidence": [
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-33/full-results-before-compaction-attempt-19.json"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-33/full-results-before-compaction-attempt-19.json": "1aa15bd3515fa87cf2e9590123ba94eae825519680481afd63ad40e88c606e51"
    }
  },
  {
    "id": "math-syntax-compatibility",
    "attempt": 17,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "4bee057efe9244a12d734ac4660cb47087db211094fbe64c5f5fd302b735c024",
    "verdict": "pass",
    "criteria_replaced": [],
    "criteria_addressed": [
      "AC-UI-MARKDOWN-MATH-001.1",
      "AC-UI-MARKDOWN-MATH-001.2",
      "AC-UI-MARKDOWN-MATH-002.1",
      "AC-UI-MARKDOWN-MATH-002.2",
      "AC-UI-MARKDOWN-MATH-002.3"
    ],
    "observed": "Full outcome, UI review, evidence, and hashes are preserved in the byte-for-byte Results archive.",
    "resolution": "See the complete archived attempt record.",
    "evidence": [
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-33/full-results-before-compaction-attempt-19.json"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-33/full-results-before-compaction-attempt-19.json": "1aa15bd3515fa87cf2e9590123ba94eae825519680481afd63ad40e88c606e51"
    }
  },
  {
    "id": "source-range-compatibility",
    "attempt": 17,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "4bee057efe9244a12d734ac4660cb47087db211094fbe64c5f5fd302b735c024",
    "verdict": "pass",
    "criteria_replaced": [],
    "criteria_addressed": [
      "AC-UI-MARKDOWN-MATH-001.1",
      "AC-UI-MARKDOWN-MATH-002.1",
      "AC-UI-MARKDOWN-MATH-002.2",
      "AC-UI-MARKDOWN-MATH-002.3",
      "AC-UI-MARKDOWN-MATH-002.5",
      "AC-UI-MARKDOWN-MATH-002.6"
    ],
    "observed": "Full outcome, UI review, evidence, and hashes are preserved in the byte-for-byte Results archive.",
    "resolution": "See the complete archived attempt record.",
    "evidence": [
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-33/full-results-before-compaction-attempt-19.json"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-33/full-results-before-compaction-attempt-19.json": "1aa15bd3515fa87cf2e9590123ba94eae825519680481afd63ad40e88c606e51"
    }
  },
  {
    "id": "formatted-currency",
    "attempt": 18,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "6affac9a1054a7fe4120702820912f83391db2b62f3fa510ffed9ff83c276980",
    "verdict": "pass",
    "criteria_replaced": [],
    "criteria_addressed": [
      "AC-UI-MARKDOWN-MATH-001.1",
      "AC-UI-MARKDOWN-MATH-001.3",
      "AC-UI-MARKDOWN-MATH-001.6",
      "AC-UI-MARKDOWN-MATH-002.4",
      "AC-UI-MARKDOWN-MATH-002.6"
    ],
    "observed": "Full outcome, UI review, evidence, and hashes are preserved in the byte-for-byte Results archive.",
    "resolution": "See the complete archived attempt record.",
    "evidence": [
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-33/full-results-before-compaction-attempt-19.json"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-33/full-results-before-compaction-attempt-19.json": "1aa15bd3515fa87cf2e9590123ba94eae825519680481afd63ad40e88c606e51"
    }
  },
  {
    "id": "math-syntax-compatibility",
    "attempt": 18,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "6affac9a1054a7fe4120702820912f83391db2b62f3fa510ffed9ff83c276980",
    "verdict": "pass",
    "criteria_replaced": [],
    "criteria_addressed": [
      "AC-UI-MARKDOWN-MATH-001.1",
      "AC-UI-MARKDOWN-MATH-001.2",
      "AC-UI-MARKDOWN-MATH-002.1",
      "AC-UI-MARKDOWN-MATH-002.2",
      "AC-UI-MARKDOWN-MATH-002.3"
    ],
    "observed": "Full outcome, UI review, evidence, and hashes are preserved in the byte-for-byte Results archive.",
    "resolution": "See the complete archived attempt record.",
    "evidence": [
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-33/full-results-before-compaction-attempt-19.json"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-33/full-results-before-compaction-attempt-19.json": "1aa15bd3515fa87cf2e9590123ba94eae825519680481afd63ad40e88c606e51"
    }
  },
  {
    "id": "source-range-compatibility",
    "attempt": 18,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "6affac9a1054a7fe4120702820912f83391db2b62f3fa510ffed9ff83c276980",
    "verdict": "pass",
    "criteria_replaced": [],
    "criteria_addressed": [
      "AC-UI-MARKDOWN-MATH-001.1",
      "AC-UI-MARKDOWN-MATH-002.1",
      "AC-UI-MARKDOWN-MATH-002.2",
      "AC-UI-MARKDOWN-MATH-002.3",
      "AC-UI-MARKDOWN-MATH-002.5",
      "AC-UI-MARKDOWN-MATH-002.6"
    ],
    "observed": "Full outcome, UI review, evidence, and hashes are preserved in the byte-for-byte Results archive.",
    "resolution": "See the complete archived attempt record.",
    "evidence": [
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-33/full-results-before-compaction-attempt-19.json"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-33/full-results-before-compaction-attempt-19.json": "1aa15bd3515fa87cf2e9590123ba94eae825519680481afd63ad40e88c606e51"
    }
  },
  {
    "id": "formatted-currency",
    "attempt": 19,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "571f4154d28f9c8c696288e46160da955d93202cf4e0fcecf1e3cc662c8198a0",
    "verdict": "pass",
    "criteria_replaced": [],
    "criteria_addressed": [
      "AC-UI-MARKDOWN-MATH-001.1",
      "AC-UI-MARKDOWN-MATH-001.3",
      "AC-UI-MARKDOWN-MATH-001.6",
      "AC-UI-MARKDOWN-MATH-002.4",
      "AC-UI-MARKDOWN-MATH-002.6"
    ],
    "observed": "Full outcome, UI review, evidence, and hashes are preserved in the byte-for-byte Results archive.",
    "resolution": "See the complete archived attempt record.",
    "evidence": [
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-33/full-results-before-compaction-attempt-19.json"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-33/full-results-before-compaction-attempt-19.json": "1aa15bd3515fa87cf2e9590123ba94eae825519680481afd63ad40e88c606e51"
    }
  },
  {
    "id": "math-syntax-compatibility",
    "attempt": 19,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "571f4154d28f9c8c696288e46160da955d93202cf4e0fcecf1e3cc662c8198a0",
    "verdict": "pass",
    "criteria_replaced": [],
    "criteria_addressed": [
      "AC-UI-MARKDOWN-MATH-001.1",
      "AC-UI-MARKDOWN-MATH-001.2",
      "AC-UI-MARKDOWN-MATH-002.1",
      "AC-UI-MARKDOWN-MATH-002.2",
      "AC-UI-MARKDOWN-MATH-002.3"
    ],
    "observed": "Full outcome, UI review, evidence, and hashes are preserved in the byte-for-byte Results archive.",
    "resolution": "See the complete archived attempt record.",
    "evidence": [
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-33/full-results-before-compaction-attempt-19.json"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-33/full-results-before-compaction-attempt-19.json": "1aa15bd3515fa87cf2e9590123ba94eae825519680481afd63ad40e88c606e51"
    }
  },
  {
    "id": "source-range-compatibility",
    "attempt": 19,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "571f4154d28f9c8c696288e46160da955d93202cf4e0fcecf1e3cc662c8198a0",
    "verdict": "pass",
    "criteria_replaced": [],
    "criteria_addressed": [
      "AC-UI-MARKDOWN-MATH-001.1",
      "AC-UI-MARKDOWN-MATH-002.1",
      "AC-UI-MARKDOWN-MATH-002.2",
      "AC-UI-MARKDOWN-MATH-002.3",
      "AC-UI-MARKDOWN-MATH-002.5",
      "AC-UI-MARKDOWN-MATH-002.6"
    ],
    "observed": "Full outcome, UI review, evidence, and hashes are preserved in the byte-for-byte Results archive.",
    "resolution": "See the complete archived attempt record.",
    "evidence": [
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-33/full-results-before-compaction-attempt-19.json"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-33/full-results-before-compaction-attempt-19.json": "1aa15bd3515fa87cf2e9590123ba94eae825519680481afd63ad40e88c606e51"
    }
  },
  {
    "id": "formatted-currency",
    "attempt": 20,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "14177b5f87075f58931860eb47380034e7a10c3635576353f013435df5c64a74",
    "verdict": "pass",
    "criteria_replaced": [],
    "criteria_addressed": [
      "AC-UI-MARKDOWN-MATH-001.1",
      "AC-UI-MARKDOWN-MATH-001.3",
      "AC-UI-MARKDOWN-MATH-001.6",
      "AC-UI-MARKDOWN-MATH-002.4",
      "AC-UI-MARKDOWN-MATH-002.6"
    ],
    "observed": "Full attempt 20 observations, commands, captures, hashes, and prior reviewer evidence are preserved byte-for-byte in the referenced Results archive.",
    "resolution": "See the preserved attempt 20 record in the archive; current corrections are recorded in attempt 21.",
    "evidence": [
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-34/full-results-through-attempt-20.json"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-34/full-results-through-attempt-20.json": "0b78b8785de8b64f23ab3958cde6ceed0e188766cfeddf3c734b6c6149ee3b60"
    },
    "review_state": "Independent Review remains open; current evidence is being returned to the same reviewer."
  },
  {
    "id": "math-syntax-compatibility",
    "attempt": 20,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "14177b5f87075f58931860eb47380034e7a10c3635576353f013435df5c64a74",
    "verdict": "pass",
    "criteria_replaced": [],
    "criteria_addressed": [
      "AC-UI-MARKDOWN-MATH-001.1",
      "AC-UI-MARKDOWN-MATH-001.2",
      "AC-UI-MARKDOWN-MATH-002.1",
      "AC-UI-MARKDOWN-MATH-002.2",
      "AC-UI-MARKDOWN-MATH-002.3",
      "AC-UI-MARKDOWN-MATH-002.5",
      "AC-UI-MARKDOWN-MATH-002.6"
    ],
    "observed": "Full attempt 20 observations, commands, captures, hashes, and prior reviewer evidence are preserved byte-for-byte in the referenced Results archive.",
    "resolution": "See the preserved attempt 20 record in the archive; current corrections are recorded in attempt 21.",
    "evidence": [
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-34/full-results-through-attempt-20.json"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-34/full-results-through-attempt-20.json": "0b78b8785de8b64f23ab3958cde6ceed0e188766cfeddf3c734b6c6149ee3b60"
    },
    "review_state": "Independent Review remains open; current evidence is being returned to the same reviewer."
  },
  {
    "id": "source-range-compatibility",
    "attempt": 20,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "14177b5f87075f58931860eb47380034e7a10c3635576353f013435df5c64a74",
    "verdict": "pass",
    "criteria_replaced": [],
    "criteria_addressed": [
      "AC-UI-MARKDOWN-MATH-001.1",
      "AC-UI-MARKDOWN-MATH-002.1",
      "AC-UI-MARKDOWN-MATH-002.2",
      "AC-UI-MARKDOWN-MATH-002.3",
      "AC-UI-MARKDOWN-MATH-002.5",
      "AC-UI-MARKDOWN-MATH-002.6"
    ],
    "observed": "Full attempt 20 observations, commands, captures, hashes, and prior reviewer evidence are preserved byte-for-byte in the referenced Results archive.",
    "resolution": "See the preserved attempt 20 record in the archive; current corrections are recorded in attempt 21.",
    "evidence": [
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-34/full-results-through-attempt-20.json"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-34/full-results-through-attempt-20.json": "0b78b8785de8b64f23ab3958cde6ceed0e188766cfeddf3c734b6c6149ee3b60"
    },
    "review_state": "Independent Review remains open; current evidence is being returned to the same reviewer."
  },
  {
    "id": "formatted-currency",
    "attempt": 21,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "f2a309c402e7782680cafb19b1440df88ce72df55d1fbff82fa41f8ba80f8f29",
    "verdict": "pass",
    "criteria_replaced": [],
    "criteria_addressed": [
      "AC-UI-MARKDOWN-MATH-001.1",
      "AC-UI-MARKDOWN-MATH-002.1",
      "AC-UI-MARKDOWN-MATH-002.2",
      "AC-UI-MARKDOWN-MATH-002.3",
      "AC-UI-MARKDOWN-MATH-002.5",
      "AC-UI-MARKDOWN-MATH-002.6"
    ],
    "observed": "Current renderer replay passes 6/6 cases. The focused suite passes 206 tests, desktop Chromium passes 3/3, and phone browser emulation passes 2/2. All four current captures were inspected. Plan validation, plan next, and implementation handoff pass with no evidence gaps.",
    "resolution": "The lookahead validates prospective math through the shared eligibility guard before skipping it, so a later rejected currency pair cannot hide the outer prose close.",
    "evidence": [
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-34/verification-summary-attempt-21.md",
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-34/current-source-probe.jsonl",
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-34/desktop-e2e-attempt-21.log",
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-34/mobile-e2e-attempt-21.log",
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-34/desktop-pr-assets/manifest.json",
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-34/desktop-pr-assets/markdown-math-chat-light--currency-light-chat.png",
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-34/desktop-pr-assets/markdown-math-chat-dark--currency-dark-chat.png",
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-34/desktop-pr-assets/markdown-math-desktop-preview--currency-desktop-preview.png",
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-34/mobile-pr-assets/manifest.json",
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-34/mobile-pr-assets/mobile-markdown-math-phone-chat--currency-phone-chat.png",
      "apps/web/e2e/tests/chat/markdown-math.spec.ts",
      "apps/web/e2e/tests/chat/mobile-markdown-math.spec.ts",
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-34/plan-next-attempt21.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-34/verification-summary-attempt-21.md": "6f000809358215216e04ea3cdef653708a95acc356e72d4c464f2c91bf62fafb",
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-34/current-source-probe.jsonl": "a8afe7747fd6ec0697772737d717a62e32d924ee06eff31ff0a232af640e04c2",
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-34/desktop-e2e-attempt-21.log": "59092b8a871f1abc4a4944569be4bb9b886890267735dd0e07b0659c578b668b",
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-34/mobile-e2e-attempt-21.log": "96433b9c5e0ddff56e0cde22a9189a3e639867e72e2aaf085d4d0bddf56f5a9f",
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-34/desktop-pr-assets/manifest.json": "434a69538d9146e191bf9a9f92456164fbe1bb01092e39155b6c7a6f286b5f9b",
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-34/desktop-pr-assets/markdown-math-chat-light--currency-light-chat.png": "d002df6099ae683ad2497db623432fa475f4fe0228f137e946c29071bfee0498",
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-34/desktop-pr-assets/markdown-math-chat-dark--currency-dark-chat.png": "ed6d83991c0b9978a1917733b039ae661057b37c213213b20531f8680ccf5f01",
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-34/desktop-pr-assets/markdown-math-desktop-preview--currency-desktop-preview.png": "dc526d1318d98770b8f144f6ac1f003b9dfedbf172d3f8b82f5724f1b120b116",
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-34/mobile-pr-assets/manifest.json": "b90b2da972e55553cde1ec9b8b69dc7b5d9893c804bdb9c426684ee893ebd7c8",
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-34/mobile-pr-assets/mobile-markdown-math-phone-chat--currency-phone-chat.png": "57ad8da2a0843147d3945506f54b5c3bb617ee33420d04d5a8287c2808a7f334",
      "apps/web/e2e/tests/chat/markdown-math.spec.ts": "e8f7a3f57f70a20bc569238ee0acfb25ee50d95026bf2d87e76d11a84d6203e4",
      "apps/web/e2e/tests/chat/mobile-markdown-math.spec.ts": "1000d5b6a7c2411889c3ef1c7ee9b2dd9b6f5098a5f95189982182e9a06b7b2d",
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-34/plan-next-attempt21.log": "30fc8c5c35ce0df374b7005e06489c4e236ba80a16764b9fb3d8b8a4bbb6723d"
    },
    "review": {
      "desktop/chat": {
        "capture": "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-34/desktop-pr-assets/markdown-math-chat-light--currency-light-chat.png",
        "simplicity_verdict": "pass",
        "simplicity": "No new controls or choices were added.",
        "visual_verdict": "pass",
        "visual": "Prices, formulas, links, code, transcript, composer and Done action remain readable or available."
      },
      "phone/chat": {
        "capture": "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-34/mobile-pr-assets/mobile-markdown-math-phone-chat--currency-phone-chat.png",
        "simplicity_verdict": "pass",
        "simplicity": "Mobile chat and composer are unchanged.",
        "visual_verdict": "pass",
        "visual": "Prices, formulas, links and code fit the existing scroll region; composer and Done remain reachable. Pixel 5 is browser emulation."
      },
      "desktop/file-preview": {
        "capture": "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-34/desktop-pr-assets/markdown-math-desktop-preview--currency-desktop-preview.png",
        "simplicity_verdict": "pass",
        "simplicity": "Existing preview controls are unchanged.",
        "visual_verdict": "pass",
        "visual": "Preview prose and formulas remain readable with existing safety behavior."
      }
    },
    "review_state": "Independent Review remains open; current evidence is being returned to the same reviewer."
  },
  {
    "id": "math-syntax-compatibility",
    "attempt": 21,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "f2a309c402e7782680cafb19b1440df88ce72df55d1fbff82fa41f8ba80f8f29",
    "verdict": "pass",
    "criteria_replaced": [],
    "criteria_addressed": [
      "AC-UI-MARKDOWN-MATH-001.1",
      "AC-UI-MARKDOWN-MATH-002.1",
      "AC-UI-MARKDOWN-MATH-002.2",
      "AC-UI-MARKDOWN-MATH-002.3",
      "AC-UI-MARKDOWN-MATH-002.5",
      "AC-UI-MARKDOWN-MATH-002.6"
    ],
    "observed": "Both exact later-price reports preserve the complete /reports/%5Blatest%5D$ link with no false math. Single-price, spelled-out amount, angle-destination and genuine interval controls match the base; the interval formulas retain source 2 [f](0,1] and [0,1).",
    "resolution": "Rejected later dollar ranges resume in the prose/link scanner; accepted native math ranges remain atomic during lookahead.",
    "evidence": [
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-34/current-source-probe.jsonl",
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-34/red-attempt-21.log",
      "/root/.cache/kdev-control/runs/markdown-currency-literals/review-nwnodooa/returned-5a9140a3/prices-around-prose-close-probe.jsonl",
      "apps/web/lib/markdown/remark-math-compat.test.ts",
      "apps/web/components/shared/markdown-math-renderers-prose-boundary.test.tsx"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-34/current-source-probe.jsonl": "a8afe7747fd6ec0697772737d717a62e32d924ee06eff31ff0a232af640e04c2",
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-34/red-attempt-21.log": "1c8190f292de7306b5fb2ebf27a8e8ade212d257cb2b284acb0422d55fc43f67",
      "/root/.cache/kdev-control/runs/markdown-currency-literals/review-nwnodooa/returned-5a9140a3/prices-around-prose-close-probe.jsonl": "a9b039cb6fee5af187adde7563520dcc1ec42b1472f17e16d4329f84a246dd4a",
      "apps/web/lib/markdown/remark-math-compat.test.ts": "8992898c815c772bedc8e2e43ddc6c912d255226c5f4eb09bdbde1493eed2bf0",
      "apps/web/components/shared/markdown-math-renderers-prose-boundary.test.tsx": "5bcdff3fc5eb9e5ecdb59f080e0148af69e1c243a92af1a95e58264219cfe681"
    },
    "review_state": "Independent Review remains open; current evidence is being returned to the same reviewer."
  },
  {
    "id": "source-range-compatibility",
    "attempt": 21,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "f2a309c402e7782680cafb19b1440df88ce72df55d1fbff82fa41f8ba80f8f29",
    "verdict": "pass",
    "criteria_replaced": [],
    "criteria_addressed": [
      "AC-UI-MARKDOWN-MATH-001.1",
      "AC-UI-MARKDOWN-MATH-002.1",
      "AC-UI-MARKDOWN-MATH-002.2",
      "AC-UI-MARKDOWN-MATH-002.3",
      "AC-UI-MARKDOWN-MATH-002.5",
      "AC-UI-MARKDOWN-MATH-002.6"
    ],
    "observed": "All six focused test files pass (206 tests), including task-mention protection and exact shared source ranges. Task mention parser and Markdown renderer continue to share the guarded tokenizer.",
    "resolution": "The retry lookahead uses the same math eligibility predicate without recursive interpretation, preserving the shared parser boundary.",
    "evidence": [
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-34/green-focused-attempt-21.log",
      "apps/web/lib/tasks/task-mention-markdown.test.ts",
      "apps/web/lib/markdown/remark-math-compat-tokenizer.ts"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-34/green-focused-attempt-21.log": "d34ef0249f159f393ccaf67b05bea368b064a51b127d2c452f8b0e26d1040a05",
      "apps/web/lib/tasks/task-mention-markdown.test.ts": "98cfb5fab60a75465999e6eafc06b0ab6e9c48eae7d802420482760956335b96",
      "apps/web/lib/markdown/remark-math-compat-tokenizer.ts": "3ac35691ccec9f520f50d1934f88cb5422f57f0cf458cabd0d1b48a6724aaf6a"
    },
    "review_state": "Independent Review remains open; current evidence is being returned to the same reviewer."
  }
]
```

## Resume

```json
{
  "progress": "Attempt 21 corrects the current independent Review finding. The shared lookahead applies the same inline-math eligibility check before skipping later dollar ranges, preserving both the ordinary and padded currency/link cases and the genuine interval-math control. Same-dependency renderer replay passes 6/6; the focused suite passes 206 tests; desktop Chromium passes 3/3 and phone browser emulation passes 2/2. Typecheck, lint, formatting, specification, public-document, and implementation package checks pass. Package validation and next report complete with no evidence gaps; the implementation handoff is complete on the reviewed base. No acceptance criterion was replaced.",
  "files": [
    "apps/web/components/shared/markdown-components.tsx",
    "apps/web/components/shared/markdown-math-renderers.test.tsx",
    "apps/web/components/shared/markdown-math-renderers-prose-boundary.test.tsx",
    "apps/web/e2e/tests/chat/markdown-math.spec.ts",
    "apps/web/e2e/tests/chat/mobile-markdown-math.spec.ts",
    "apps/web/lib/markdown/remark-math-compat-currency-boundary-cases.ts",
    "apps/web/lib/markdown/remark-math-compat-currency-prose-link-cases.ts",
    "apps/web/lib/markdown/remark-math-compat-link-probe.ts",
    "apps/web/lib/markdown/remark-math-compat-prose-context.ts",
    "apps/web/lib/markdown/remark-math-compat-tokenizer.ts",
    "apps/web/lib/markdown/remark-math-compat.test.ts",
    "apps/web/lib/markdown/remark-math-compat.ts",
    "apps/web/lib/tasks/task-mention-markdown.test.ts",
    "apps/web/lib/tasks/task-mention-markdown.ts",
    "docs/plans/markdown-currency-literals/plan.md",
    "docs/plans/markdown-currency-literals/task-01-preserve-markdown-currency.md",
    "docs/public/sessions-and-review.md",
    "docs/specs/ui/requirements/markdown-math.md",
    "docs/specs/ui/system-design/markdown-math.md"
  ],
  "evidence": [
    "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-34/verification-summary-attempt-21.md",
    "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-34/current-source-probe.jsonl",
    "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-34/red-attempt-21.log",
    "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-34/green-focused-attempt-21.log",
    "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-34/desktop-e2e-attempt-21.log",
    "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-34/desktop-e2e-attempt-21-full.log",
    "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-34/mobile-e2e-attempt-21.log",
    "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-34/mobile-e2e-attempt-21-full.log",
    "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-34/typecheck-attempt21.log",
    "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-34/lint-attempt21.log",
    "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-34/oxlint-attempt21.log",
    "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-34/prettier-attempt21.log",
    "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-34/spec-validation-final.log",
    "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-34/spec-lint-final.log",
    "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-34/public-doc-tests-final.log",
    "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-34/public-doc-validation-final.log",
    "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-34/docs-prettier-check-final.log",
    "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-34/diff-check-final.log",
    "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-34/desktop-pr-assets/manifest.json",
    "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-34/desktop-pr-assets/markdown-math-chat-light--currency-light-chat.png",
    "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-34/desktop-pr-assets/markdown-math-chat-dark--currency-dark-chat.png",
    "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-34/desktop-pr-assets/markdown-math-desktop-preview--currency-desktop-preview.png",
    "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-34/mobile-pr-assets/manifest.json",
    "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-34/mobile-pr-assets/mobile-markdown-math-phone-chat--currency-phone-chat.png",
    "/root/.cache/kdev-control/runs/markdown-currency-literals/review-nwnodooa/returned-5a9140a3/prices-around-prose-close-probe.jsonl",
    "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-34/plan-validation-attempt21.log",
    "/root/.cache/kdev-control/runs/markdown-currency-literals/attempt-34/plan-next-attempt21.log"
  ],
  "remaining": "Independent Review recheck by session 9bd706dc-e265-47dc-b81d-d40fa10b8abd. Pixel 5 checks are browser emulation; PR delivery remains a later phase.",
  "next": "Return current-source evidence and the completed implementation package to the same reviewer. Keep Review open."
}
```
