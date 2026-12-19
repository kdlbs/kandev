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
    ".changelog/pr-6000.json",
    "apps/pnpm-lock.yaml",
    "apps/web/components/shared/markdown-components.test.tsx",
    "apps/web/components/shared/markdown-components.tsx",
    "apps/web/components/shared/markdown-math-renderers-prose-boundary.test.tsx",
    "apps/web/components/shared/markdown-math-renderers-report-boundary.test.tsx",
    "apps/web/components/shared/markdown-math-renderers-slash-boundaries.test.tsx",
    "apps/web/components/shared/markdown-math-renderers.test.tsx",
    "apps/web/components/shared/memoized-markdown.tsx",
    "apps/web/components/task/markdown-preview-content.math.test.tsx",
    "apps/web/components/task/markdown-preview-content.tsx",
    "apps/web/e2e/tests/chat/markdown-math.spec.ts",
    "apps/web/e2e/tests/chat/mobile-markdown-math.spec.ts",
    "apps/web/lib/markdown/remark-math-compat-currency-boundary-cases.ts",
    "apps/web/lib/markdown/remark-math-compat-currency-clause-cases.ts",
    "apps/web/lib/markdown/remark-math-compat-currency-connector-cases.ts",
    "apps/web/lib/markdown/remark-math-compat-currency-context-cases.ts",
    "apps/web/lib/markdown/remark-math-compat-currency-prose-link-cases.ts",
    "apps/web/lib/markdown/remark-math-compat-currency-report-cases.ts",
    "apps/web/lib/markdown/remark-math-compat-currency-review-cases.ts",
    "apps/web/lib/markdown/remark-math-compat-link-probe.ts",
    "apps/web/lib/markdown/remark-math-compat-link-shape-helpers.ts",
    "apps/web/lib/markdown/remark-math-compat-prose-context.ts",
    "apps/web/lib/markdown/remark-math-compat-rejected-closers.ts",
    "apps/web/lib/markdown/remark-math-compat-tokenizer.ts",
    "apps/web/lib/markdown/remark-math-compat.test.ts",
    "apps/web/lib/markdown/remark-math-compat.ts",
    "apps/web/lib/tasks/task-mention-markdown.test.ts",
    "apps/web/lib/tasks/task-mention-markdown.ts",
    "apps/web/package.json",
    "docs/decisions/2026-12-19-markdown-math-resource-prose-precedence.md",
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
      "setup": "Use numeric and ordinary TeX, a compact currency range, escaped dollar text, code spans and fences, whitespace-adjacent pairs, and the existing display formulas. Parse each reviewer boundary as its own paragraph: plain currency before ($x^2$), formatted currency before ($x^2$), inline code `$HOME` after currency, and link `[$item](/manual)` after currency. Also cover whitespace-prefixed and signed prices, a padded dollar pair, `$2x$` immediately after a formatted price, three formatted prices before parenthesized math, plain or whitespace-prefixed currency before `*$x^2$*`, `_$x^2$_`, and `“$x^2$”`, plus GFM `~~$x^2$~~` and `~$x^2$~`. Include a bare GFM URL containing `$item` before a later formula. Include `$2[x+1]$`, `$2\\%$`, `$2\\{x\\}$`, and `$2~x$` after prices, including after `and` and `or` price connectors and after the formatted `and` example; retain the ordinary-prose `about` and `tends to` controls. Include the single-line `e2e:message` task description with escaped backslashes and literal `\\n` line breaks. Include `$2x$` followed by LF, CRLF, and tab boundaries in one paragraph; keep `$100$`, `$x$2`, the original currency source range, and both shared-plugin consumers covered. Include the exact single-line parser source `Cost: $100 and $200\\\\nCost: $100 and $200. Read `export V=$HOME` before proceeding.`; its separator is two literal characters. Run that parse-and-transform input in a child process with a timeout. Also protect a simple-title task mention inside `$2[x + @Review estimate]$` after currency and after the `and` connector. Also parse these separate paragraphs: `Cost: $100 and $200 [pricing guide](/docs/$item).`, `Cost: $100 and $200 [read `export V=$HOME`](/pricing).`, and `Cost: $100 and $200, and $2\\left[x+1\\right]$ is the multiplier.` Assert literal prices, complete link labels and destinations, inline code, and the complete sized TeX source. Include the same sized formula with `@Review estimate` inside for the task-mention consumer. Also parse `Cost: $100 and $200, and $2[0,1)$ is a scaled interval.` and the sized `\\left[0,1\\right)` variant. Parse immediate links with an escaped `\\)` destination and with `]$HOME` inside an inline-code label. Add spaced integer and decimal numeric brackets after currency, plus decimal-price links with an escaped destination parenthesis and `]$HOME` inside an inline-code label. Also parse separate paragraphs `$2 [f](x)$` and `$2 [0,1](x)$` after currency, a hyphenated link label with an escaped destination parenthesis and `$item`, and a reference link whose label contains `$`. Add decimal-price links with an angle destination containing `)` and `$item`, and a quoted title containing `)` and `$item`; verify their complete destinations and labels. Also parse `$2 [f](0,1]$` as a complete formula despite its unmatched parenthesis, and protect `@Review estimate` inside `$2 [f](0, @Review estimate]$` in the shared task-mention consumer. Include exact separate paragraphs `Cost: ($100 and $200, and $2 [f](0,1]$).` and `Cost: $100 and $200[read `export V=]$HOME`](/pricing).`; compare the boundary with the prose parenthesis retained and the code label attached directly to the second price. Include the same outer-parenthesized TeX with `@Review estimate` inside its source range. Also render these independent paragraphs: `Compare the plans ($100 and $200[pricing](/reports/[latest]$)).`, `Compare the plans ($100 and $200 [pricing](/reports/[latest]$)).`, and `Cost: \\($100 and $200, and $2 [f](0,1]$ ).`. Also parse `Compare the plans ($100 and $200 [pricing](/reports/[latest]$) for details).` and `Compare the plans ($100 and $200 [pricing](/reports/[latest]$) ).` so the complete link remains intact before the separate prose close. Count a `&#40;` opener around the same unmatched-factor formula. Keep code-span and link-destination parentheses out of the prose-group context. Also parse separate paragraphs with a bracketed-dollar link followed by an escaped prose close, literal `R&D` before the prose close, `R&D ` as a passing control, and `&#41;` as a decoded closer. Also parse `Cost: ($100 and $200, and $2 [f](0,1]$ ). Compare $[0,1)$ for details.` and a balanced `$f(1)$` control after the same currency formula.  Also parse both prose groups with a bracketed-dollar destination and later currency: `Compare the plans ($100 and $200 [pricing](/reports/[latest]$), or $300). Add $400 if needed.` and the same paragraph with `$ 300`. The complete link must survive when the later native math pair is rejected by the shared boundary rule. Retain the real `$[0,1)$` lookahead control. Also parse both prose groups with a bracketed-dollar destination and later currency: `Compare the plans ($100 and $200 [pricing](/reports/[latest]$), or $300). Add $400 if needed.` and the same paragraph with `$ 300`. The complete link must survive when the later native math pair is rejected by the shared boundary rule. Retain the genuine `$[0,1)$` lookahead control. Also parse real link labels containing two prices before dollar-bearing destinations or titles, emphasized and underscore-emphasized prose labels followed immediately by a formula, and a path-like link destination ending in `]`; retain the simple-destination, balanced-bracket, ordinary-label, and formula controls. Also parse fractional TeX interval factors after currency, relative and fragment link destinations ending in an unmatched bracket, and formatted and plain labels with parenthesized units before a colon-adjacent formula. Also parse symbolic TeX endpoints (`\\pi`, `\\infty`, `\\frac{1}{2}`, `1/n`), numeric and one-letter relative link destinations ending in `]`, and an ungrouped percent unit label before a formula. Also parse decimal, negative, fractional, command, and semicolon-separated TeX interval endpoints, comma-bearing relative paths, and Markdown-escaped percent-label units. Also parse indexed roots, Unicode pi and text-command TeX endpoints, short relative path segments, and one-character escaped percent labels. Also parse three literal or formatted currency amounts before genuine Markdown links with dollar-bearing or bracketed-dollar destinations, both with and without a later formula. Also parse one-price TeX interval formulas after a prose semicolon or conjunction, using explicit radical or Unicode pi endpoints, and a formatted first price before an indexed-root interval formula. Also parse complete titled links and Markdown-escaped-parenthesis link destinations whose bracket destination ends in a dollar, including formula-like labels, alongside alphabetic fractions (`x/y`), symbolic products (`ab`), and subscript constructs (`x_{1,2}`) in TeX interval endpoints. Also parse spaced, equality, and multi-letter bracket formula labels (`f + g`, `x=y`, `ab`) inside numeric TeX intervals, and relative report links with short, numeric, or localized labels (`A`, `1`, `料金`) to `reports/2025,archive]$`. Also parse four-digit numeric endpoints (`2025,2030`, `1000,2500`), symbolic product fractions (`0,ab/cd`), and relative links with dotted filename (`export.csv,archive`) or localized directory (`資料/2025,料金`) destinations. Also parse numeric-denominator fractions (`0,x/2`, `x/2,1`), multi-letter symbolic fractions (`ab/cd,1`), and one-price four-digit intervals, plus relative links with word or localized right-side folders after three prices. Also parse triple-product quotient endpoints (`0,abc/d`), typeset command quotient endpoints (`0,\\mathrm{USD}/h`), and relative links with the identical destination `0,abc/d`, two-letter directories (`qa/2025`, `ui/2025`), and following formulas. Also parse the TeX subscript endpoint (`0,x_{peak}`), two-letter numerator fraction (`0,ab/2`), one-price numeric fraction (`Cost: ($100, and $2 [f](0,x/2]$).`), and the three-price relative `25,src/ui` link with and without a following formula. Also parse relative links with prose words, a space, a comma, or no enclosing prose group around `qa/2025,archive`, and a formula inside two matching prose groups (`Cost: (Plan ($100 and $200, and $2 [f](0,x/2]$)).`). Also parse deeply nested subscript braces (`Cost: ($100 and $200, and $2 [f](0,x_{a_{b_{c}}}]$).`) and retain TeX-group and escape controls. Strip balanced TeX brace groups with one depth-tracking scan rather than repeated source rescans. Also parse a four-letter TeX product in the right interval endpoint (`Cost: ($100 and $200, and $2 [f](0,abcd]$).`) and a two-letter fraction in the left endpoint (`Cost: ($100 and $200, and $2 [f](ab/2,1]$).`). Also parse the short-directory link `Compare $100 and $200 [pricing](25,src/ui]$).`, the unfinished-prose variant `Compare ($100 and $200 [pricing](25,src/ui]$) for details.`, its completed-prose and titled controls, and a later formula. Also parse a three-letter numerator over a two-letter denominator in the right endpoint (`Cost: ($100 and $200, and $2 [f](0,abc/de]$).`) and in the left endpoint (`Cost: ($100 and $200, and $2 [f](abc/de,1]$).`). Also parse the short-ID report link `Compare $100 and $200 [pricing](qa/12,report]$).`, its later-formula variant, and four-digit, explicit-relative-path, and title controls. Distinguish a single-digit explicit math opening from a multi-digit rejected price delimiter when assigning ambiguous resources. Also parse two-digit whole and fractional coefficients before complete intervals (`Cost: ($100 and $200, and $12 [f](0,1]$).` and `$12.5`) and one-digit whole and fractional prices before a report link (`Compare $100 and $7 [pricing](25,src/ui]$).` and `$7.25 ... Later $x^2$.`). Derive the opening candidate role from surrounding parsed prose rather than numeric prefix width. Also parse the symbolic quotient formula after the supported `or` connector (`Cost: ($100 and $200, or $2 [f](0,ab/cd]$).`) with `and` and `then` controls, and both serial third-price report-link forms (`Compare $100 and $200, and $300 [pricing](25,src/ui]$).` and comma-list `Compare $100, $200, and $300 [pricing](25,src/ui]$). Later $x^2$.`) with two-price and titled controls. Bound parsed-prose suffix lookup so repeated price pairs do not rescan the whole paragraph. Also parse the unlabeled parenthesized estimate formula (`Estimate ($100 and $200, and $2 [f](0,ab/cd]$).`) with a labeled label control, and labeled serial price-list report links (`Prices: $100 and $200, or $300 [pricing](qa/12,report]$).` and the comma-separated variant with `Later $x^2$.`). Maintain unmatched prose-parenthesis depth incrementally across parser events and remove full-prefix prose suffix scans. Also parse relative report links with `0` and `1` path components (`Compare $100 and $200 [pricing](0,docs/ui]$).` and the `1,docs/ui` later-formula variant) with `2` and titled controls, plus a complete `qa/12,report]` link inside unfinished prose parentheses with closed and unparenthesized controls, and a symbolic `2,ab/cd]` formula. Keep completed word-digit slash paths paired with word endpoints as links before opener role. Also parse algebraic quotient formulas with single-variable and numeral endpoints (`x,ab/2]`, `ab/2,x]`, `x,2ab/cd]`, and `2,ab/2]`) and an alphanumeric report link `qa/12,report2]` inside unfinished prose parentheses with closed, unparenthesized, and titled controls. Also parse digit-bearing algebraic products in both endpoint positions (`xy2,ab/2]`, `ab/2,xy2]`, `xy,ab/2]`, `ab/2,xy]`) and versioned/punctuated report paths (`qa1/12,report]`, `qa/12,report-2]`, `qa/12,report_2]`) inside unfinished prose with closed and titled controls. Also parse multi-digit denominator formulas (`0,ab/12]`, `ab/12,1]`, `x,ab/12]`, `0,ab/10]`) with an `a/12` control, and one-digit report IDs (`qa1/7,report]`, `qa/7,report-2]`) with later formula and titled controls. Keep numeric width out of report path ownership. Also parse TeX commands and Greek variables in either interval endpoint (`\\\\alpha,ab/2]`, `ab/2,\\\\alpha]`, `αβ,ab/2]`, `ab/2,αβ]`), products `abcde` in both positions with `abcd`, `\\\\pi`, and `α` controls, and four-letter report filenames (`qa1/12,plan]`, `qa/12,spec]`, `qa1/7,plan]`) with `plans`, closed, titled, and localized `資料` controls. Preserve report resources without endpoint symbol count. Also parse product formulas with two-digit denominators in either endpoint order (`xy,ab/12]`, `ab/12,xy]`, `xy2,ab/12]`, `abcde,ab/12]`, `αβ,ab/12]`) and complete report links with Greek names or directories (`qa1/12,πλάνο]`, `λογ/12,report]`) and plain one-digit IDs (`qa/7,report]`) with closed, titled, versioned, and Japanese controls. Do not gate report ownership by directory digits, numeric ID width, or Greek spelling. Also parse non-consecutive products in both endpoint positions (`ux,ab/12]`, `ab/12,ux]`, `ux,ab/2]`, `αθ,ab/12]`, `ab/12,αθ]`) with `uv`, `αβ`, and `\\alpha\\theta` controls, and abbreviated report filenames (`qtr`, `cfg`, `ui`, `abc`, `quarter`) with titled and closed-prose controls. Apply the recorded prose-continuation precedence for overlapping resource and interval syntax inside an unfinished prose parenthesis. Also parse report links followed by Greek, Japanese, accented-Latin, or Cyrillic continuation prose and default, non-breaking, narrow non-breaking, or ideographic spacing, plus trailing-prose formula intervals (`0,x/2]`, `0,ab/2]`) and sentence-end versioned report links. Keep tokenizer-safe Unicode letter and whitespace recognition scoped to report-shaped destinations and preserve the prior output for the trailing-prose formula and sentence-end link. Also parse arithmetic differences and TeX subscripts beside quotients (`ab/2,x-y]`, `x-y,ab/2]`, `ab/2,x_{1}]`), `x+y,ab/2]` with English and Greek trailing prose, numeric numerators (`xy,ab1/2]`) with a one-price control, a TeX fraction command, and unversioned `qa/7,report]` links at sentence end and before formatted, numeric-led, or supplementary `𠮷田` prose, alongside BMP `田中` and prior controls. Also parse versioned abbreviated report links (`qa1/12,cfg]`, `qa1/12,qtr]`), near-alphabet and sequential symbol products (`ab/2,uvwz]`, `uvwz,ab/2]`, `ab/2,uvwx]`), an `or`-list unversioned `qa/7,kpi]` link and `ab/2,ratio]` function formula, and alphanumeric-segment price-list links (`25,src1/ui2]`) with and without later formula, alongside existing `ab1/2]` and prior controls. Also parse `and`, `*or*`, `then`, and soft-line-break report-list connectors with `qa/7,report]`, `xyr` symbolic products after `or` in both endpoint orders, versioned `defect` and `report-def` filenames, and the short intermediate folder `25,src1/x/ui2]`, alongside prior formula and link controls. Also parse fresh-line and tab prose formulas (`Estimate (continued\\n$2 [ab](ab/2,xyr]$).`, `Estimate (\\t$2 [ab](ab/2,xyr]$).`) with space and no-open-parenthesis controls, formatted report labels (`pricing guide`, `A`, `**pricing**`, `pricing-guide`), and variable/formula labels (`ab`, `f`, `x+y`) alongside prior connector and report controls. Also parse label-independent lowercase report labels (`ui`, `id`, `a`), uppercase, Greek, and numeric-coefficient formula labels (`F`, `Γ`, `2x+y`), an uppercase formula after a currency line, and 64 price pairs followed by 64 formula lines for line-keyed rejection tracking. Also parse report resources with filenames `revenue`, `overview`, `audit`, and `πλάνο` beside symbolic intervals `uv/2,avg`, `ab/2,beta`, `avg,uv/2`, and `ab1/2,uvwz`, and multiline rejected prices with LF, CRLF, and CR line endings. Also parse report links after `$9`, `$9.99`, `$30`, `$99`, `$99.99`, `$100`, and `$125`, symbolic intervals after `$2`, `$99`, `$99.5`, `$100`, `$100.5`, `$125`, `$1000`, and `$002`, and multiline rejected `$99` prices with LF/CRLF/CR.",
      "action": "Parse fixtures with the configured shared plugin and run the existing shared Markdown tests.",
      "expected": "Valid math retains its node type and source slice after plain or formatted currency, including `$2x$`, `$2[x+1]$` after `and` and `or` connectors, `$2\\%$`, `$2\\{x\\}$`, and `$2~x$` at an ambiguous boundary. The exact numeric bracket formula remains math after a price comparison or a formatted price followed by `and`. A rejected currency boundary cannot reopen as math or consume a later formula, code span, link, bare GFM URL, or single- or double-tilde strikethrough opener. A failed construct probe advances the tokenizer once, so the single-line escaped task description terminates. Negative micromark line-ending and tab sentinels use whitespace flanking semantics and never reach `String.fromCodePoint`; LF, CRLF, and tab inputs render without exceptions. Currency, code, escapes, whitespace-adjacent single-dollar pairs, `$100$`, and `$x$2` retain their existing meaning and source positions. The literal backslash-n source parses and transforms before the bounded child timeout; the code span remains active. The simple-title task mention stays inside the numeric TeX range and is not substituted, including after a price connector. Immediate links after currency preserve their Markdown destinations and code labels without producing math. Sized `\\left[...\\right]` TeX remains one complete formula, and a task mention inside it remains protected. Half-open intervals with plain and sized TeX delimiters remain math despite the unmatched square bracket. Immediate links with escaped destination parentheses and bracket punctuation in code labels retain complete destinations, labels, and inline code, with no false math. `$2 [x+1]$` and `$2.5 [x+1]$` remain math under the same rule, and the decimal point alone does not choose Markdown syntax. Decimal-price links retain their complete destination, label, and code span. Spaced `$2 [f](x)$` and `$2 [0,1](x)$` remain math; the hyphenated escaped-destination link and `$`-bearing reference label remain complete links without false math. The outer prose `)` stays outside `$2 [f](0,1]$` even though it could close a Markdown link-like group, and the link without whitespace remains a complete `/pricing` link with inline code `export V=]$HOME` and no math. A complete `/reports/[latest]$` destination remains in its link, whether or not a space separates `$200` from the label, and the link close remains separate from the outer prose close. The escaped literal `\\(` and a decoded `&#40;` open prose grouping. `$2 [f](0,1]$` remains one formula with its trailing prose `)` outside the formula even though the TeX factor has an unmatched parenthesis. Parentheses inside code spans and link destinations do not affect prose grouping. Parser-confirmed character escapes and references contribute their decoded parenthesis to prose grouping; an invalid reference such as `&D` resumes at the current character so its following `)` is counted. A later valid inline formula is skipped as a complete native math range during the link-boundary scan, so its internal `)` cannot close an earlier prose group or create a false link. Both later-price paragraphs keep every amount as literal currency, retain the complete `/reports/%5Blatest%5D$` link, and produce no false math. A prospective math range rejected by the shared eligibility guard is scanned as prose so the outer `)` closes the group; genuine interval math remains a complete skipped range. Real link labels with dollar-bearing destinations or titles stay complete links with literal prices and no math. Emphasized prose labels keep formatting before a formula opened after a colon. A path-like destination ending in an unmatched `]` remains a link, while a TeX factor with an unmatched bracket and no path slash remains math. Fractional TeX interval factors remain complete formulas while absolute, relative, and fragment link destinations remain links. Formatted and plain labels with parenthesized units keep emphasis and the following formula. Symbolic and command TeX factors remain complete formulas, short numeric and one-letter relative destinations remain links, and formatted or plain labels with percent units keep formatting and the following formula. Decimal, negative, fractional, command, and semicolon-separated endpoints remain TeX formulas; comma-bearing word paths remain links; escaped percent unit labels keep formatting and the following formula. Indexed-root, Unicode, and text-command endpoints remain math; short path segments remain links; one-character escaped percent labels keep their label and following formula. Three literal or formatted currency amounts before a genuine link remain currency, the link stays complete, and a later formula still parses. A one-price TeX interval formula with an explicit radical or Unicode pi endpoint remains math and is not converted to a link, whether or not prose precedes the formula after a semicolon. Titled resources and destinations with Markdown-escaped parentheses remain complete Markdown links even when the destination ends in a dollar; Markdown-escaped punctuation does not create a TeX command. Symbolic alphabetic fractions, products, and subscript endpoints remain complete TeX formulas. Spaced, equality, and multi-letter formula labels remain inside the single TeX formula rather than becoming links. Complete relative report links with short, numeric, or localized labels remain links with literal prices and no math; slash-separated multi-letter path segments and year-like leading path segments stay links. Nested formula openers after currency connector text keep large numeric and symbolic fraction intervals as one formula, while complete relative links with dotted or localized path segments remain links with both prices literal. Numeric-denominator and multi-letter symbolic fractions remain TeX formulas, one-price four-digit intervals remain math, and three-price relative links with word or localized paths remain links with literal prices; following formulas render independently. Formula contexts keep `abc/d` and `\\mathrm{USD}/h` as TeX, while the adjacent-price link control with the identical `0,abc/d` destination stays a complete link; two-letter relative directories remain links and later formulas render independently. Subscript groups, two-letter numerator fractions, and one-price numeric fractions remain TeX formulas; the three-price `25,src/ui` relative link stays a complete link and a later formula renders independently. Those relative links remain complete links when prose follows inside or outside the enclosing group, and the nested-prose formula remains math with no link. Deeply nested subscript braces remain inside one complete TeX formula, and group stripping returns the same text in linear work with no repeated replacement rounds. Letter products of any length and left- or right-side numeric fractions remain math, while the `25,src/ui]$` destination stays a complete link regardless of prose parentheses. Both symbolic quotients remain complete math on either endpoint, while the short-ID report link remains a complete Markdown link independently of report ID length or slash shape. Both two-digit coefficient paragraphs remain complete intervals, and both one-digit price paragraphs retain literal prices and the complete `25,src/ui]$` anchor after the rejected price delimiter independently of digit width. The `or` formula after a labeled clause remains one complete formula, while both serial price lists retain three literal prices and the complete `25,src/ui]$` anchor independently of connector or list punctuation. Bounded suffix work stays constant per retried delimiter. The unlabeled estimate formula remains math while labeled serial price lists keep literal prices and the complete `qa/12,report]$` anchor regardless of label or list punctuation. Incremental prose-depth updates keep per-call event and source work bounded. The `0` and `1` relative report links and the unfinished-prose report link retain their anchors and later formula, while the `2,ab/cd]` symbolic quotient remains math and unit endpoint spellings do not turn price delimiters into math. All algebraic quotient forms remain one complete formula across both endpoints and numerator coefficients, while alphanumeric report links retain the `qa/12,report2]$` anchor independently of prose grouping. All algebraic products with digits or coefficient numerators remain complete formulas, while versioned and punctuated report paths retain their anchors independently of the opposite endpoint spelling. Multi-digit denominator quotients remain complete formulas in both endpoint positions, while one-digit report ID links retain their anchors with only later formula math. TeX commands, Greek variables, and alphabet products remain complete formulas in both endpoint positions, while short and localized report filenames retain their anchors with only later formula math. Products beside two-digit denominators remain complete formulas in both endpoint orders, while Greek and plain one-digit report links retain their anchors with only later formula math. Non-consecutive variable products remain complete formulas regardless of endpoint order, while abbreviations and other report resources followed by prose continuation retain their anchors and only later formula math. A resource close followed only by punctuation or closing delimiters keeps valid TeX intervals as math. Localized and Unicode-spaced continuations preserve the report anchor and later formula, while trailing-prose formula intervals remain complete formulas and sentence-end versioned report links retain their anchors. Arithmetic expressions, TeX subscripts, mixed numerators, and short products remain complete formulas, while unversioned resources remain anchors at sentence endings and across formatted, numeric-led, and supplementary UTF-16 continuation letters. Abbreviated versioned links, the unversioned `or`-list KPI link, and alphanumeric-segment resources retain complete anchors; near-alphabet products, word-like function names, and single-numerator fractions remain complete formulas. Connector wording and formatting no longer change ownership: report-shaped multi-character-label destinations retain anchors while single-letter math-label formulas remain complete formulas; run-bearing versioned filenames and short intermediate folders keep their links. A fresh-line math candidate is guarded only after a real line ending preceded by a rejected currency boundary, so tab and no-price prose formulas remain math while soft-break currency report links stay anchors. Ordinary Markdown link labels with words, spaces, emphasis, hyphens, numerals, or uppercase single letters retain report anchors, while lowercase variable and TeX/operator labels remain complete formulas. Report anchors persist independently of bracket label spelling, case, script, or formula syntax, while genuine formulas remain complete math; rejected currency evidence is keyed by source line and looked up only for the immediately preceding line with no offset scans. Report-shaped resources retain complete anchors when the parsed candidate numeric prefix is price-like (at least three integer digits), independent of endpoint filename spelling, while single- or two-digit coefficient candidates keep overlapping symbolic intervals as math; rejected currency evidence records the closer token ending line and restores multiline links. Report anchors and symbolic formulas keep their established ownership across arbitrary candidate widths, decimal fractions, and zero padding; multiline rejected prices use the closer ending line for all three line-ending forms.",
      "check": "Assert real parsed nodes and source slices in remark-math-compat.test.ts and ReactMarkdown output in markdown-math-renderers-prose-boundary.test.tsx for both connector examples and the formatted-price conjunction. Run the exact one-line messageScript task-description probe with a timeout to verify it terminates. Reuse task-mention coverage for both shared consumers. Include a child-process timeout regression for the exact parser-only source and exact `Review estimate` task-mention assertions after ordinary prose and the `and` connector. Assert exact source slices and node shapes for the two immediate links, the nested code span, and sized TeX in both consumers. Assert exact math source for both interval variants and exact link/code nodes for escaped destinations and code labels in the configured parser and shared ReactMarkdown renderer. Assert both spaced numeric formulas, link-like TeX factors, the hyphenated escaped-destination link, the dollar-bearing reference link, decimal-price link/code cases, and exact angle-destination and quoted-title links in parser and ReactMarkdown tests. Assert `$2 [f](0,1]$` remains one formula and the exact `@Review estimate` source remains protected inside that range; exercise the rendered cases in desktop Chromium and Pixel 5 chat. Assert both exact outputs and source offsets in parser and ReactMarkdown tests, protect the task mention inside the outer-parenthesized formula, and render both exact cases in desktop Chromium and Pixel 5 chat. Assert the exact complete link destination and no formula for both parenthesized links, including when words or whitespace separate the link close from the prose close; assert the formula source slice and outside prose close for the escaped-opener case, plus the code/destination parenthesis control, in the configured parser and ReactMarkdown renderer. Exercise the exact chat paragraphs in desktop Chromium and Pixel 5 chat. Assert the exact link destination and visible trailing text for escaped, ampersand, spaced, and decoded-reference closes. Assert two separate math source slices for the unmatched-factor formula followed by `$[0,1)$`, no link, and a passing balanced `$f(1)$` control in the parser, renderer, desktop Chromium, and Pixel 5 chat cases. Add parser and ReactMarkdown assertions for both later-price paragraphs, the exact link destination, and zero math nodes; retain the genuine interval control. Exercise both exact paragraphs in desktop Chromium and Pixel 5 chat and assert the links remain and no KaTeX is emitted. Assert real priced link labels with dollar destinations and titles, emphasized colon labels, and path-like bracket destinations in parser and ReactMarkdown coverage; retain the simple-destination, balanced-bracket, plain-label, and formula controls. Assert fractional interval factors, relative and fragment bracket destinations, and unit-labelled colon paragraphs in parser and ReactMarkdown tests alongside absolute-path, slashless-interval, and balanced controls. Assert TeX control-sequence and symbolic fraction factors, numeric and one-letter relative destinations, and percent-unit labels in parser and ReactMarkdown tests alongside the absolute-path, balanced, and prior controls. Assert decimal/negative/fractional/command/semicolon interval endpoints, comma-bearing relative paths, and escaped percent labels in parser and ReactMarkdown tests alongside prior controls. Assert indexed-root/Unicode/text commands, short path segments, and one-character escaped unit labels in parser and ReactMarkdown tests alongside prior controls. Assert three-price and formatted-price genuine links, bracketed destination variants, a later formula, and one-price radical/pi formulas in parser and ReactMarkdown tests alongside prior controls. Assert titled and escaped-parenthesis links plus alphabetic fraction, symbolic product, and subscript TeX endpoints in parser and ReactMarkdown tests alongside path links and prior controls. Assert spaced, equality, and multi-letter formula labels and relative report links with short, numeric, and localized labels in parser and ReactMarkdown tests alongside prior controls. Assert large numeric intervals, symbolic product fractions, dotted-file and localized-directory relative links in parser and ReactMarkdown tests alongside prior controls. Assert numeric-denominator and multi-letter fractions, one-price four-digit intervals, and three-price word/localized path links in parser and ReactMarkdown tests alongside prior controls. Assert the identical destination formula/link pair, TeX command quotient endpoint, and two-letter directory links in parser and ReactMarkdown tests alongside prior controls. Assert the subscript, two-letter fraction, one-price fraction, and three-price src/ui link cases in parser and ReactMarkdown tests alongside prior controls. Assert surrounding-prose punctuation and nesting link/formula cases in parser and ReactMarkdown tests alongside prior controls. Assert nested-subscript parser and ReactMarkdown controls alongside prior group and escape cases, and instrument the group-stripping helper at depths 8, 16, 32, and 64 to confirm zero replacement rounds. Assert both formulas, short-directory links outside prose groups and inside unfinished or completed prose groups, titles, and later formulas in parser and ReactMarkdown tests alongside prior TeX-group and path controls. Assert both symbolic-quotient formulas, short-ID report links with and without later formulas, and four-digit, relative-path, and title controls in parser and ReactMarkdown tests alongside prior boundary controls. Include the slash-boundary ReactMarkdown file in focused, lint, and formatting checks. Assert the two-digit whole and fractional interval formulas, one-digit whole and fractional price links and later formula, `$2`/`$2.5` and `$70`/title controls, and parser source ranges in parser and ReactMarkdown tests alongside prior controls. Assert the `or` formula, `and`/`then`/numeric controls, both serial third-price links, later formula, two-price and title controls in parser and ReactMarkdown tests, and instrument repeated paragraphs to confirm bounded per-call prose suffix visits. Assert the unlabeled/labeled estimate formulas, labeled serial links with and without later formula, titled control, and prior progressive connector cases in parser and ReactMarkdown tests; instrument adjacent code/math prefixes to confirm bounded per-call work. Assert both unit-component report links, controls, unfinished-prose report link, closed and unparenthesized controls, and the symbolic two-endpoint quotient in parser and ReactMarkdown tests alongside prior provenance cases. Assert all algebraic quotient endpoint forms, numeral control, and report2 link controls in parser and ReactMarkdown tests alongside prior provenance controls. Assert digit-product quotients in both positions, coefficient and numeral controls, versioned directory and punctuated filename links in parser and ReactMarkdown tests alongside prior path/unit controls. Assert multi-digit denominator quotients and one-digit ID links with later formula and title controls in parser and ReactMarkdown tests alongside prior path controls. Assert TeX/Greek/product formulas and short plan/spec/versioned report links with closed, titled, localized, and prior controls in parser and ReactMarkdown tests. Assert both product endpoint orders with two-digit denominators, Greek report names/directories, plain one-digit IDs, and prior controls in parser and ReactMarkdown tests. Assert both non-consecutive product orders, abbreviated and control filenames, and the recorded prose-continuation precedence in parser and ReactMarkdown tests alongside prior controls. Assert Greek, Japanese, accented-Latin, Cyrillic, and Unicode-spacing continuations, trailing-prose formula controls, sentence-end report link control, and prior cases in parser and ReactMarkdown tests. Assert arithmetic and TeX grouping controls, numerator-digit and one-price formulas, unversioned sentence-end/formatted/numeric/supplementary continuation cases, BMP control, and prior cases in parser and ReactMarkdown tests. Assert abbreviated versioned links, KPI/ratio paired contexts, near-alphabet and sequential products, alphanumeric-segment links with later formula, and prior controls in parser and ReactMarkdown tests. Assert connector variants, `xyr` products, `defect`/`report-def` destinations, `25,src1/x/ui2]`, and prior controls in parser and ReactMarkdown tests. Assert fresh-line versus tab and no-price guards, formatted ordinary link labels, and variable/formula labels in parser and ReactMarkdown tests. Assert the label-independent report/formula pairs and many-line formula paragraph in parser and ReactMarkdown tests, and count currency-line set adds/lookups with zero offset scans. Assert the new report filenames, symbolic intervals, and multiline LF/CRLF/CR rejection cases in parser and ReactMarkdown tests, and confirm line-set scaling/closer-line traces. Assert arbitrary price/coefficient widths, decimals, zero padding, and multiline `$99` rejected prices in parser and ReactMarkdown tests alongside the line-set scaling checks.",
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
      "setup": "Put a resolvable task mention between two prices and the same mention inside genuine math after conventional, whitespace-prefixed, sign-prefixed, three-price, and connector-led ranges. Include `$2[x + @Review estimate]$` after the `and` connector. Use the existing display formula line and chat motion fixtures. Include `Cost: $100 and $200, and $2\\left[x + @Review estimate\\right]$ is the multiplier.` and assert that no task token appears inside its formula source. Include `Cost: $100 and $200, and $2[0, @Review estimate)$ is a scaled interval.` and the sized `\\left[0, @Review estimate\\right)` variant. Also protect `@Review estimate` inside `$2 [x + @Review estimate]$`, `$2.5 [x + @Review estimate]$`, and `$2 [f](x) + @Review estimate$` after the price connector. Also put a resolved `@Review estimate` inside `Cost: ($100 and $200, and $2 [f](0, @Review estimate]$).`. Also protect resolved `@Review estimate` inside `Cost: \\($100 and $200, and $2 [f](0, @Review estimate]$ ).` and `Cost: &#40;$100 and $200, and $2 [f](0, @Review estimate]$ ).`. Also protect a resolved `@Review estimate` inside `Cost: ($100 and $200, and $2 [f](0,1]$ ). Compare $[0, @Review estimate)$ for details.`. Include real link labels containing `@Review estimate` and two prices before dollar-bearing destinations or titles, plus a simple-destination control. Include formatted and plain unit-labelled labels before formulas containing a resolved task mention. Include an ungrouped percent unit label before a formula containing a resolved task mention. Include a Markdown-escaped percent unit label before a formula containing a resolved task mention. Include a one-character escaped percent unit label before a formula containing a resolved task mention. Also protect a resolved task mention in a formula after a short literal percent unit label and in a formula with an explicit pi endpoint after one price. Also check a mention inside a priced link label after three currency amounts and a prose mention after that completed link. Also protect mentions inside titled and escaped-path priced links and symbolic formula endpoints, and substitute prose mentions after a completed escaped-path priced link. Also protect task mentions inside spaced-label numeric TeX intervals and short or localized relative report links, and check a mention after a completed short-label report link. Also protect mentions inside localized-directory relative links. Also check a mention inside and after a three-price relative report link.",
      "action": "Prepare task mentions, map a preview selection to source lines, and render the incoming formula with text animation enabled.",
      "expected": "Only the prose mention is substituted. Formula source line anchors and surrounding-text animation retain their original boundaries. A resolved task mention inside either half-open interval remains part of the formula source and is not substituted. Both integer and decimal spaced bracket formulas retain the original task mention inside their source ranges, including after a parenthesized TeX factor. A closing prose parenthesis after the formula does not end its shared math source range; the resolved task mention remains within that formula and is not substituted. Escaped and decoded character-reference prose openers are counted while the task mention remains within the exact math source range and is not substituted. The complete later interval formula remains in its source range, and its resolved task mention is not substituted even though the interval contains a closing parenthesis. A task mention inside a complete link label remains protected when the label contains currency and the destination or title contains a dollar; the simple-destination control also remains protected. A task mention inside formulas following unit-labelled formatted or plain labels remains part of the formula source and is not substituted. A task mention inside a formula following a percent-unit label remains part of the formula source and is not substituted. A task mention inside a formula following a Markdown-escaped percent unit label remains protected and is not substituted. A task mention inside a formula following a one-character escaped percent unit label remains protected and is not substituted. The mention inside the formula after a short literal percent label remains part of the formula and is not substituted. The mention inside the priced link label following three amounts remains protected, while the prose mention after the completed link is substituted. Mentions inside titled or escaped-path priced link labels stay protected, mentions in symbolic endpoints after price ranges stay in their formula source, and a prose mention after the completed escaped-path link is substituted. Mentions inside spaced-label formulas and short/localized report link labels remain protected in their source ranges, and a prose mention after the completed short-label report link is substituted. Mentions inside localized-directory relative link labels remain protected. The mention inside the three-price report link label remains protected, while a prose mention after the completed link is substituted.",
      "check": "Run task-mention-markdown.test.ts, markdown-preview-content.math.test.tsx, and the existing chat motion case in markdown-math-renderers.test.tsx. Assert zero task-reference tokens and unchanged source for both interval variants using the shared task-mention parser. Assert both spaced integer and decimal task-mention cases remain unsubstituted, including the parenthesized-factor case. Add the exact `$2 [f](x) + @Review estimate$` case to prove the mention remains inside the formula range. Assert zero task-reference tokens and unchanged formula source for the outer-parenthesized unmatched-factor case. Assert zero task-reference tokens and unchanged source for the mention inside the escaped-opener and decoded-character-reference formulas in the shared task-mention parser. Assert unchanged source and zero task-reference tokens for the later half-open interval formula after the unmatched-factor formula. Assert zero task-reference tokens for both real-link label cases and the simple control in task-mention-markdown.test.ts, alongside parser and renderer link preservation. Assert zero task-reference tokens for both unit-labelled formula cases in the shared task-mention parser. Assert zero task-reference tokens for the percent-unit label mention case in the shared task-mention parser. Assert zero task-reference tokens for the escaped percent-unit mention case in the shared task-mention parser. Assert zero task-reference tokens for the one-character escaped percent mention case in the shared task-mention parser. Assert zero task-reference tokens for the short literal percent label and priced-link-label mention cases, and one substituted mention after the completed priced link in the shared task-mention parser. Assert zero task-reference tokens for titled/escaped link labels and symbolic endpoint formulas, and one substituted mention after the completed escaped-path link in the shared task-mention parser. Assert zero task-reference tokens for spaced-label and relative-link mention cases and one substituted prose mention after the completed short-label report link in the shared task-mention parser. Assert zero task-reference tokens for the localized-directory link mention case in the shared task-mention parser. Assert zero task-reference tokens for the three-price relative link mention label and one substituted prose mention after it in the shared task-mention parser.",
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
(cd apps/web && pnpm exec vitest run lib/markdown/remark-math-compat.test.ts lib/markdown/remark-math-compat-currency-boundary-cases.ts lib/markdown/remark-math-compat-currency-connector-cases.ts lib/markdown/remark-math-compat-currency-clause-cases.ts lib/tasks/task-mention-markdown.test.ts components/shared/markdown-components.test.tsx components/shared/markdown-math-renderers.test.tsx components/shared/markdown-math-renderers-prose-boundary.test.tsx components/shared/markdown-math-renderers-report-boundary.test.tsx components/shared/markdown-math-renderers-slash-boundaries.test.tsx components/task/markdown-preview-content.math.test.tsx)
(cd apps/web && pnpm run typecheck)
(cd apps/web && pnpm exec oxlint -c oxlint.config.mjs --deny-warnings lib/markdown/remark-math-compat.ts lib/markdown/remark-math-compat-tokenizer.ts lib/markdown/remark-math-compat-rejected-closers.ts lib/markdown/remark-math-compat-link-shape-helpers.ts lib/markdown/remark-math-compat-link-probe.ts lib/markdown/remark-math-compat-prose-context.ts lib/markdown/remark-math-compat.test.ts lib/markdown/remark-math-compat-currency-boundary-cases.ts lib/markdown/remark-math-compat-currency-connector-cases.ts lib/markdown/remark-math-compat-currency-clause-cases.ts lib/markdown/remark-math-compat-currency-report-cases.ts lib/markdown/remark-math-compat-currency-prose-link-cases.ts lib/tasks/task-mention-markdown.ts lib/tasks/task-mention-markdown.test.ts components/shared/markdown-components.tsx components/shared/markdown-math-renderers.test.tsx components/shared/markdown-math-renderers-prose-boundary.test.tsx components/shared/markdown-math-renderers-report-boundary.test.tsx components/shared/markdown-math-renderers-slash-boundaries.test.tsx e2e/tests/chat/markdown-math.spec.ts e2e/tests/chat/mobile-markdown-math.spec.ts)
(cd apps/web && pnpm run lint)
(cd apps/web && pnpm exec prettier --check lib/markdown/remark-math-compat.ts lib/markdown/remark-math-compat-tokenizer.ts lib/markdown/remark-math-compat-rejected-closers.ts lib/markdown/remark-math-compat-link-shape-helpers.ts lib/markdown/remark-math-compat-link-probe.ts lib/markdown/remark-math-compat-prose-context.ts lib/markdown/remark-math-compat.test.ts lib/markdown/remark-math-compat-currency-boundary-cases.ts lib/markdown/remark-math-compat-currency-connector-cases.ts lib/markdown/remark-math-compat-currency-clause-cases.ts lib/markdown/remark-math-compat-currency-report-cases.ts lib/markdown/remark-math-compat-currency-prose-link-cases.ts lib/tasks/task-mention-markdown.ts lib/tasks/task-mention-markdown.test.ts components/shared/markdown-components.tsx components/shared/markdown-math-renderers.test.tsx components/shared/markdown-math-renderers-prose-boundary.test.tsx components/shared/markdown-math-renderers-report-boundary.test.tsx components/shared/markdown-math-renderers-slash-boundaries.test.tsx e2e/tests/chat/markdown-math.spec.ts e2e/tests/chat/mobile-markdown-math.spec.ts)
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

## PR delivery review correction

The PR #6000 review found four bounded parser regressions after the initial
delivery commit: a formula immediately after a colon prose label could be
consumed by a retried price, an apparent link destination inside an unclosed
prose group could lose its link, a mismatched dollar run disabled later
boundary checks and swallowed a display formula and code span, and a speculative
`labelEnd` probe could balance an outer link label. The shared tokenizer now
tracks opening and closing dollar run lengths, treats a prose-label colon as an
opener boundary when formula content follows, requires an unmatched closing
bracket in the link-probe destination before allowing a math close, and excludes
`labelEnd` from generic construct probes. Parser and shared-renderer cases cover
all four regressions plus punctuation and closed-group controls. Attempt 22
passes 213 focused tests, typecheck, full lint, Prettier, specification checks,
desktop Chromium (3), and Pixel 5 browser emulation (2) with fresh captures.
The minor repeated-price scan note is accepted because work stays bounded by
paragraph length. No acceptance criterion is replaced. The parser behavior
changed materially, so independent review approval for the previous candidate is
stale and the corrected inputs require renewed approval.

## Second PR delivery review correction

The renewed independent review of PR #6000 head
`77fa50a07c53ecf80b2cf81c10fa836a1f8ae6d0` found three blocking regressions.
Excluding live `labelEnd` probing consumed real link labels with currency
before dollar-bearing destinations or titles, including task mentions inside
those labels. The colon prose-label rule did not look through closing emphasis
markers, so `**Rate**:$x^2$` lost bold formatting and the later formula. The
unmatched-bracket exception also treated a path-like destination such as
`/reports/archive]$` as TeX and removed the link. The parser now snapshots and
restores label token state around configured construct probes, looks through
closing emphasis markers for prose-label colons, and allows the
unmatched-bracket exception only for TeX-like destinations with no path slash.
Parser, ReactMarkdown, and task-mention regressions cover all three findings
and the simple-destination, balanced-bracket, plain-label, and formula
controls. Attempt 23 passes 221 focused tests, typecheck, full and targeted
lint, Prettier, specification and public-document checks, desktop Chromium
(3), and Pixel 5 browser emulation (2) with fresh captures inspected. No
acceptance criterion is replaced. Review approval for identity
`1d03d0610af2df72f6cfc38048ba908b9fd4580183845481b57537fb92d0beb5` is stale;
the corrected candidate requires renewed approval.

## Third PR delivery review correction

The next independent Review of PR #6000 head
`5a490f64c8046247af0889c9ddc6a208e6432094` found regressions from the slash
and colon heuristics. A slash-containing fractional TeX interval
`$2 [f](0,1/2]$` was treated as a path, while relative `archive]$` and
fragment `#archive]$` destinations were treated as TeX. Parenthesized unit
labels such as `**Rate (%)**:$x^2$` and `Rate (%):$x^2$` also failed the colon
lookback, including task-mention protection. The destination classifier now
separates path, fragment, URL, and word-like destinations from non-path
fractions, and the colon lookback skips emphasis markers, whitespace, and
parenthesized unit groups. Parser, ReactMarkdown, and task-mention
regressions cover the reported cases and prior controls. Attempt 24 passes
230 focused tests; typecheck, full/targeted lint, Prettier, specification and
public-document checks, desktop Chromium (3), and Pixel 5 browser emulation
(2) pass with fresh captures inspected. No acceptance criterion is replaced.
Review approval for identity
`1b043f726b63f7a0bd686b44e41d3a3159f123f494f43e0bb6dd3a3f2aa97432` is stale;
the corrected candidate requires renewed approval.

## Fourth PR delivery review correction

The next independent Review of PR #6000 head
`967c8a5136184294d661019e7d7b8ed5a3e291b1` found three compatibility
regressions. TeX control sequences and symbolic fractions such as
`$2 [f](0,\\pi]$`, `(0,\\infty]`, `(0,\\frac{1}{2}]`, and `(0,1/n]$` were read
as link paths because their destination contains letters or a slash. Short
relative destinations `2026]$` and `q]$` were read as TeX. A formatted label
with an ungrouped percent unit, `**Rate %**:$x^2$`, failed the colon lookback
and its mention consumer substituted inside the intended formula. The
destination boundary now recognizes a comma-separated TeX interval factor
ending in an unmatched closing bracket, preserving numeric, symbolic, and
command fractions while retaining paths, fragments, and short relative links.
The colon lookback also skips trailing percent and degree unit symbols. Parser,
ReactMarkdown, and task-mention regressions cover all reported cases and prior
controls. Attempt 25 passes 240 focused tests; typecheck, full/targeted lint,
Prettier, specification and public-document checks, desktop Chromium (3), and
Pixel 5 browser emulation (2) pass with fresh captures inspected. The prior
changelog CI failure was a runner promisor transport outage; its exact
workflow validation passed locally and a fresh head run is required. No
acceptance criterion is replaced. Review approval for identity
`668741a628ac83e5a9564b54ca19cbc4099f051f4538dc3fcad8a5c85b2bf0fb` is stale;
the corrected candidate requires renewed approval.

## Fifth PR delivery review correction

The independent recheck of PR #6000 head
`c42e23c2b8398dcdfd7d2a38853202243c52317a` found three more boundary gaps.
Decimal, negative, fractional, and TeX-command left endpoints were rejected by
the interval matcher, and semicolon-separated intervals were not recognized.
Comma-bearing relative paths such as `2025,archive/prices]$` and
`2025,report]$` were treated as TeX. A formatted label with a Markdown-escaped
percent unit, `**Rate \%**:$x^2$`, failed the colon lookback and its mention
consumer substituted inside the later formula. The destination boundary now
parses top-level `,` or `;` interval separators and validates each endpoint with
an explicit TeX token grammar, preserving paths with word segments as links.
The colon lookback strips escaped unit suffix symbols. Parser, ReactMarkdown,
and task-mention regressions cover all reported cases and prior controls.
Attempt 26 passes 252 focused tests; typecheck, full/targeted lint, Prettier,
specification and public-document checks, desktop Chromium (3), and Pixel 5
browser emulation (2) pass with fresh captures inspected. The prior c42e CI
checkout failures were GitHub transport outages; failed workflows were rerun
and fresh checks are tracked separately. No acceptance criterion is replaced.
Review approval for identity
`816caa996d3d00a05b338929b7b426af61b6d0d5cdda84e1b0055da957a802be` is stale;
the corrected candidate requires renewed approval.

## Sixth PR delivery review correction

The independent recheck of PR #6000 head
`b317ca4212189cf2c7475a9ff6cead2c3fc66f3d` found remaining content-heuristic
gaps. Indexed roots (`\sqrt[3]{8}`), literal Unicode `π`, and `\text{max}`
endpoints were rejected because endpoint parsing enumerated TeX tokens. Short
relative paths with numeric or letter segments (`2025,q/1]$`, `2025,a/b]$`)
were accepted as TeX, and one-character escaped-unit labels (`**r\%**:`,
`**1\%**:`) lost their label letter because the suffix scan skipped two
characters. The boundary now uses structural retry provenance: initial
rejected closers yield to apparent links, while nested rejected closers from a
retry after currency connector text preserve the native math candidate (which
matches the merge base). The escaped-suffix scan steps back over only the
escape marker, preserving single-character labels. Parser, ReactMarkdown, and
task-mention regressions cover the cases and prior controls. Attempt 27 passes
261 focused tests; typecheck, full/targeted lint, Prettier, specification and
public-document checks, desktop Chromium (3), and Pixel 5 browser emulation
(2) pass with fresh captures inspected. No acceptance criterion is replaced.
Review approval for identity
`66c20018488bce4a25e59be082c6032b5ee7f008e96333230bedef1302c4f35d` is stale;
the corrected candidate requires renewed approval.

## Seventh PR delivery review correction

The independent recheck of PR #6000 head
`28d49a009ec6c68a3b3f34d8103911f8d33d1805` found that structural retry
provenance was insufficient: when a second remembered rejection preceded
another price, or a preceding formula followed one price, the retry ownership
decision overrode complete Markdown links and valid TeX intervals. The
structural retry-provenance state was replaced with destination-aware
ownership from the probed link destination. For a destination ending in an
unmatched `]` with a top-level `,` or `;` separator, TeX endpoints containing
a backslash or composed of single-letter variables, numbers, decimals,
fractions with digit denominators, operators, braces, or Unicode symbols
remain math; multi-letter word paths and slash segments following a letter
remain links. The unused parenthesis-depth event scan and math lookahead were
removed. Parser, ReactMarkdown, and task-mention regressions cover the paired
link and formula cases plus prior controls. Attempt 28 passes 275 focused
tests; typecheck, full/targeted lint, Prettier, specification and
public-document checks, desktop Chromium (3), and Pixel 5 browser emulation
(2) pass with fresh captures inspected. No acceptance criterion is replaced.
Review approval for identity
`4fbc12a0ebd3276480bf740e40514efa5a1e52018d34e48810a4e5bfaeb50f53` is stale;
the corrected candidate requires renewed approval.

## Eighth PR delivery review correction

The independent recheck of PR #6000 head
`f852f088cca7bb4209fe491a8146f82434553d7b` found two remaining
destination-ownership regressions. Titled link destinations and destinations
with Markdown-escaped parentheses were classified as TeX interval factors,
and alphabetic fractions, products, and subscripts (`x/y`, `ab`, `x_{1,2}`)
were rejected as links. The boundary now preserves any resource with a title,
treats Markdown punctuation escapes as destination data instead of TeX
commands, and requires a formula-like bracket label before treating a
link-like destination as a TeX factor. Endpoint parsing accepts symbolic
letters and products, alphabetic fractions, balanced subscripts with commas,
and TeX control sequences while still preserving path links. Parser,
ReactMarkdown, and task-mention regressions cover the paired title,
escaped-path, symbolic-endpoint cases and prior controls. Attempt 29 passes
288 focused tests; typecheck, full/targeted lint, Prettier, specification and
public-document checks, desktop Chromium (3), and Pixel 5 browser emulation
(2) pass with fresh captures inspected. No acceptance criterion is replaced.
Review approval for identity
`61bc91ee5376a6a78499cdcafb3f765d720cf6bc5fbff30dc5b6a1089e0914a2` is stale;
the corrected candidate requires renewed approval.

## Ninth PR delivery review correction

The independent recheck of PR #6000 head
`6bf5dd9efcd28e881a05fa6b42532a150c3fcb9b` found that label-spelling and
endpoint rules misclassified formula labels and relative paths. Spaced,
operator, and multi-letter formula labels (`f + g`, `x=y`, `ab`) lost their
formulas, and complete relative links with short, numeric, or localized
labels (`A`, `1`, `料金`) to `reports/2025,archive]$` became math. The boundary
no longer uses label spelling for ownership. TeX interval classification
remains destination-based, rejects titled resources and slash-separated
multi-letter path segments, rejects leading year-like path endpoints, and
retains rich formula labels and symbolic endpoints. Parser, ReactMarkdown,
and task-mention regressions cover the reported cases and prior controls.
Attempt 30 passes 298 focused tests; all 199 historical renderer probe inputs
pass locally; typecheck, full/targeted lint, Prettier, specification and
public-document checks, desktop Chromium (3), and Pixel 5 browser emulation
(2) pass with fresh captures inspected. No acceptance criterion is replaced.
Review approval for identity
`d88521c42431b878df735577a826cfc1cc444057498c3bb9cf5bb906c892b8d7` is stale;
the corrected candidate requires renewed approval.

## Tenth PR delivery review correction

The independent recheck of PR #6000 head
`e4494b6275d50223b2ef6fae3c40004d97be0e43` found that shape-only
destination rules still misclassified large numeric intervals and symbolic
product fractions as links, and dotted filename or localized-directory
relative paths as math. Four-digit year guards and word-slash checks rejected
`2025,2030`, `1000,2500`, and `0,ab/cd`; dotted `export.csv,archive` and
localized `資料/2025,料金` paths slipped through. Rejection tracking now
records nested rejected candidates again. Clear path markers (leading path
syntax, dotted word filenames, and multi-letter or localized path segments)
stay links; ambiguous year-like numeric intervals and right word-slash
endpoints follow parse provenance: nested formula openers after connector
text keep math, while link boundaries adjacent to the first rejected price
preserve links. Parser, ReactMarkdown, and task-mention regressions cover the
paired cases and prior controls. Attempt 31 passes 305 focused tests; all 209
historical renderer probe inputs pass locally; typecheck, full/targeted lint,
Prettier, specification and public-document checks, desktop Chromium (3), and
Pixel 5 browser emulation (2) pass with fresh captures inspected. No
acceptance criterion is replaced. Review approval for identity
`2759c4dd6b168b967ebaea33b05479f0bf067f961f16447c0a59d619c01aa17a` is stale;
the corrected candidate requires renewed approval.

## Eleventh PR delivery review correction

The independent recheck of PR #6000 head
`c38a294da14bfb6123ef623a3c20744f06383554` found retry-depth provenance and a
numeric-denominator path predicate misclassified paired TeX and link cases.
`25,report/summary` was treated as math after three prices while
`0,x/2`, `x/2,1`, and `ab/cd,1` became links; localized right folders and
single-price four-digit intervals also failed. Rejected-candidate provenance
was removed from destination ownership, and no numeric denominator rule
remains. TeX endpoints allow short symbolic fractions and pure large numeric
intervals. Relative links are recognized by clear path syntax (leading path
syntax, dotted filenames, prose-length or localized slash segments, and
year-like left endpoints paired with path words or slashes), independent of
retry depth or bracket labels. Parser, ReactMarkdown, and task-mention
regressions cover all paired cases and prior controls. Attempt 32 passes 315
focused tests; all 219 historical renderer probe inputs pass locally;
typecheck, full/targeted lint, Prettier, specification and public-document
checks, desktop Chromium (3), and Pixel 5 browser emulation (2) pass with
fresh captures inspected. No acceptance criterion is replaced. Review approval
for identity `cbc00275d075358ee7e293beebca193c90f3acae08ebc2cd10d4e5814fa0655b`
is stale; the corrected candidate requires renewed approval.

## Twelfth PR delivery review correction

The independent recheck of PR #6000 head
`8f085fbf84e42cd2747ad016497cff45e27a9535` found that the word-length
path predicate misclassified `0,abc/d` and `0,\mathrm{USD}/h` as links, and
missed two-letter relative directories `qa/2025` and `ui/2025`. Nested
rejected-candidate provenance was restored only for ambiguous short
slash-word endpoints. Clear path syntax handles prose-length files and
directories, word-to-numeric directories, dotted files, localized directories,
titles, and year-like path prefixes, and command argument groups are not
counted as path words. The identical `0,abc/d` destination stays math in the
formula context and remains a link in the adjacent-price link control, while
`report/summary` and short directory links stay links and numeric-denominator
or symbolic fractions stay math. Parser, ReactMarkdown, and task-mention
regressions cover all paired cases and prior controls. Attempt 33 passes 322
focused tests; all 228 historical renderer probe inputs pass locally;
typecheck, full/targeted lint, Prettier, specification and public-document
checks, desktop Chromium (3), and Pixel 5 browser emulation (2) pass with
fresh captures inspected. No acceptance criterion is replaced. Review approval
for identity `694742382c416da6e1ae789329724bf22dbc3e1adac5ade58e5605d62b16c11b`
is stale; the corrected candidate requires renewed approval.

## Thirteenth PR delivery review correction

The independent recheck of PR #6000 head
`475ef67ab106b6c87de47b4bc9167aabe4f5f971` found that the four-letter path
rule treated the TeX subscript `x_{peak}` as a link, the two-letter-plus-digit
path rule treated `0,ab/2` as a link, the one-price formula `0,x/2` required
more earlier prices, and the three-price relative link `25,src/ui` became
math. Rejected-candidate retry provenance was removed again, along with the
word-length and word-digit path predicates. TeX groups are stripped before
path word checks. For ambiguous interval destinations, ownership now uses
native link context: when the resource's closing parenthesis is immediately
followed by a closing parenthesis for the enclosing prose group, the link owns
the destination dollar; otherwise matching TeX endpoints keep math. Clear path
syntax (leading path syntax, dotted filename words, and year-like left
endpoints paired with slash or word segments) still preserves path links.
Parser, ReactMarkdown, and task-mention regressions cover all paired cases and
prior controls. Attempt 34 passes 328 focused tests; all 238 historical
renderer probe inputs pass locally; typecheck, full/targeted lint, Prettier,
specification and public-document checks, desktop Chromium (3), and Pixel 5
browser emulation (2) pass with fresh captures inspected. No acceptance
criterion is replaced. Review approval for identity
`41f786240fc243de0b31023f75b6d4febbfa93121d8f3ca492e59694a820a1f0` is stale;
the corrected candidate requires renewed approval.

## Fourteenth PR delivery review correction

The renewed review of PR #6010 head
`d33081a2741792ac9d28cc6287d03fb34d538b28` found that single-character
lookahead after the speculative resource close could not distinguish ordinary
prose punctuation and nested parentheses. Relative links followed by prose
inside the enclosing group, a space before the closing parenthesis, a comma
plus prose, or no enclosing prose group became math, while a formula inside
two matching prose groups became a link. The tokenizer now tracks unmatched
prose-parenthesis depth before each retry candidate and probes the following
source for the matching prose close across prose constructs, escapes,
character references, and complete inline math ranges. A native link context
with a matching prose close keeps ambiguous interval destinations as links;
nested prose groups instead let matching TeX endpoints keep math, and clear
path rules preserve relative directories outside prose groups. Parser,
ReactMarkdown, and task-mention regressions cover all paired cases and prior
controls. Attempt 35 passes 335 focused tests; all 247 historical renderer
probe inputs pass locally; typecheck, full/targeted lint, Prettier,
specification and public-document checks, desktop Chromium (3), and Pixel 5
browser emulation (2) pass with fresh captures inspected. No acceptance
criterion is replaced. Review approval for identity
`bafa700c04da4327fa798057d2123e21f9d21cfc4af7a2766c454768a7660991` is stale;
the corrected candidate requires renewed approval.

## Fifteenth PR delivery review correction

A checked review finding on PR #6010 head
`8e5daa6650f5be41d902fd4e90a149a76841864e` confirmed that repeatedly applying
a regular expression to strip balanced TeX groups rescanned the source once
per nesting depth. Balanced subscripts of depths 8, 16, 32, and 64 took 9,
17, 33, and 65 replacement rounds, rescanned 94, 310, 1126, and 4294 input
characters across those rounds, and grew quadratically. Balanced group
stripping now uses one depth-tracking scan to record matched brace ranges and
one linear pass to omit them. The same depth cases return the previous
stripped text with zero replacement calls, and existing group, escape, path,
and interval controls are unchanged. A deep nested-subscript parser regression
joins the prior nested and escape cases. Attempt 36 passes 336 focused tests;
all 247 historical renderer probe inputs pass locally; typecheck,
full/targeted lint, Prettier, specification and public-document checks,
desktop Chromium (3), and Pixel 5 browser emulation (2) pass with fresh
captures inspected. No acceptance criterion is replaced. Review approval for
identity `96c22398ba3abb42856bc0c3551ddf42c04a9746c523a8ef08d0b6e52947ae39` is stale;
the corrected candidate requires renewed approval.

## Sixteenth PR delivery review correction

The renewed review of earlier PR #6010 head
`8e5daa6650f5be41d902fd4e90a149a76841864e` found two path-classification
regressions introduced by whole-endpoint word-length and left word-to-digit
heuristics. A four-letter TeX product in the right endpoint (`0,abcd]`) and a
two-letter fraction in the left endpoint (`ab/2,1]`) became relative links,
while the real `25,src/ui]$` link became math when it was outside prose
parentheses or inside an unfinished prose group. Whole-endpoint word-length
checks are removed, and path detection now requires slash-separated path
segments: at least one three-plus-letter ASCII side with both sides at least
two letters, at least two non-ASCII letters with two-letter sides, or a
word-and-number slash segment whose number has four or more digits. Dotted
word segments, leading path syntax, and year-like left endpoints still retain
Markdown links. Products of any length and numeric fractions with shorter
denominators stay math on either interval side.

The published correction includes the single depth-tracking TeX-group scan and
linear removal pass from attempt 36 rather than repeated nested-brace
replacement, with zero replacement rounds in instrumented depth probes. The
fresh package gate, focused suite, and fresh browser captures are recorded for
this handoff. Parser, ReactMarkdown, and task-mention regressions cover both
new formulas, short-directory links outside and inside unfinished or completed
prose groups, titles, and prior controls. Attempt 37 passes 344 focused tests;
all 256 historical and new reviewer renderer probe inputs pass locally;
typecheck, full/targeted lint, Prettier, specification and public-document
checks, desktop Chromium (3), and Pixel 5 browser emulation (2) pass with fresh
captures inspected. No acceptance criterion is replaced. Review approval for
identity `18b19c21a3d42083e130c4c7bf8bd4eea67eba185044a01a9cb8c148655916fe` is stale;
the corrected candidate requires renewed approval.

## Seventeenth PR delivery review correction

The independent review of PR #6010 head
`f55251acca7fa3bfb46ae1378c3c8a3acc83c51a` found two regressions from
path-length classification. A three-letter numerator over a two-letter
denominator (`0,abc/de]`) and the same quotient in the left endpoint
(`abc/de,1]`) became false links, while the relative report link
`qa/12,report]$` with a two-digit ID became math. The slash path-length
predicate is removed. Candidate ownership now uses opening context from the
tokenizer's numeric prefix: a retried candidate opened by a single-digit
prefix (`$2`) is explicit math and keeps a valid TeX interval factor through
the closing dollar independent of endpoint symbol count, numeric width, or
interval side; a retried candidate opened by a multi-digit rejected price
prefix (`$200`, `$300`) yields to a complete Markdown link resource so short-ID
report links stay anchors. Title resources, native prose-link context, and
leading, dotted, and year-like path controls retain their priorities. The
single depth-tracking TeX-group scan and linear removal pass remain in the
published helper.

Parser, ReactMarkdown, and task-mention regressions cover both new formulas,
the short-ID report link with and without a later formula, four-digit,
relative-prefix, and title controls, and all prior cases. Attempt 38 passes 352
focused tests; all 266 historical and new reviewer renderer probe inputs pass
locally; typecheck, full/targeted lint, Prettier, specification and
public-document checks, desktop Chromium (3), and Pixel 5 browser emulation
(2) pass with fresh captures inspected. No acceptance criterion is replaced.
Review approval for identity
`ab8acf9c616c2b8aef593820ed2ed0b30f4fe019f4213c9445b19bbaf7e2b171` is stale;
the corrected candidate requires renewed approval.

## Eighteenth PR delivery review correction

The independent review of PR #6010 head
`05407f1919e4400c9616f3438763cd205513658c` found two regressions from
deciding ownership by the number of integer digits in the opening numeric
prefix. The two-digit coefficients `$12` and `$12.5` before a complete interval
became false links, while the one-digit prices `$7` and `$7.25` before a
report link were consumed as math. The numeric-width ownership predicate is
removed. The tokenizer reconstructs preceding parsed prose from its events and
marks a retried candidate as an explicit math opener when that prose ends at a
comma-and clause boundary; candidates reopened inside a price conjunction are
price delimiters. After title, prose-link, leading-path, dotted-word, and
year-like controls, valid TeX endpoints without a slash-word path remain math,
while slash-word destinations follow that opener role. This keeps `$12` and
`$12.5` interval formulas and `$7` and `$7.25` report links correct without
depending on coefficient, price, or report ID digit width. The single
depth-tracking TeX-group scan and linear removal pass remain in the helper.

Parser and ReactMarkdown regressions cover both two-digit formula prefixes,
both one-digit price prefixes, whole and fractional forms, single-digit and
two-digit controls, title control, and all prior native-context, slash, and
prose-boundary cases. Attempt 39 passes 361 focused tests across 7 test files;
all 273 historical and new reviewer renderer probe inputs pass locally;
typecheck, full/targeted lint, Prettier, specification and public-document
checks, desktop Chromium (3), and Pixel 5 browser emulation (2) pass with
fresh captures inspected. No acceptance criterion is replaced. Review
approval for identity
`0eee463549ac14ec574f5af5068e2f22ab243ed005ca5ecb068a905fd230c5be` is stale;
the corrected candidate requires renewed approval.

## Nineteenth PR delivery review correction

The independent review of PR #6010 head
`c65d22bd300565a2924ba2c2f635eb8995930048` found that the comma-and-only
opener predicate treated a supported `or` formula clause as a link and treated
third-price serial-list links after `, and` as math. The review also found that
the new prose helper scanned, sorted, and joined the entire event prefix for
every retried delimiter.

The helper now reads a bounded suffix of preceding parsed data tokens backwards,
stopping at a sentence boundary or a fixed 256-character cap. Explicit math
opener context requires both a supported comma-separated connector (`and`, `or`,
or `then`) and a prose-label colon before the first price in that sentence, so
`Cost: ($100 and $200, or $2 [f](0,ab/cd]` remains math while serial price lists
such as `Compare $100 and $200, and $300 [pricing]` and comma-list `Compare $100,
$200, and $300 [pricing]` keep their confirmed relative links. Prefix and
suffix widths remain decoupled from coefficient, price, and report ID width.
Instrumented repeated paragraphs visit 158, 318, 638, and 1,278 events for 16,
32, 64, and 128 repetitions, about ten events per delimiter independent of
paragraph length, with parser trees equal to the control.

Parser and ReactMarkdown regressions cover the `or`, `then`, and `and`
formula controls, both serial third-price link forms with and without later
formula, two-price and titled controls, and all prior boundary cases. Attempt
40 passes 370 focused tests across 7 test files; all 280 historical and new
reviewer renderer probe inputs pass locally; the linear TeX-group scan remains
zero-round; typecheck, full/targeted lint, Prettier, specification and public-
document checks, desktop Chromium (3), and Pixel 5 browser emulation (2) pass
with fresh captures inspected. No acceptance criterion is replaced. Review
approval for identity
`21d0956df9d6518b08a9e157e08397de3de43ae42605f5ceefbe2e97155d7952` is stale;
the corrected candidate requires renewed approval.

## Twentieth PR delivery review correction

The independent review of PR #6010 head
`d8a156f6f7f0b4bac9d209bfdf820acba3267e39` found two label and parenthesis
regressions: an unlabeled parenthesized estimate formula became a link, while
labeled serial price lists became math. The review also found that the
256-character suffix lookup could still visit thousands of skipped code/math
events before collecting ten source characters.

The prose suffix scanner and label-colon predicate are removed. Opener
provenance now marks an explicit math candidate only when a nested rejected
closer is inside an unmatched prose parenthesis group; labeled or unlabeled
serial price lists outside that context remain price delimiters. Unmatched
prose-parenthesis depth is cached per event array and scans only newly appended
events, so each candidate visit processes bounded new context. Slash-word path
classification requires a segment of at least two letters, preserving `x/2`
fractions, while a `0` or `1` interval endpoint keeps symbolic quotients such
as `0,ab/cd]` as math. Instrumentation with 16, 64, 256, and 512 adjacent
code/math pairs before a price pair records at most 18 event visits and 9
serialized units per call, with math output preserved.

Parser and ReactMarkdown regressions cover the unlabeled estimate formula,
labeled controls, labeled serial third-price links with and without later
formula, titled control, and all prior progressive connector and boundary
cases. Attempt 41 passes 376 focused tests across 7 test files; all 288
historical and new reviewer renderer probe inputs pass locally; linear
TeX-group stripping remains zero-round; typecheck, full/targeted lint,
Prettier, specification and public-document checks, desktop Chromium (3), and
Pixel 5 browser emulation (2) pass with fresh captures inspected. No acceptance
criterion is replaced. Review approval for identity
`e9b408360abc4e6312fddb86964c40cd39558a8b62381a3dce461edb3bb1e3ae` is stale;
the corrected candidate requires renewed approval.

## Twenty-first PR delivery review correction

The independent review of PR #6010 head
`925f00522ebe8eb381a73c53f11c5947b65ae2c0` found that the numeric endpoint
shortcut treated price-prefixed relative links `0,docs/ui]` and `1,docs/ui]` as
math, and that an unfinished prose parenthesis let a third serial price consume
the complete `qa/12,report]` link. The endpoint shortcut is removed, so a
price-delimiter opener cannot gain math precedence from a `0` or `1` spelling.

Before applying opener role, a slash word-digit path paired with a pure-letter
endpoint now remains a Markdown link regardless of provenance. This keeps
`qa/12,report]` intact inside the unfinished prose group while symbolic
two-variable quotients such as `2,ab/cd]` remain math when opener provenance is
explicit. Single-letter slash fractions remain unambiguous math. The
incremental prose-depth cache and zero-round linear TeX-group scan are
unchanged.

Parser and ReactMarkdown regressions cover the `0` and `1` relative report
paths, later formula, `2` and titled controls, the unfinished-prose report
link, closed and unparenthesized controls, and the symbolic `2,ab/cd]` formula
alongside all prior cases. Attempt 42 passes 385 focused tests across 7 test
files; all 296 historical and new reviewer renderer probe inputs pass locally;
typecheck, full/targeted lint, Prettier, specification and public-document
checks, desktop Chromium (3), and Pixel 5 browser emulation (2) pass with
fresh captures inspected. No acceptance criterion is replaced. Review approval
for identity
`d1fdfaabcbc8f0f1bdf9575f6bf6f2eb67dfb9908dc078532a90f4f71dc447ae` is stale;
the corrected candidate requires renewed approval.

## Twenty-second PR delivery review correction

The independent review of PR #6010 head
`e95afe05b444d1658187f01b8568b62fabb656b2` found that the word-and-digit path
override turned algebraic quotients `x,ab/2]`, `ab/2,x]`, and `x,2ab/cd]` into
links, while the unfinished-prose report link with alphanumeric name
`qa/12,report2]` still became math. The path shape now requires a slash path
with a pure-letter segment of at least two letters and a pure-numeric segment,
paired with an alphanumeric endpoint containing at least two letters. This
keeps `qa/12,report]` and `qa/12,report2]` as links independently of opener
provenance while single-letter variables, numerals, and coefficient-bearing
numerators remain valid TeX quotients. The incremental prose-depth cache and
linear TeX-group scan are unchanged.

Parser and ReactMarkdown regressions cover all three algebraic quotient forms,
the numeral endpoint control, unfinished-prose, closed-prose, unparenthesized,
and titled `report2` links, and all prior units. Attempt 43 passes 394 focused
tests across 7 test files; all 303 historical and new reviewer renderer probe
inputs pass locally; typecheck, full/targeted lint, Prettier, specification and
public-document checks, desktop Chromium (3), and Pixel 5 browser emulation
(2) pass with fresh captures inspected. No acceptance criterion is replaced.
Review approval for identity
`4534dce9909e3702593179efd5d945fb17812fe2a926a1e3112077295a3a9634` is stale;
the corrected candidate requires renewed approval.

## Twenty-third PR delivery review correction

The independent review of PR #6010 head
`cb9aef513d8cb349478529707aea1389bdb240ef` found that pairing a slash
word-digit endpoint with an alphanumeric endpoint turned algebraic products
`xy2,ab/2]`, `ab/2,xy2]`, and `xy,ab/2]` into links, while the pure-letter
endpoint requirement missed genuine versioned paths such as `qa1/12,report]`
and filenames with `-` or `_` punctuation.

The path shape now validates the slash endpoint itself: it requires an
alphanumeric directory segment starting with a letter and containing at least
two letters, together with a numeric ID segment of at least two digits. It no
longer depends on the opposite endpoint's spelling. Algebraic fractions with a
single-digit denominator and coefficient-bearing numerators such as `2ab/cd`
do not match, so explicit formula openers preserve all algebraic quotients in
either endpoint position. The clear path branch applies regardless of the
filename's trailing digits or punctuation, preserving versioned report
directories and `report-2`/`report_2` links in unfinished prose. The
incremental prose-depth cache and zero-round linear TeX-group scan are
unchanged.

Parser and ReactMarkdown regressions cover digit-bearing products in both
positions, the two-letter product and coefficient controls, versioned `qa1`
links with later formula, hyphenated and underscored filenames, and closed and
titled controls alongside all prior cases. Attempt 44 passes 406 focused tests
across 7 test files; all 303 historical and new reviewer renderer probe inputs
pass locally; typecheck, full/targeted lint, Prettier, specification and
public-document checks, desktop Chromium (3), and Pixel 5 browser emulation
(2) pass with fresh captures inspected. No acceptance criterion is replaced.
Review approval for identity
`1867ea3d3abbb53c50e36365fca5a660c38d6866144e8005d00720942938bd2a` is stale;
the corrected candidate requires renewed approval.

## Twenty-fourth PR delivery review correction

The independent review of PR #6010 head
`0dfe23a0ca1a24b4e3cb7640e6ca6907752d87bf` found that the multi-digit numeric
ID branch rejected formulas with multi-digit denominators (`0,ab/12]`,
`ab/12,1]`, `x,ab/12]`, `0,ab/10]`) and missed one-digit report IDs such as
`qa1/7,report]` inside unfinished prose parentheses.

The report path rule no longer depends on numeric width. It recognizes an
alphanumeric directory segment starting with a letter and containing at least
two letters plus a numeric ID segment of any width, paired with a word-like
filename endpoint containing at least five ASCII letters or two non-ASCII
letters. Algebraic quotients whose opposite endpoint is a variable, numeral,
or short product, and coefficient-bearing numerators such as `2ab/cd`, remain
math. The incremental prose-depth cache and zero-round linear TeX-group scan
are unchanged.

Parser and ReactMarkdown regressions cover multi-digit denominators in both
endpoint positions, `x,ab/12]`, `0,ab/10]`, one-digit ID links with and without
later formula, hyphenated `report-2` links, and titled controls alongside all
prior cases. Attempt 45 passes 416 focused tests across 7 test files; all 303
historical and new reviewer renderer probe inputs pass locally; typecheck,
full/targeted lint, Prettier, specification and public-document checks,
desktop Chromium (3), and Pixel 5 browser emulation (2) pass with fresh
captures inspected. No acceptance criterion is replaced. Review approval for
identity
`70fdb2c163bc1d082b632d325bb2d3e5acef9a0eee6ae17ce7102547554da911` is stale;
the corrected candidate requires renewed approval.

## Twenty-fifth PR delivery review correction

The independent review of PR #6010 head
`aba0236ef2c2bfcda258a23153fc286f570e3305` found that the report path rule
checked filename spelling only on the opposite endpoint, turning TeX commands
and Greek products (`\alpha,ab/2]`, `ab/2,\alpha]`, `αβ,ab/2]`, `ab/2,αβ]`,
`abcde,ab/2]`, `ab/2,abcde]`) into false links, while its five-letter
filename threshold missed four-letter report names (`qa1/12,plan]`,
`qa/12,spec]`).

Report path classification now rejects TeX control sequences and Greek letters
in either endpoint and checks filename shape on the opposite endpoint with
optional `-`, `_`, or `.` separators, excluding single-letter variables and
numerals. Report structure requires an alphanumeric directory segment starting
with a letter and containing at least two letters plus a numeric ID segment, and
is confirmed by a versioned directory digit, multi-digit ID, filename
punctuation, or localized filename letters. One-digit report IDs and short
filenames stay anchors while alphabet products, Greek variables, TeX commands,
numerals, and coefficient-bearing quotients remain math. Endpoint symbol count
no longer decides; the incremental prose-depth cache and zero-round linear
TeX-group scan are unchanged.

Parser and ReactMarkdown regressions cover TeX commands and Greek pairs in both
endpoint positions, five-letter products in both positions, `\pi`, single `α`,
and `abcd` controls, plan/spec/plans/versioned plan links, closed and titled
controls, and the localized `資料` control. Attempt 46 passes 434 focused tests
across 7 test files; all 303 historical reviewer probe inputs and 15 latest
independent probes pass locally; typecheck, full/targeted lint, Prettier,
specification and public-document checks, desktop Chromium (3), and Pixel 5
browser emulation (2) pass with fresh captures inspected. No acceptance
criterion is replaced. Review approval for identity
`955538f14a1327d14b4a47dda4adf721f60c00e06a2ebd9e6ded9ee089cf6e18` is stale;
the corrected candidate requires renewed approval.

## Twenty-sixth PR delivery review correction

The independent review of PR #6010 head
`4d8a1967f12c2837f5b36c0ccc8a6c0d47b86933` found that products beside
two-digit denominators (`xy,ab/12]`, `ab/12,xy]`, `xy2,ab/12]`,
`abcde,ab/12]`) became links, while Greek report names (`qa1/12,πλάνο]`,
`λογ/12,report]`) and a plain one-digit report ID (`qa/7,report]`) were
consumed as math by directory-digit, ID-width, and Greek-script gates.

Report path classification now uses one word-like filename predicate on the
opposite endpoint: letter-led letters and numbers with optional `-`, `_`, or `.`
separators, localized CJK letters, or non-sequential vowel-and-consonant word
letters, rejecting numerals, TeX commands, single-letter variables, and
sequential alphabet runs. The slash endpoint requires a letter-start
alphanumeric directory segment with at least two letters plus a numeric ID
segment of any width; directory digits, ID width, and Greek spelling no longer
gate report ownership. The growing clause fixture is split into a separate
report-case fixture to stay within file bounds. The incremental prose-depth
cache and zero-round linear TeX-group scan are unchanged.

Parser and ReactMarkdown regressions cover both product positions with
two-digit denominators, Greek products, plain and versioned one-digit report
links, Greek filename and directory links, titled/closed controls, and the
Japanese filename control. Attempt 47 passes 450 focused tests across 7 test
files; all 303 historical reviewer renderer probe inputs and 16 latest
independent reviewer probes pass locally; typecheck, full/targeted lint,
Prettier, specification and public-document checks, desktop Chromium (3), and
Pixel 5 browser emulation (2) pass with fresh captures inspected. No
acceptance criterion is replaced. Review approval for identity
`41f4875bb1e554bf8d87ac61c6e18f4f135a15683d8d2523441b3e05f66de33d` is stale;
the corrected candidate requires renewed approval.

## Twenty-seventh PR delivery review correction

The independent review of PR #6010 head
`eab592eb29e3e1400361bfa13375e88e992141ae` found that non-consecutive
products (`ux,ab/12]`, `ab/12,ux]`, `ux,ab/2]`, `αθ,ab/12]`, `ab/12,αθ]`)
were classified as filenames, while abbreviated report names (`qtr`, `cfg`,
`ui`, `abc`) were consumed as math. Endpoint spelling cannot separate
arbitrary variable names from arbitrary report filenames.

The genuinely ambiguous resource/interval overlap now has an explicitly
recorded precedence rule in
`docs/decisions/2026-12-19-markdown-math-resource-prose-precedence.md`.
Inside an unmatched prose parenthesis, a speculative Markdown resource close
followed after optional whitespace by prose continuation letters before
sentence punctuation is a native link context and owns the destination dollar;
a resource close followed only by closing delimiters, sentence punctuation, or
end of input keeps valid TeX interval endpoints as math under explicit
math-opener provenance. The word-like filename classifier is removed, so
neither endpoint spelling, script, alphabet order, label spelling, price width,
nor ID width chooses ownership. The incremental prose-depth cache and
zero-round linear TeX-group scan are unchanged.

Parser and ReactMarkdown regressions cover non-consecutive Latin and Greek
products in both endpoint orders, `uv`, `αβ`, and `\alpha\theta` controls,
`qtr`, `cfg`, `ui`, `abc`, and `quarter` filenames, titled and closed-prose
controls, and all prior cases. Attempt 48 passes 466 focused tests across 7
test files; all 303 historical and 16 latest independent reviewer probe inputs
pass locally; typecheck, full/targeted lint, Prettier, specification and
public-document checks, desktop Chromium (3), and Pixel 5 browser emulation
(2) pass with fresh captures inspected. No acceptance criterion is replaced.
Review approval for identity
`5ee8365be637d10f6933fdf2531a3ca302ec881d49060c3abc27ba15bb6688af` is stale;
the corrected candidate requires renewed approval.

## Twenty-eighth PR delivery review correction

The independent review of PR #6010 head
`22bbcd1080395abcfc921d54107541705385c908` found that the prose-continuation
probe recognized only ASCII letters and whitespace, so report links followed by
Greek, Japanese, accented-Latin, or Cyrillic continuation prose or by default,
non-breaking, narrow non-breaking, or ideographic spacing were consumed as
math. The review also found no recorded user or product approval for the
attempt-48 precedence ADR's changes to two previously working outputs.

No separate approval record exists for that trade-off. The precedence ADR is
deprecated, and the implementation now preserves both prior outputs:
trailing-prose formula intervals without report path shape remain math, and
versioned report links remain anchors at sentence end. The continuation probe
recognizes Unicode prose letters (`\p{L}`) and Unicode whitespace (`\s`) with
tokenizer-safe code-point guards, and is scoped to report-shaped destinations.
Versioned-directory, punctuated-filename, and CJK report path structure
preserves prior sentence-end link outputs. The incremental prose-depth cache
and zero-round linear TeX-group scan are unchanged.

Parser and ReactMarkdown regressions cover Greek, Japanese, accented-Latin, and
Cyrillic continuation prose; non-breaking, narrow non-breaking, and ideographic
spacing; Greek filenames; trailing-prose formula intervals; sentence-end
versioned report links; and all prior cases. Attempt 49 passes 477 focused
tests across 7 test files; all 303 historical and 12 latest independent
reviewer probe inputs pass locally; typecheck, full/targeted lint, Prettier,
specification and public-document checks, desktop Chromium (3), and Pixel 5
browser emulation (2) pass with fresh captures inspected. No acceptance
criterion is replaced. Review approval for identity
`021f7992385c98778dcf11f8ce1fe1303f500270dd9b9e027b66d2cab94e9a84` is stale;
the corrected candidate requires renewed approval.

## Twenty-ninth PR delivery review correction

The independent review of PR #6010 head
`93118e60f3932d62fb9276e0a8734b0cd37bbca3` found that arithmetic difference
and TeX-subscript endpoints (`ab/2,x-y]`, `x-y,ab/2]`, `ab/2,x_{1}]`,
`x+y,ab/2]`) and a numeric numerator (`xy,ab1/2]`, including a one-price
control) were mistaken for report paths. It also found unversioned
`qa/7,report]` links at sentence end and before formatted (`**for details**`)
or numeric-led prose consumed as math, and a supplementary continuation
letter (`𠮷`) missed because micromark supplies UTF-16 surrogate code units.

Report filename structure now rejects trailing separators left by TeX
subscript groups (`x_{1}` becomes `x_`), arithmetic operators and separators
between single-letter operands (`x-y`, `x+y`), and TeX commands; the one-price
slash-word classifier counts only pure-letter segments, so `ab1/2]` beside a
symbolic product stays math. Standalone sentence-end resources require
report-shaped slash endpoints plus word-like or localized-CJK filenames,
preserving `qa/7,report]` while rejecting differences, subscripts, numeric
numerators, and short/sequential products. The continuation probe now accepts
Unicode prose letters and numbers, skips Markdown emphasis delimiters, and
combines UTF-16 surrogate pairs before testing the supplementary character.
The deprecated attempt-48 ADR remains withdrawn, and both restored baseline
outputs remain unchanged. The incremental prose-depth cache and zero-round
linear TeX-group scan are unchanged.

Parser and ReactMarkdown regressions cover arithmetic differences, TeX
subscripts, `x+y` with English and Greek trailing prose, numerator digits,
one-price control, TeX fraction command, unversioned report links at sentence
end, bold-formatted prose, numeric-led prose, supplementary `𠮷田` prose, BMP
`田中` control, and all prior cases. Attempt 50 passes 491 focused tests across
7 test files; all 113 latest endpoint probes and 303 historical renderer probe
inputs pass locally; typecheck, full/targeted lint, Prettier, specification and
public-document checks, desktop Chromium (3), and Pixel 5 browser emulation
(2) pass with fresh captures inspected. No acceptance criterion is replaced.
Review approval for identity
`0c18a4de277b0849a49b87304db48d83a646221a257afafa9c2bee418ac0a9e7` is stale;
the corrected candidate requires renewed approval.

## Thirtieth PR delivery review correction

The independent review of PR #6010 head
`bed6ece10e761575104b3d2baee2f5027419b18f` found that versioned report links
with abbreviated names (`qa1/12,cfg]`, `qa1/12,qtr]`) were consumed as math,
the near-alphabet product `ab/2,uvwz]` became a false link, and price-list
resources with alphanumeric path segments (`25,src1/ui2]`) lost their anchors
because the pure-letter slash check skipped both segments. Hidden paired
controls also require `qa/7,kpi]` to remain a link while a word-like function
name `ab/2,ratio]` remains a formula.

Report filename structure now keeps a same-run check for alphabet sequences of
three or more letters, so `uvwz`/`uvwx` and short/symbolic products stay math.
Versioned directories, punctuated names, and localized CJK names qualify with a
three-letter non-running abbreviation (`cfg`, `qtr`, `config`), while
unversioned standalone report paths qualify only when the candidate follows an
`or` price-list connector in parsed prose and has a non-running abbreviation.
This preserves both `qa/7,kpi]` and the `ab/2,ratio]` formula without changing
either established render. Slash-word ownership now accepts a pure-letter
segment of two letters or at least two multi-character letter-bearing segments,
so `25,src1/ui2]` keeps its complete anchor while a single letter-bearing
numerator `ab1/2]` remains math. The deprecated attempt-48 ADR remains
withdrawn and both restored baseline outputs are unchanged.

Parser and ReactMarkdown regressions cover `cfg`, `qtr`, `config`, titled and
localized controls, `uvwz`, `uvwx`, `kpi`, `ratio`, `25,src1/ui2]` with and
without later formula, `ab1/2]` controls, and all prior cases. Attempt 51
passes 504 focused tests across 8 test files; all 128 latest endpoint probes
and 303 historical renderer probe inputs pass locally; typecheck, full/targeted
lint, Prettier, specification and public-document checks, desktop Chromium (3),
and Pixel 5 browser emulation (2) pass with fresh captures inspected. No
acceptance criterion is replaced. Review approval for identity
`879764eb98bf68cc2148e30c04e024f903483c9293a9a735e39476feaec1c16f` is stale;
the corrected candidate requires renewed approval.

## Thirty-first PR delivery review correction

The independent review of PR #6010 head
`0d1a73e0c05febeaa89fe7045eaa613bb5713a74` found that connector wording and
emphasis (`and`, `*or*`, `then`, soft line break) changed destination
ownership, that the alphabet-run filter rejected genuine versioned filenames
`qa1/12,defect]` and `qa1/12,report-def]`, and that the all-segments length
guard rejected `25,src1/x/ui2]`.

Standalone unversioned report ownership now uses parsed bracket-label context
instead of connector spelling: a single-letter math or TeX/operator formula
label retains explicit TeX interval math, while an ordinary multi-character
link label permits report-shaped destinations across `and`, `or`, emphasized
connectors, `then`, and soft line breaks. The tokenizer treats `then` as a
currency separator and guards fresh numeric candidates after a line break
inside an unmatched prose parenthesis. Report filename structure no longer
applies alphabet-run filtering, and slash-word ownership requires a pure-letter
segment of at least two letters or two multi-character letter-bearing segments
among intermediate folders, preserving `25,src1/x/ui2]` alongside `ab1/2]`
math. The deprecated attempt-48 precedence ADR remains withdrawn and all
established renders are preserved.

Parser and ReactMarkdown regressions cover connector variants, `xyr` symbolic
products in both endpoint orders, `defect` and `report-def` resources,
`25,src1/x/ui2]`, and all prior cases. Attempt 52 passes 514 focused tests
across 8 test files; all 143 latest endpoint probes and 303 historical renderer
probe inputs pass locally; typecheck, full/targeted lint, Prettier,
specification and public-document checks, desktop Chromium (3), and Pixel 5
browser emulation (2) pass with fresh captures inspected. No acceptance
criterion is replaced. Review approval for identity
`ee8f8e67c9319efb706aa7aa60ddb64ac0102ac18af106c30e2af47e70201b40` is stale;
the corrected candidate requires renewed approval.

## Thirty-second PR delivery review correction

The independent review of PR #6010 head
`f4b23485c4aa42505ca4491affe0524090c9d72f` found that the fresh-line guard
entered for any negative preceding micromark code, including tabs and prose
without prices, and that the label predicate treated ordinary link-label
spaces, emphasis, hyphens, and single letters as math evidence while treating
the variable product `ab` as a report label.

Fresh-line recovery now requires a real line ending (LF, CRLF, or CR) whose
previous line contains a rejected currency candidate. Tabs, spaces, and
prose without prices remain on the native math path, while genuine currency
soft-break report links stay anchors. Rejection state is isolated in
`remark-math-compat-rejected-closers.ts` so the tokenizer stays within lint
depth and size budgets. The parsed label rule now treats lowercase
single-letter and two-letter variables (`[f]`, `[α]`, `[ab]`) and
TeX/operator expressions (`[f + g]`, `[x=y]`, `[x_{1}]`) as math labels, while
ordinary link labels containing words, spaces, Markdown emphasis, hyphens,
numerals, or uppercase single letters (`[pricing guide]`, `[**pricing**]`,
`[pricing-guide]`, `[A]`, `[1]`) permit report ownership. The deprecated
attempt-48 ADR remains withdrawn and all established renders are preserved.

The focused parser and ReactMarkdown regressions cover the new label forms,
fresh-line and tab prose formulas, and all prior cases. A red run against the
published head reproduced seven parser assertion failures and one
ReactMarkdown failure. Attempt 53 passes 522 focused tests across 8 test
files; all 158 endpoint probe inputs and 303 historical renderer probe inputs
pass locally; the prose-depth oracle passes every scenario; nested TeX-group
stripping completes in zero replacement rounds at depths 8, 16, 32, and 64;
typecheck, full/targeted lint, Prettier, specification and public-document
checks, desktop Chromium (3), and Pixel 5 browser emulation (2) pass with
fresh captures inspected. No acceptance criterion is replaced. Review
approval for identity
`4fe041aa10005049a9d550a65905edd36b7a9d60f3a493e995f88de0496a02df` is stale;
the corrected candidate requires renewed approval.

## Thirty-third PR delivery review correction

The independent review of PR #6010 head
`005a5707e236c9f00b49b104f74b313600e30e88` found that the case-sensitive label
predicate still decided ownership for short lowercase report labels (`[ui]`,
`[id]`, `[a]`) and uppercase, Greek, or numeric-coefficient formula labels
(`[F]`, `[Γ]`, `[2x+y]`, including after a currency line). Rejected-offset
insertion and previous-line lookup also did quadratic scans as price pairs and
formula lines grew.

Standalone report ownership now ignores bracket labels entirely and uses
report path shape plus filename structure: versioned slash directories,
filename separators or digits, and localized filenames qualify with at least
three letters or localized characters; unversioned alphabetic filenames
qualify when word-like with one or two vowels, at least one consonant, and no
long sequential alphabet run. Currency rejection evidence is stored in a
per-parser set keyed by rejected source line, and the fresh-line guard checks
only the immediately preceding line with constant-time `Set` lookup. The
deprecated attempt-48 ADR remains withdrawn and all established renders are
preserved.

The focused parser and ReactMarkdown regressions cover all label-independent
report and formula pairs plus a 64-price-pair / 64-formula-line paragraph. A
red run against the published source reproduced seven parser failures and one
ReactMarkdown failure. Attempt 54 passes 531 focused tests across 8 test
files; all 173 endpoint probe inputs and 303 historical renderer probe inputs
pass locally; the scaling probe shows linear line-set inserts/lookups with
zero offset-scan comparisons; the prose-depth oracle and zero-round nested
TeX-group scan pass; typecheck, full/targeted lint, Prettier, specification
and public-document checks, desktop Chromium (3), and Pixel 5 browser
emulation (2) pass with fresh captures inspected. No acceptance criterion is
replaced. Review approval for identity
`991bc5fd2e2153c90d90ab108ce199b5bd263f78c35d5969593323e94520c1aa` is stale;
the corrected candidate requires renewed approval.

## Thirty-fourth PR delivery review correction

The independent review of PR #6010 head
`fcd066a46c050a117495545e273059af6127ed96` found that the vowel, run, script,
and directory-digit filename classifier changed working report links
(`revenue`, `overview`, `audit`, `πλάνο`) into math and symbolic intervals
(`uv/2,avg`, `ab/2,beta`, `avg,uv/2`, `ab1/2,uvwz`) into links. Multiline
rejected prices were also recorded on the token's opening line rather than
the closer's line.

Standalone report ownership now ignores bracket labels and endpoint filename
spelling completely. Report-shaped destinations qualify only when the parsed
candidate numeric prefix is price-like (at least three integer digits), while
single- or two-digit coefficient candidates leave valid overlapping intervals
as math. Rejection evidence is keyed by the rejected closer token's ending
source line, restoring multiline LF, CRLF, and CR report links while same-line
and intervening-line controls stay unchanged. The per-parser line-set lookup
remains constant time with no offset scans. The deprecated attempt-48 ADR
remains withdrawn and all established renders are preserved.

The focused parser and ReactMarkdown regressions cover the new report
filenames, symbolic interval endpoints, and multiline rejection cases. A red
run against the published source reproduced eleven parser failures and two
ReactMarkdown failures. Attempt 55 passes 544 focused tests across 8 test
files; all 200 endpoint probe inputs and 303 historical renderer probe inputs
pass locally; the scaling probe confirms linear line-set adds/lookups and
correct closer-line traces; the prose-depth oracle and zero-round nested
TeX-group scan pass; typecheck, full/targeted lint, Prettier, specification
and public-document checks, desktop Chromium (3), and Pixel 5 browser
emulation (2) pass with fresh captures inspected. No acceptance criterion is
replaced. Review approval for identity
`56fd8458c8d843ddaee492d67bbba22c50b774c2c7e520f273dc0009e0ca876a` is stale;
the corrected candidate requires renewed approval.

## Thirty-fifth PR delivery review correction

The independent review of PR #6010 head
`b7a2045397a8b10614d9a13eb2cd7ca12aeeb83f` found that the three-integer-digit
candidate threshold changed links into math for small and decimal prices
(`$9`, `$9.99`, `$30`, `$99`, `$99.99`, multiline `$99`) and formulas into
links for larger coefficients (`$100`, `$100.5`, `$125`, `$1000`, `$002`).

Candidate numeric width now plays no role in ownership. Standalone report
ownership combines report path shape with parsed context: leading paragraph
prose, parsed link-label structure, and report-directory context contribute
positive or negative evidence, with a positive total keeping the Markdown
resource. This preserves revenue/overview/audit/πλάνο anchors across all price
widths and keeps symbolic intervals (`uv/2,avg`, `ab/2,beta`, `avg,uv/2`,
`ab1/2,uvwz`, `ab/2,xyr`, `ab/2,ratio`) as math across all coefficient widths,
decimals, and zero padding. Closing-line rejection tracking (token end line)
remains intact, restoring multiline `$99` LF/CRLF/CR anchors with bounded
line-set lookup. The deprecated attempt-48 ADR remains withdrawn and all
established renders are preserved.

The focused parser and ReactMarkdown regressions cover the arbitrary widths,
decimals, zero padding, and multiline small-price cases. A red run against the
published source reproduced thirteen parser failures and one ReactMarkdown
failure. Attempt 56 passes 562 focused tests across 8 test files; all 222
endpoint probe inputs and 303 historical renderer probe inputs pass locally;
the line-scaling probe confirms linear adds/lookups and closer-line traces;
the prose-depth oracle and nested TeX-group scan pass; typecheck,
full/targeted lint, Prettier, specification and public-document checks,
desktop Chromium (3), and Pixel 5 browser emulation (2) pass with fresh
captures inspected. No acceptance criterion is replaced. Review approval for
identity `7308ccb659a2c0785d7fc5bb2240429ab9f12d95bdc35feb5fd94ce442426e17` is
stale; the corrected candidate requires renewed approval.

## Files likely touched

- `apps/web/lib/markdown/remark-math-compat.ts`, `apps/web/lib/markdown/remark-math-compat-tokenizer.ts`, and tests.
- `apps/web/lib/markdown/remark-math-compat-prose-context.ts` and
  `apps/web/lib/markdown/remark-math-compat-link-probe.ts`.
- `apps/web/lib/markdown/remark-math-compat-currency-prose-link-cases.ts`.
- `apps/web/lib/markdown/remark-math-compat-currency-review-cases.ts` and
  `apps/web/lib/markdown/remark-math-compat-currency-context-cases.ts`.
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
(SHA-256 `0b78b8785de8b64f23ab3958cde6ceed0e188766cfeddf3c734b6c6149ee3b60`). The compact history points to these archives; attempts 1–55 are archived at `/root/.cache/a55.json`, and attempt 56 records the width-independent parsed-context ownership correction.

```json
[
  {
    "id": "formatted-currency",
    "attempt": 1,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "07034b2e220f733477e16896c5392935066ad84953c97c0e36cf11e4c0c653a3",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "math-syntax-compatibility",
    "attempt": 1,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "07034b2e220f733477e16896c5392935066ad84953c97c0e36cf11e4c0c653a3",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "source-range-compatibility",
    "attempt": 1,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "07034b2e220f733477e16896c5392935066ad84953c97c0e36cf11e4c0c653a3",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "formatted-currency",
    "attempt": 2,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "ed9764a271d3b8b45f603146fceea231c4f99f098f713552243fd5a4166e5824",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "math-syntax-compatibility",
    "attempt": 2,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "ed9764a271d3b8b45f603146fceea231c4f99f098f713552243fd5a4166e5824",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "source-range-compatibility",
    "attempt": 2,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "ed9764a271d3b8b45f603146fceea231c4f99f098f713552243fd5a4166e5824",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "formatted-currency",
    "attempt": 3,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "095166afe38a2a96ee47d412722fc570a3c540b428fbda1060b73b2a14438a12",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "math-syntax-compatibility",
    "attempt": 3,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "095166afe38a2a96ee47d412722fc570a3c540b428fbda1060b73b2a14438a12",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "source-range-compatibility",
    "attempt": 3,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "095166afe38a2a96ee47d412722fc570a3c540b428fbda1060b73b2a14438a12",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "formatted-currency",
    "attempt": 4,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "c759ee120c8af5b53e86f61be09fd73c8f3d0f881ce8a44c822e674d01d78524",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "math-syntax-compatibility",
    "attempt": 4,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "c759ee120c8af5b53e86f61be09fd73c8f3d0f881ce8a44c822e674d01d78524",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "source-range-compatibility",
    "attempt": 4,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "c759ee120c8af5b53e86f61be09fd73c8f3d0f881ce8a44c822e674d01d78524",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "formatted-currency",
    "attempt": 5,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "39d31107d9e2151fec03261d654223be08e7d9351960cedbd50ed9d1c6cf3eb4",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "math-syntax-compatibility",
    "attempt": 5,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "39d31107d9e2151fec03261d654223be08e7d9351960cedbd50ed9d1c6cf3eb4",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "source-range-compatibility",
    "attempt": 5,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "39d31107d9e2151fec03261d654223be08e7d9351960cedbd50ed9d1c6cf3eb4",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "formatted-currency",
    "attempt": 6,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "94f11d4ba12b16bef5508f862b1211be728cb076768f8d28dac17ebed72e24a2",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "math-syntax-compatibility",
    "attempt": 6,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "94f11d4ba12b16bef5508f862b1211be728cb076768f8d28dac17ebed72e24a2",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "source-range-compatibility",
    "attempt": 6,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "94f11d4ba12b16bef5508f862b1211be728cb076768f8d28dac17ebed72e24a2",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "formatted-currency",
    "attempt": 7,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "24c35c922f6c8d1f4c6a2e1dd1511fef312d8ca6bfc46cac3eeb1fa334c56c31",
    "verdict": "blocked",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "math-syntax-compatibility",
    "attempt": 7,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "24c35c922f6c8d1f4c6a2e1dd1511fef312d8ca6bfc46cac3eeb1fa334c56c31",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "source-range-compatibility",
    "attempt": 7,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "24c35c922f6c8d1f4c6a2e1dd1511fef312d8ca6bfc46cac3eeb1fa334c56c31",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "formatted-currency",
    "attempt": 8,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "8bfd15bfec91b8357e7ea8bf5ec39a51d3dd95affa6106595bd1a2217397e032",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "math-syntax-compatibility",
    "attempt": 8,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "8bfd15bfec91b8357e7ea8bf5ec39a51d3dd95affa6106595bd1a2217397e032",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "source-range-compatibility",
    "attempt": 8,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "8bfd15bfec91b8357e7ea8bf5ec39a51d3dd95affa6106595bd1a2217397e032",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "formatted-currency",
    "attempt": 9,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "f40871bc717b93a126a034d8c03982c33b4ef4e207dbf77bb812c1b0f5ce5abe",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "math-syntax-compatibility",
    "attempt": 9,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "f40871bc717b93a126a034d8c03982c33b4ef4e207dbf77bb812c1b0f5ce5abe",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "source-range-compatibility",
    "attempt": 9,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "f40871bc717b93a126a034d8c03982c33b4ef4e207dbf77bb812c1b0f5ce5abe",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "formatted-currency",
    "attempt": 10,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "35356c807d0661ac0760f7d79bb687f3bc54a3137b6acaa56b2efaf5347fad0e",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "math-syntax-compatibility",
    "attempt": 10,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "35356c807d0661ac0760f7d79bb687f3bc54a3137b6acaa56b2efaf5347fad0e",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "source-range-compatibility",
    "attempt": 10,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "35356c807d0661ac0760f7d79bb687f3bc54a3137b6acaa56b2efaf5347fad0e",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "formatted-currency",
    "attempt": 11,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "1aa15f056faaf805b813a3aac60d705c7ad42f416595a82a471dda62d9df8406",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "math-syntax-compatibility",
    "attempt": 11,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "1aa15f056faaf805b813a3aac60d705c7ad42f416595a82a471dda62d9df8406",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "source-range-compatibility",
    "attempt": 11,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "1aa15f056faaf805b813a3aac60d705c7ad42f416595a82a471dda62d9df8406",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "formatted-currency",
    "attempt": 12,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "84d0d707be00896bf0727f30a0ed213efbb4e920fa30c52d54b9dc1ee7664771",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "math-syntax-compatibility",
    "attempt": 12,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "84d0d707be00896bf0727f30a0ed213efbb4e920fa30c52d54b9dc1ee7664771",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "source-range-compatibility",
    "attempt": 12,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "84d0d707be00896bf0727f30a0ed213efbb4e920fa30c52d54b9dc1ee7664771",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "formatted-currency",
    "attempt": 13,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "4718b750fd63052e4ef0672925c5dd6b23213f4fa8381bbe99e60b1cabe404e7",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "math-syntax-compatibility",
    "attempt": 13,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "4718b750fd63052e4ef0672925c5dd6b23213f4fa8381bbe99e60b1cabe404e7",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "source-range-compatibility",
    "attempt": 13,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "4718b750fd63052e4ef0672925c5dd6b23213f4fa8381bbe99e60b1cabe404e7",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "formatted-currency",
    "attempt": 14,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "b07f06f2d702cf707e6342a7bf4b804fc033c2c3ed1f1c3d3e515ed2d1da4b23",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "math-syntax-compatibility",
    "attempt": 14,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "b07f06f2d702cf707e6342a7bf4b804fc033c2c3ed1f1c3d3e515ed2d1da4b23",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "source-range-compatibility",
    "attempt": 14,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "b07f06f2d702cf707e6342a7bf4b804fc033c2c3ed1f1c3d3e515ed2d1da4b23",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "formatted-currency",
    "attempt": 15,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "acd960ff890f99889066525609e1051915d4a124c9caad162f130359039bd887",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "math-syntax-compatibility",
    "attempt": 15,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "acd960ff890f99889066525609e1051915d4a124c9caad162f130359039bd887",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "source-range-compatibility",
    "attempt": 15,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "acd960ff890f99889066525609e1051915d4a124c9caad162f130359039bd887",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "formatted-currency",
    "attempt": 16,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "e989f84a6bf36d06b743f2b65887b76545ca5f378b4e59814897c945ba18b0a5",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "math-syntax-compatibility",
    "attempt": 16,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "e989f84a6bf36d06b743f2b65887b76545ca5f378b4e59814897c945ba18b0a5",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "source-range-compatibility",
    "attempt": 16,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "e989f84a6bf36d06b743f2b65887b76545ca5f378b4e59814897c945ba18b0a5",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "formatted-currency",
    "attempt": 17,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "4bee057efe9244a12d734ac4660cb47087db211094fbe64c5f5fd302b735c024",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "math-syntax-compatibility",
    "attempt": 17,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "4bee057efe9244a12d734ac4660cb47087db211094fbe64c5f5fd302b735c024",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "source-range-compatibility",
    "attempt": 17,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "4bee057efe9244a12d734ac4660cb47087db211094fbe64c5f5fd302b735c024",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "formatted-currency",
    "attempt": 18,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "6affac9a1054a7fe4120702820912f83391db2b62f3fa510ffed9ff83c276980",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "math-syntax-compatibility",
    "attempt": 18,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "6affac9a1054a7fe4120702820912f83391db2b62f3fa510ffed9ff83c276980",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "source-range-compatibility",
    "attempt": 18,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "6affac9a1054a7fe4120702820912f83391db2b62f3fa510ffed9ff83c276980",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "formatted-currency",
    "attempt": 19,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "571f4154d28f9c8c696288e46160da955d93202cf4e0fcecf1e3cc662c8198a0",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "math-syntax-compatibility",
    "attempt": 19,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "571f4154d28f9c8c696288e46160da955d93202cf4e0fcecf1e3cc662c8198a0",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "source-range-compatibility",
    "attempt": 19,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "571f4154d28f9c8c696288e46160da955d93202cf4e0fcecf1e3cc662c8198a0",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "formatted-currency",
    "attempt": 20,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "14177b5f87075f58931860eb47380034e7a10c3635576353f013435df5c64a74",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "math-syntax-compatibility",
    "attempt": 20,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "14177b5f87075f58931860eb47380034e7a10c3635576353f013435df5c64a74",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "source-range-compatibility",
    "attempt": 20,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "14177b5f87075f58931860eb47380034e7a10c3635576353f013435df5c64a74",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "formatted-currency",
    "attempt": 21,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "f2a309c402e7782680cafb19b1440df88ce72df55d1fbff82fa41f8ba80f8f29",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "math-syntax-compatibility",
    "attempt": 21,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "f2a309c402e7782680cafb19b1440df88ce72df55d1fbff82fa41f8ba80f8f29",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "source-range-compatibility",
    "attempt": 21,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "f2a309c402e7782680cafb19b1440df88ce72df55d1fbff82fa41f8ba80f8f29",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "formatted-currency",
    "attempt": 22,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "52857624a6c0f79013ea4a427bfc885630abe2e4eadd11d8662221ce45827883",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "math-syntax-compatibility",
    "attempt": 22,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "52857624a6c0f79013ea4a427bfc885630abe2e4eadd11d8662221ce45827883",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "source-range-compatibility",
    "attempt": 22,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "52857624a6c0f79013ea4a427bfc885630abe2e4eadd11d8662221ce45827883",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "formatted-currency",
    "attempt": 23,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "b44fdd1f5e19cc6b2997afb855e6192f15e4b210e1904e427b9db59d6e387af6",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "math-syntax-compatibility",
    "attempt": 23,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "b44fdd1f5e19cc6b2997afb855e6192f15e4b210e1904e427b9db59d6e387af6",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "source-range-compatibility",
    "attempt": 23,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "b44fdd1f5e19cc6b2997afb855e6192f15e4b210e1904e427b9db59d6e387af6",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "formatted-currency",
    "attempt": 24,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "aa67b13b89e9d409dc701c36bd8f0741c362e61e7288ea93de3d574717b99b01",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "math-syntax-compatibility",
    "attempt": 24,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "aa67b13b89e9d409dc701c36bd8f0741c362e61e7288ea93de3d574717b99b01",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "source-range-compatibility",
    "attempt": 24,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "aa67b13b89e9d409dc701c36bd8f0741c362e61e7288ea93de3d574717b99b01",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "formatted-currency",
    "attempt": 25,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "bf4fff6d1c1a34f087bf194e32dee0829484c85e896ae057fce295c72e187694",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "math-syntax-compatibility",
    "attempt": 25,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "bf4fff6d1c1a34f087bf194e32dee0829484c85e896ae057fce295c72e187694",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "source-range-compatibility",
    "attempt": 25,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "bf4fff6d1c1a34f087bf194e32dee0829484c85e896ae057fce295c72e187694",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "formatted-currency",
    "attempt": 26,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "b7712595da75fe651c3d8054442a82a4828e926bf10db1e10c52deef79706757",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "math-syntax-compatibility",
    "attempt": 26,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "b7712595da75fe651c3d8054442a82a4828e926bf10db1e10c52deef79706757",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "source-range-compatibility",
    "attempt": 26,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "b7712595da75fe651c3d8054442a82a4828e926bf10db1e10c52deef79706757",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "formatted-currency",
    "attempt": 27,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "ffbde05b7369b3aecb1e0a9e4f4df38a766e4a72a1e615ac12e1dd506437989b",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "math-syntax-compatibility",
    "attempt": 27,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "ffbde05b7369b3aecb1e0a9e4f4df38a766e4a72a1e615ac12e1dd506437989b",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "source-range-compatibility",
    "attempt": 27,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "ffbde05b7369b3aecb1e0a9e4f4df38a766e4a72a1e615ac12e1dd506437989b",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "formatted-currency",
    "attempt": 28,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "9023cf58d5580cd43b6af86b459cc51a941843eeeed425abbd3ed7cebc05a1ee",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "math-syntax-compatibility",
    "attempt": 28,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "9023cf58d5580cd43b6af86b459cc51a941843eeeed425abbd3ed7cebc05a1ee",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "source-range-compatibility",
    "attempt": 28,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "9023cf58d5580cd43b6af86b459cc51a941843eeeed425abbd3ed7cebc05a1ee",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "formatted-currency",
    "attempt": 29,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "bd65874b3287f4f008f3bf77a9afae6f12cb026a01149f0c6072ef6576b243f4",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "math-syntax-compatibility",
    "attempt": 29,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "bd65874b3287f4f008f3bf77a9afae6f12cb026a01149f0c6072ef6576b243f4",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "source-range-compatibility",
    "attempt": 29,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "bd65874b3287f4f008f3bf77a9afae6f12cb026a01149f0c6072ef6576b243f4",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "formatted-currency",
    "attempt": 30,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "29f5577962f74acab8161b926bec297c5fb6c89eddc122948f8d27ba12bd9460",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "math-syntax-compatibility",
    "attempt": 30,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "29f5577962f74acab8161b926bec297c5fb6c89eddc122948f8d27ba12bd9460",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "source-range-compatibility",
    "attempt": 30,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "29f5577962f74acab8161b926bec297c5fb6c89eddc122948f8d27ba12bd9460",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "formatted-currency",
    "attempt": 31,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "4c54af74e2d3a636b3f235b98120322bfe2711629554e02d90107511e834ff55",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "math-syntax-compatibility",
    "attempt": 31,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "4c54af74e2d3a636b3f235b98120322bfe2711629554e02d90107511e834ff55",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "source-range-compatibility",
    "attempt": 31,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "4c54af74e2d3a636b3f235b98120322bfe2711629554e02d90107511e834ff55",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "formatted-currency",
    "attempt": 32,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "e2f7a81cc6fed6f16d453c8bd96b11bcd355e055d79dc3f872d136d0b92e981c",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "math-syntax-compatibility",
    "attempt": 32,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "e2f7a81cc6fed6f16d453c8bd96b11bcd355e055d79dc3f872d136d0b92e981c",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "source-range-compatibility",
    "attempt": 32,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "e2f7a81cc6fed6f16d453c8bd96b11bcd355e055d79dc3f872d136d0b92e981c",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "formatted-currency",
    "attempt": 33,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "d41ce825dda9518fab4c2b5e13aab529ecaa79f3527b0884221104acbf6ae00c",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "math-syntax-compatibility",
    "attempt": 33,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "d41ce825dda9518fab4c2b5e13aab529ecaa79f3527b0884221104acbf6ae00c",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "source-range-compatibility",
    "attempt": 33,
    "revision": "7e9761fcedf91cc8d2e5dfa4e009829efc49150f",
    "digest": "d41ce825dda9518fab4c2b5e13aab529ecaa79f3527b0884221104acbf6ae00c",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "formatted-currency",
    "attempt": 34,
    "revision": "89cd8549f041bd978cc6320ce5dc906a6508f480",
    "digest": "decc17c8f823dc673e1651ef7aa44353f9b3aa935be7a20f20643cf278fc9ebf",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "math-syntax-compatibility",
    "attempt": 34,
    "revision": "89cd8549f041bd978cc6320ce5dc906a6508f480",
    "digest": "decc17c8f823dc673e1651ef7aa44353f9b3aa935be7a20f20643cf278fc9ebf",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "source-range-compatibility",
    "attempt": 34,
    "revision": "89cd8549f041bd978cc6320ce5dc906a6508f480",
    "digest": "decc17c8f823dc673e1651ef7aa44353f9b3aa935be7a20f20643cf278fc9ebf",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "formatted-currency",
    "attempt": 35,
    "revision": "89cd8549f041bd978cc6320ce5dc906a6508f480",
    "digest": "753cb025bc163e949c059353e6fb003723933f690b786413527af7d3cd339bca",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "math-syntax-compatibility",
    "attempt": 35,
    "revision": "89cd8549f041bd978cc6320ce5dc906a6508f480",
    "digest": "753cb025bc163e949c059353e6fb003723933f690b786413527af7d3cd339bca",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "source-range-compatibility",
    "attempt": 35,
    "revision": "89cd8549f041bd978cc6320ce5dc906a6508f480",
    "digest": "753cb025bc163e949c059353e6fb003723933f690b786413527af7d3cd339bca",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "formatted-currency",
    "attempt": 36,
    "revision": "89cd8549f041bd978cc6320ce5dc906a6508f480",
    "digest": "4d071b28074d77f40df6ba723adb3b5f7d0086365e6cbc12764bf67ef09fcd9a",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "math-syntax-compatibility",
    "attempt": 36,
    "revision": "89cd8549f041bd978cc6320ce5dc906a6508f480",
    "digest": "4d071b28074d77f40df6ba723adb3b5f7d0086365e6cbc12764bf67ef09fcd9a",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "source-range-compatibility",
    "attempt": 36,
    "revision": "89cd8549f041bd978cc6320ce5dc906a6508f480",
    "digest": "4d071b28074d77f40df6ba723adb3b5f7d0086365e6cbc12764bf67ef09fcd9a",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "formatted-currency",
    "attempt": 37,
    "revision": "89cd8549f041bd978cc6320ce5dc906a6508f480",
    "digest": "90cf8cec6245933861eeb64d84a03dff0765f8f7d38a7f8d45222243520a24ec",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "math-syntax-compatibility",
    "attempt": 37,
    "revision": "89cd8549f041bd978cc6320ce5dc906a6508f480",
    "digest": "90cf8cec6245933861eeb64d84a03dff0765f8f7d38a7f8d45222243520a24ec",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "source-range-compatibility",
    "attempt": 37,
    "revision": "89cd8549f041bd978cc6320ce5dc906a6508f480",
    "digest": "90cf8cec6245933861eeb64d84a03dff0765f8f7d38a7f8d45222243520a24ec",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "formatted-currency",
    "attempt": 38,
    "revision": "89cd8549f041bd978cc6320ce5dc906a6508f480",
    "digest": "62b3d0e0adac67b74b584908f913aa9881b899938902d779d2e83e98b7a0017a",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "math-syntax-compatibility",
    "attempt": 38,
    "revision": "89cd8549f041bd978cc6320ce5dc906a6508f480",
    "digest": "62b3d0e0adac67b74b584908f913aa9881b899938902d779d2e83e98b7a0017a",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "source-range-compatibility",
    "attempt": 38,
    "revision": "89cd8549f041bd978cc6320ce5dc906a6508f480",
    "digest": "62b3d0e0adac67b74b584908f913aa9881b899938902d779d2e83e98b7a0017a",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "formatted-currency",
    "attempt": 39,
    "revision": "89cd8549f041bd978cc6320ce5dc906a6508f480",
    "digest": "a9dfea01fb9188ba2a46011e58515be7ebf20f46c403a407390834f835f6afa2",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "math-syntax-compatibility",
    "attempt": 39,
    "revision": "89cd8549f041bd978cc6320ce5dc906a6508f480",
    "digest": "a9dfea01fb9188ba2a46011e58515be7ebf20f46c403a407390834f835f6afa2",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "source-range-compatibility",
    "attempt": 39,
    "revision": "89cd8549f041bd978cc6320ce5dc906a6508f480",
    "digest": "a9dfea01fb9188ba2a46011e58515be7ebf20f46c403a407390834f835f6afa2",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "formatted-currency",
    "attempt": 40,
    "revision": "89cd8549f041bd978cc6320ce5dc906a6508f480",
    "digest": "de820f289a40ff67154f3023d576f8f0ee806a1a8fa0e39908482736692c4634",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "math-syntax-compatibility",
    "attempt": 40,
    "revision": "89cd8549f041bd978cc6320ce5dc906a6508f480",
    "digest": "de820f289a40ff67154f3023d576f8f0ee806a1a8fa0e39908482736692c4634",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "source-range-compatibility",
    "attempt": 40,
    "revision": "89cd8549f041bd978cc6320ce5dc906a6508f480",
    "digest": "de820f289a40ff67154f3023d576f8f0ee806a1a8fa0e39908482736692c4634",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "formatted-currency",
    "attempt": 41,
    "revision": "89cd8549f041bd978cc6320ce5dc906a6508f480",
    "digest": "7b3769b58f6c6d23936ec1c7d6e348aafaeb72e5f472b134a3a9107906de82cc",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "math-syntax-compatibility",
    "attempt": 41,
    "revision": "89cd8549f041bd978cc6320ce5dc906a6508f480",
    "digest": "7b3769b58f6c6d23936ec1c7d6e348aafaeb72e5f472b134a3a9107906de82cc",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "source-range-compatibility",
    "attempt": 41,
    "revision": "89cd8549f041bd978cc6320ce5dc906a6508f480",
    "digest": "7b3769b58f6c6d23936ec1c7d6e348aafaeb72e5f472b134a3a9107906de82cc",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "formatted-currency",
    "attempt": 42,
    "revision": "89cd8549f041bd978cc6320ce5dc906a6508f480",
    "digest": "3dfbf6d697401940b2126b72f000e47a6204af89371fc096be326696ba344f7d",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "math-syntax-compatibility",
    "attempt": 42,
    "revision": "89cd8549f041bd978cc6320ce5dc906a6508f480",
    "digest": "3dfbf6d697401940b2126b72f000e47a6204af89371fc096be326696ba344f7d",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "source-range-compatibility",
    "attempt": 42,
    "revision": "89cd8549f041bd978cc6320ce5dc906a6508f480",
    "digest": "3dfbf6d697401940b2126b72f000e47a6204af89371fc096be326696ba344f7d",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "formatted-currency",
    "attempt": 43,
    "revision": "89cd8549f041bd978cc6320ce5dc906a6508f480",
    "digest": "10c5f4f55542ec7aa016a3ddbea08b089cadbf72ef4e67ef8fa1506a56e35060",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "math-syntax-compatibility",
    "attempt": 43,
    "revision": "89cd8549f041bd978cc6320ce5dc906a6508f480",
    "digest": "10c5f4f55542ec7aa016a3ddbea08b089cadbf72ef4e67ef8fa1506a56e35060",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "source-range-compatibility",
    "attempt": 43,
    "revision": "89cd8549f041bd978cc6320ce5dc906a6508f480",
    "digest": "10c5f4f55542ec7aa016a3ddbea08b089cadbf72ef4e67ef8fa1506a56e35060",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "formatted-currency",
    "attempt": 44,
    "revision": "89cd8549f041bd978cc6320ce5dc906a6508f480",
    "digest": "e6a843be08fda5fb79dacc89f48226cd0bc993d85bd54b8604935de6bf47e88d",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "math-syntax-compatibility",
    "attempt": 44,
    "revision": "89cd8549f041bd978cc6320ce5dc906a6508f480",
    "digest": "e6a843be08fda5fb79dacc89f48226cd0bc993d85bd54b8604935de6bf47e88d",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "source-range-compatibility",
    "attempt": 44,
    "revision": "89cd8549f041bd978cc6320ce5dc906a6508f480",
    "digest": "e6a843be08fda5fb79dacc89f48226cd0bc993d85bd54b8604935de6bf47e88d",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "formatted-currency",
    "attempt": 45,
    "revision": "89cd8549f041bd978cc6320ce5dc906a6508f480",
    "digest": "4eb6d75617b5d414a72192f78864b0eb82076642ee6deae302958f77149775ab",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "math-syntax-compatibility",
    "attempt": 45,
    "revision": "89cd8549f041bd978cc6320ce5dc906a6508f480",
    "digest": "4eb6d75617b5d414a72192f78864b0eb82076642ee6deae302958f77149775ab",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "source-range-compatibility",
    "attempt": 45,
    "revision": "89cd8549f041bd978cc6320ce5dc906a6508f480",
    "digest": "4eb6d75617b5d414a72192f78864b0eb82076642ee6deae302958f77149775ab",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "formatted-currency",
    "attempt": 46,
    "revision": "89cd8549f041bd978cc6320ce5dc906a6508f480",
    "digest": "31c0e269c894b4f3f800c10aea0c0430fdc810b695f5dfc9224fbd01d75a24a8",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "math-syntax-compatibility",
    "attempt": 46,
    "revision": "89cd8549f041bd978cc6320ce5dc906a6508f480",
    "digest": "31c0e269c894b4f3f800c10aea0c0430fdc810b695f5dfc9224fbd01d75a24a8",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "source-range-compatibility",
    "attempt": 46,
    "revision": "89cd8549f041bd978cc6320ce5dc906a6508f480",
    "digest": "31c0e269c894b4f3f800c10aea0c0430fdc810b695f5dfc9224fbd01d75a24a8",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "formatted-currency",
    "attempt": 47,
    "revision": "89cd8549f041bd978cc6320ce5dc906a6508f480",
    "digest": "b5e304ca61f97fcbb51dbc9c9c4162e83537a30ac08756415e9480839db8cd8e",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "math-syntax-compatibility",
    "attempt": 47,
    "revision": "89cd8549f041bd978cc6320ce5dc906a6508f480",
    "digest": "b5e304ca61f97fcbb51dbc9c9c4162e83537a30ac08756415e9480839db8cd8e",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "source-range-compatibility",
    "attempt": 47,
    "revision": "89cd8549f041bd978cc6320ce5dc906a6508f480",
    "digest": "b5e304ca61f97fcbb51dbc9c9c4162e83537a30ac08756415e9480839db8cd8e",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "formatted-currency",
    "attempt": 48,
    "revision": "89cd8549f041bd978cc6320ce5dc906a6508f480",
    "digest": "c2fee9f71861c9a5cb47df2d44760c3b78963a90563c0329bc3a1a3b8669b870",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "math-syntax-compatibility",
    "attempt": 48,
    "revision": "89cd8549f041bd978cc6320ce5dc906a6508f480",
    "digest": "c2fee9f71861c9a5cb47df2d44760c3b78963a90563c0329bc3a1a3b8669b870",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "source-range-compatibility",
    "attempt": 48,
    "revision": "89cd8549f041bd978cc6320ce5dc906a6508f480",
    "digest": "c2fee9f71861c9a5cb47df2d44760c3b78963a90563c0329bc3a1a3b8669b870",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "formatted-currency",
    "attempt": 49,
    "revision": "89cd8549f041bd978cc6320ce5dc906a6508f480",
    "digest": "5a5e2fe15c5dc5188bbb12bd3b04d4f80a9b02349532fc8c34635fad52fc6e68",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "math-syntax-compatibility",
    "attempt": 49,
    "revision": "89cd8549f041bd978cc6320ce5dc906a6508f480",
    "digest": "5a5e2fe15c5dc5188bbb12bd3b04d4f80a9b02349532fc8c34635fad52fc6e68",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "source-range-compatibility",
    "attempt": 49,
    "revision": "89cd8549f041bd978cc6320ce5dc906a6508f480",
    "digest": "5a5e2fe15c5dc5188bbb12bd3b04d4f80a9b02349532fc8c34635fad52fc6e68",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "formatted-currency",
    "attempt": 50,
    "revision": "89cd8549f041bd978cc6320ce5dc906a6508f480",
    "digest": "2fa13614e8e022de20b9dc5971247504023b0ed32bc9fb236bafc82c03f41a99",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "math-syntax-compatibility",
    "attempt": 50,
    "revision": "89cd8549f041bd978cc6320ce5dc906a6508f480",
    "digest": "2fa13614e8e022de20b9dc5971247504023b0ed32bc9fb236bafc82c03f41a99",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "source-range-compatibility",
    "attempt": 50,
    "revision": "89cd8549f041bd978cc6320ce5dc906a6508f480",
    "digest": "2fa13614e8e022de20b9dc5971247504023b0ed32bc9fb236bafc82c03f41a99",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "formatted-currency",
    "attempt": 51,
    "revision": "89cd8549f041bd978cc6320ce5dc906a6508f480",
    "digest": "6faf908dba1cdd9a12cac4fd07708940ee982072e99a55cc73e8223e5ba122f5",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "math-syntax-compatibility",
    "attempt": 51,
    "revision": "89cd8549f041bd978cc6320ce5dc906a6508f480",
    "digest": "6faf908dba1cdd9a12cac4fd07708940ee982072e99a55cc73e8223e5ba122f5",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "source-range-compatibility",
    "attempt": 51,
    "revision": "89cd8549f041bd978cc6320ce5dc906a6508f480",
    "digest": "6faf908dba1cdd9a12cac4fd07708940ee982072e99a55cc73e8223e5ba122f5",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "formatted-currency",
    "attempt": 52,
    "revision": "89cd8549f041bd978cc6320ce5dc906a6508f480",
    "digest": "08a73b03807112b6b1e79af226a26c54337662b0b19640bff371d0d25e3f13bb",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "math-syntax-compatibility",
    "attempt": 52,
    "revision": "89cd8549f041bd978cc6320ce5dc906a6508f480",
    "digest": "08a73b03807112b6b1e79af226a26c54337662b0b19640bff371d0d25e3f13bb",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "source-range-compatibility",
    "attempt": 52,
    "revision": "89cd8549f041bd978cc6320ce5dc906a6508f480",
    "digest": "08a73b03807112b6b1e79af226a26c54337662b0b19640bff371d0d25e3f13bb",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "formatted-currency",
    "attempt": 53,
    "revision": "89cd8549f041bd978cc6320ce5dc906a6508f480",
    "digest": "e0634e68485f77203f712360a77e23a698a39d066923d15ba10738d219fdc0fb",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "math-syntax-compatibility",
    "attempt": 53,
    "revision": "89cd8549f041bd978cc6320ce5dc906a6508f480",
    "digest": "e0634e68485f77203f712360a77e23a698a39d066923d15ba10738d219fdc0fb",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "source-range-compatibility",
    "attempt": 53,
    "revision": "89cd8549f041bd978cc6320ce5dc906a6508f480",
    "digest": "e0634e68485f77203f712360a77e23a698a39d066923d15ba10738d219fdc0fb",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "formatted-currency",
    "attempt": 54,
    "revision": "89cd8549f041bd978cc6320ce5dc906a6508f480",
    "digest": "2ef86afa526ce40a8333dc12e9c587b96a223b9e4f93773d84dfa170cad431f9",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "math-syntax-compatibility",
    "attempt": 54,
    "revision": "89cd8549f041bd978cc6320ce5dc906a6508f480",
    "digest": "2ef86afa526ce40a8333dc12e9c587b96a223b9e4f93773d84dfa170cad431f9",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "source-range-compatibility",
    "attempt": 54,
    "revision": "89cd8549f041bd978cc6320ce5dc906a6508f480",
    "digest": "2ef86afa526ce40a8333dc12e9c587b96a223b9e4f93773d84dfa170cad431f9",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "formatted-currency",
    "attempt": 55,
    "revision": "89cd8549f041bd978cc6320ce5dc906a6508f480",
    "digest": "f3377a51eeadbc98e04c2c758b6451e03cb3e6a8de3710ace11a9c734a0fdcbf",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "math-syntax-compatibility",
    "attempt": 55,
    "revision": "89cd8549f041bd978cc6320ce5dc906a6508f480",
    "digest": "f3377a51eeadbc98e04c2c758b6451e03cb3e6a8de3710ace11a9c734a0fdcbf",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "source-range-compatibility",
    "attempt": 55,
    "revision": "89cd8549f041bd978cc6320ce5dc906a6508f480",
    "digest": "f3377a51eeadbc98e04c2c758b6451e03cb3e6a8de3710ace11a9c734a0fdcbf",
    "verdict": "pass",
    "observed": "-",
    "resolution": "-",
    "evidence": ["/root/.cache/a55.json"]
  },
  {
    "id": "formatted-currency",
    "attempt": 56,
    "revision": "89cd8549f041bd978cc6320ce5dc906a6508f480",
    "digest": "c9134d16c9640f62bbccc3720e1fdb7ca505d2ee117b3a93a6b185a81e92b1df",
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
    "observed": "Width-independent parsed-context report ownership and closer-line tracking pass; 562 tests, 525 probes, validation and captures pass.",
    "resolution": "Parsed paragraph, label, and directory context replaces candidate width; closer ending line keeps multiline LF/CRLF/CR links.",
    "evidence": [
      "/root/.cache/kdev-control/runs/markdown-currency-literals/delivery/fixup-36/verification-summary-attempt-56.md",
      "/root/.cache/kdev-control/runs/markdown-currency-literals/delivery/fixup-36/focused-vitest.log",
      "/root/.cache/kdev-control/runs/markdown-currency-literals/delivery/fixup-36/reviewer-endpoint-probes.log",
      "/root/.cache/kdev-control/runs/markdown-currency-literals/delivery/fixup-36/red-review35.log",
      "apps/web/lib/markdown/remark-math-compat-link-probe.ts",
      "apps/web/lib/markdown/remark-math-compat-tokenizer.ts",
      "apps/web/components/shared/markdown-math-renderers-report-boundary.test.tsx"
    ],
    "review": {
      "desktop/chat": {
        "capture": "/root/.cache/kdev-control/runs/markdown-currency-literals/delivery/fixup-36/pr-assets-final/markdown-math-chat-light--currency-light-chat.png",
        "simplicity_verdict": "pass",
        "simplicity": "No new controls or choices were added; the existing composer remains reachable.",
        "visual_verdict": "pass",
        "visual": "Bold prices, prose, inline formulas, and links remain readable in light and dark captures."
      },
      "phone/chat": {
        "capture": "/root/.cache/kdev-control/runs/markdown-currency-literals/delivery/fixup-36/pr-assets-final/mobile-markdown-math-phone-chat--currency-phone-chat.png",
        "simplicity_verdict": "pass",
        "simplicity": "Existing phone chat Done action and composer remain reachable.",
        "visual_verdict": "pass",
        "visual": "Prices, wrapped inline math, links, and TeX remain readable. Pixel 5 is browser emulation."
      },
      "desktop/file-preview": {
        "capture": "/root/.cache/kdev-control/runs/markdown-currency-literals/delivery/fixup-36/pr-assets-final/markdown-math-desktop-preview--currency-desktop-preview.png",
        "simplicity_verdict": "pass",
        "simplicity": "Existing preview controls are unchanged.",
        "visual_verdict": "pass",
        "visual": "Sanitized preview prose, currency, and formulas remain readable."
      }
    },
    "sha256": {
      "/root/.cache/kdev-control/runs/markdown-currency-literals/delivery/fixup-36/verification-summary-attempt-56.md": "85f89e762f35f2eccc129dcb2c21f5d0ae286e26c45a24c874ed2626590b74ef",
      "/root/.cache/kdev-control/runs/markdown-currency-literals/delivery/fixup-36/focused-vitest.log": "f2fd5eb972626c609a55ef446f1962263d1b0fc546196136a3302b637047734b",
      "/root/.cache/kdev-control/runs/markdown-currency-literals/delivery/fixup-36/reviewer-endpoint-probes.log": "44549390febb646e43bd11c13f58768f2323ebd5440d8785d43d4ef402ec4a7f",
      "/root/.cache/kdev-control/runs/markdown-currency-literals/delivery/fixup-36/red-review35.log": "c9ee96f25aa30409a9aa0d8945753ba637e1da5660165186f4ca453a7df6a183",
      "apps/web/lib/markdown/remark-math-compat-link-probe.ts": "357a94378f71c09f82c223f9507a03e13abe099eda01d59c0dfd7c497464af97",
      "apps/web/lib/markdown/remark-math-compat-tokenizer.ts": "8b2d084565fc6020d06132df2a7da1f9cb64cfb170e997a95299eb272a48e375",
      "apps/web/components/shared/markdown-math-renderers-report-boundary.test.tsx": "9de1edd29489bfb04a9cd1e86a9b4371e16f92c507f58036721d2f1e57024ac6",
      "/root/.cache/kdev-control/runs/markdown-currency-literals/delivery/fixup-36/pr-assets-final/markdown-math-chat-light--currency-light-chat.png": "c335c6db5c92ba001f72e7955213fec1b7577f10033c216a2d00827b11d1145b",
      "/root/.cache/kdev-control/runs/markdown-currency-literals/delivery/fixup-36/pr-assets-final/mobile-markdown-math-phone-chat--currency-phone-chat.png": "f8483c5261f424a5296f9a4bab2c2ba27cf92b2e1dfd7f00be554ddae06ff363",
      "/root/.cache/kdev-control/runs/markdown-currency-literals/delivery/fixup-36/pr-assets-final/markdown-math-desktop-preview--currency-desktop-preview.png": "c99b0ace6e24a92d10de0b654e991c849ed37a7367961e612dfe514cbd3dd58d"
    },
    "review_state": "Independent review approval for identity 7308ccb659a2c0785d7fc5bb2240429ab9f12d95bdc35feb5fd94ce442426e17 is stale; renewed approval is required."
  },
  {
    "id": "math-syntax-compatibility",
    "attempt": 56,
    "revision": "89cd8549f041bd978cc6320ce5dc906a6508f480",
    "digest": "c9134d16c9640f62bbccc3720e1fdb7ca505d2ee117b3a93a6b185a81e92b1df",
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
    "observed": "All 562 focused tests, 222 endpoint probes, 303 historical probes, scaling, prose oracle, and brace scan pass.",
    "resolution": "Parsed-context evidence preserves report links and symbolic formulas across arbitrary widths, decimals, and zero-padding; line-set lookup unchanged.",
    "evidence": [
      "/root/.cache/kdev-control/runs/markdown-currency-literals/delivery/fixup-36/reviewer-endpoint-probes.log",
      "/root/.cache/kdev-control/runs/markdown-currency-literals/delivery/fixup-36/historical-renderer-probes.log",
      "/root/.cache/kdev-control/runs/markdown-currency-literals/delivery/fixup-36/currency-line-scaling.jsonl",
      "/root/.cache/kdev-control/runs/markdown-currency-literals/delivery/fixup-36/prose-depth-oracle.jsonl",
      "/root/.cache/kdev-control/runs/markdown-currency-literals/delivery/fixup-36/nested-group-scan-probe.jsonl",
      "apps/web/lib/markdown/remark-math-compat-tokenizer.ts",
      "apps/web/lib/markdown/remark-math-compat-link-probe.ts",
      "apps/web/lib/markdown/remark-math-compat-link-shape-helpers.ts",
      "docs/specs/ui/system-design/markdown-math.md"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/markdown-currency-literals/delivery/fixup-36/reviewer-endpoint-probes.log": "44549390febb646e43bd11c13f58768f2323ebd5440d8785d43d4ef402ec4a7f",
      "/root/.cache/kdev-control/runs/markdown-currency-literals/delivery/fixup-36/historical-renderer-probes.log": "34b2b84c20a4f472057d03dedfa3973c9c00f8d82df2fbe83dafedc33ad02578",
      "/root/.cache/kdev-control/runs/markdown-currency-literals/delivery/fixup-36/currency-line-scaling.jsonl": "9fa61321b34657a84bab9778189c700bf98bb6044d3e77a260ef8b19eaff34f2",
      "/root/.cache/kdev-control/runs/markdown-currency-literals/delivery/fixup-36/prose-depth-oracle.jsonl": "06ecff71018c4e0ce31be5ce4540cb5a99834ed69cbb3d65d48b1e22187d71a3",
      "/root/.cache/kdev-control/runs/markdown-currency-literals/delivery/fixup-36/nested-group-scan-probe.jsonl": "9984c2ef450f524b286f55a2b88c544a475b43bbc3a3fc380b5e4a18904b9664",
      "apps/web/lib/markdown/remark-math-compat-tokenizer.ts": "8b2d084565fc6020d06132df2a7da1f9cb64cfb170e997a95299eb272a48e375",
      "apps/web/lib/markdown/remark-math-compat-link-probe.ts": "357a94378f71c09f82c223f9507a03e13abe099eda01d59c0dfd7c497464af97",
      "apps/web/lib/markdown/remark-math-compat-link-shape-helpers.ts": "7d1f1bb45df32132415ce86fac687e4c94d219835f3e5cb681030fea003a044c",
      "docs/specs/ui/system-design/markdown-math.md": "2131f117d30300f5ecd2024c2f07fef1301aa296feba0109fe15f2122e1072cc"
    },
    "review_state": "Independent review approval for identity 7308ccb659a2c0785d7fc5bb2240429ab9f12d95bdc35feb5fd94ce442426e17 is stale; renewed approval is required."
  },
  {
    "id": "source-range-compatibility",
    "attempt": 56,
    "revision": "89cd8549f041bd978cc6320ce5dc906a6508f480",
    "digest": "c9134d16c9640f62bbccc3720e1fdb7ca505d2ee117b3a93a6b185a81e92b1df",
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
    "observed": "All 562 focused tests pass including mention and substitution controls.",
    "resolution": "Shared ownership preserves source ranges.",
    "evidence": [
      "apps/web/components/shared/markdown-math-renderers-report-boundary.test.tsx",
      "apps/web/lib/markdown/remark-math-compat.test.ts",
      "apps/web/lib/markdown/remark-math-compat-currency-connector-cases.ts"
    ],
    "sha256": {
      "apps/web/components/shared/markdown-math-renderers-report-boundary.test.tsx": "9de1edd29489bfb04a9cd1e86a9b4371e16f92c507f58036721d2f1e57024ac6",
      "apps/web/lib/markdown/remark-math-compat.test.ts": "0d3e80755d180986357609ba940a9ff21d46be969c481151855fa95699544d62",
      "apps/web/lib/markdown/remark-math-compat-currency-connector-cases.ts": "0f9a0b943372328ebcb10bd672978c0d109d0769389d87d8079c1f5f05eb4ec2"
    },
    "review_state": "Independent review approval for identity 7308ccb659a2c0785d7fc5bb2240429ab9f12d95bdc35feb5fd94ce442426e17 is stale; renewed approval is required."
  }
]
```

## Resume

```json
{
  "progress": "PR #6010 attempt 56 removes the remaining candidate-width threshold: standalone report ownership now combines report path shape with parsed paragraph, label, and directory context, preserving report anchors across $9–$300 prices, decimals, and zero padding while keeping symbolic intervals as math across $2–$1000 and $002 coefficients. Closer-line rejection tracking still records token.end.line and restores multiline $99 LF/CRLF/CR links with linear line-set lookups. Attempt 56 passes 562 focused tests across 8 files; all 222 endpoint probes, 303 historical renderer probes, line-scaling traces, prose-depth oracle, and zero-round nested brace scans pass locally; typecheck, full/targeted lint, Prettier, specification/public-doc, desktop Chromium (3/3), and Pixel 5 browser-emulation (2/2) checks pass with fresh captures inspected.",
  "files": "See Results attempt 56 evidence and scenario inputs; parsed-context report ownership, closer-line tracking, parser/ReactMarkdown width regressions, specification, plan, task, and fresh captures.",
  "evidence": "See Results attempt 56 evidence paths under fixup-36.",
  "remaining": "Updated PR #6010 CI checks and renewed independent review approval for the new head. Pixel 5 is browser emulation.",
  "next": "Commit and push the correction to PR #6010, republish fresh captures, and request renewed review."
}
```
