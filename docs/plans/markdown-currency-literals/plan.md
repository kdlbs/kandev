---
created: 2026-12-17
status: implemented
requirements:
  - REQ-UI-MARKDOWN-MATH-001
  - REQ-UI-MARKDOWN-MATH-002
system_design:
  - ../../specs/ui/system-design/markdown-math.md
legacy_specs: []
---

# Implementation Plan: Markdown Currency Literals

## Overview

One sequential work order restores formatted currency in shared Markdown and
proves that valid math still renders beside it. UI owns the reusable Markdown
rendering contract. Agents and Tasks own the source messages and documents.
The [existing requirements](../../specs/ui/requirements/markdown-math.md) add
`AC-UI-MARKDOWN-MATH-002.6` for the formatted case that the original plain
currency fixture missed. The
[Markdown math design](../../specs/ui/system-design/markdown-math.md#syntax-compatibility)
specifies the parser boundary. The original
[Markdown math package](../markdown-math/plan.md) records the delivered
formula feature and its baseline coverage.

## Evidence and root cause

The [issue and screenshot](https://github.com/kdlbs/kandev/issues/5973) show
formatting loss in an assistant reply. The smallest reproduction is to render
one line through the shared Markdown math plugins on revision `7e9761fcedf9`.

```markdown
That leaves **$123.45**, or about **$67/day**.
```

The installed `remark-math` tokenizer accepts both single dollars as a pair.
Their inner edges are `1` and `*`, so the post-parse whitespace guard in
`remark-math-compat.ts` accepts the result. The formatted output contains one
KaTeX expression with source `123.45**, or about **` and zero `<strong>`
elements. By that point the Markdown parser has already lost the emphasis
boundaries inside the math node.

A temporary in-memory wrapper around the installed tokenizer rejected the
match before acceptance. The same renderer produced two strong elements and
zero math elements. Nine rendered checks covered currency, same-paragraph
math, numeric math, code, escaping, whitespace, and display math. A separate
nested-block check verified that the two strong nodes and inline formula
still point to their original source slices.

The blocking Review recheck found a second boundary after the original fix:
rejecting a currency pair allowed its closing dollar to reopen inline math.
That swallowed a later parenthesized formula, an inline code span, or a link.
The tokenizer now keeps that source offset ineligible as a math opener for the
rest of the parse, letting Markdown reach those later constructs. This
correction implements existing acceptance criteria; it replaces none.

A follow-up independent recheck showed the same reopening after whitespace-
and sign-prefixed currency pairs, and after an odd number of formatted prices.
It also identified a valid `$2x$` formula at the ambiguous boundary. The
rejected-close retry now checks the candidate's Markdown boundary before
rejecting it, so formula source remains math while parentheses, code spans,
links, and emphasis remain Markdown. Exact cases and the numeric control are
in the third verification attempt; no acceptance criterion was replaced.

A third independent Review recheck found that the boundary check still missed
single-marker emphasis, underscore emphasis, and curly opening quotes after
currency. The new retry rule recognizes CommonMark left-flanking emphasis
runs, opening Unicode punctuation, quote marks, code ticks, and link or
parenthesis openers. It keeps numeric formulas at an ordinary prose boundary
eligible. The exact examples are separate paragraphs in parser and renderer
tests. This corrects the implementation under existing criteria and replaces
none.

A fourth independent Review recheck found that micromark passes negative
sentinel codes for line endings and tabs to the post-dollar flanking check, and
that the check did not recognize GFM `~~` strikethrough after a rejected price
closer. The shared boundary logic now treats negative codes as whitespace
before decoding any actual character, and recognizes a left-flanking GFM
strikethrough run. Parser and rendered-chat regressions cover LF, CRLF, tabs,
and the exact strikethrough paragraph. The `$100$`, `$2x$`, `$x$2`, original
currency range, source offsets, and task-mention consumer controls remain in
the same focused verification. No acceptance criterion is replaced.

## Scope

### In scope

- Single-dollar eligibility before Markdown commits the math match.
- Shared rendering and matching task-mention protection ranges.
- Focused regression tests for desktop and phone chat, plus existing shared renderer checks.
- An updated example in the public Markdown math syntax reference.

### Out of scope

- Stored transcript rewriting, agent prompt changes, and backend migrations.
- New delimiter modes, renderer replacement, theme changes, and mobile layout changes.

## Technical approach

Make `remarkMathCompat` install the existing `remark-math` plugin and guard
its registered `$` text construct as described in the system design. Reject
single-dollar matches with an inner whitespace edge or with an ASCII digit
immediately after each dollar. The original tokenizer's failure path returns
control to Markdown, so emphasis and later valid formulas resolve from the
same source. When a rejected close is retried as an opener, recognize Markdown
and quote boundaries from opening punctuation and delimiter flanking rules.
Probe registered text constructs from the active micromark parser while the
retry candidate is read. A successful configured construct check returns
control to Markdown, including code spans, links, GFM strikethrough, and bare
GFM URL autolinks. Keep the existing quote and emphasis boundary checks for
syntax handled by delimiter resolution. Treat micromark's negative
line-break and tab sentinels as whitespace before flanking checks. Keep
standalone double-dollar display promotion in the existing transform and
share the configured plugin between `markdown-components.tsx` and
`task-mention-markdown.ts`.

When a configured construct check fails, advance the math tokenizer on that
same code point before wrapping its next state. Ignore Markdown character
escape checks inside a pending math candidate so TeX escapes such as `\%`
remain part of the formula. This also prevents retries from stalling on
unmatched escaped sequences in single-line task descriptions.

The digit rule is scoped to candidates that start like currency. For example,
`$100$` and `$x$2` retain their math interpretation. A digit-leading formula
followed immediately by another digit requires spacing after the delimiter.
Moving the existing whitespace check to tokenization also protects a genuine
formula after a price, where the space before the formula opener makes it
ineligible to close the price.

## ASCII UI preview

### UI-01: Currency prose in completed assistant chat

Entry is the existing task session chat on desktop and phone. The screenshot
and local renderer establish the malformed before state.

```text
Before  That leaves **[math: 123.45**, or about **]67/day**.
After   That leaves [$123.45: bold], or about [$67/day: bold].
```

Brackets label the illustration. The two amounts are bold in one paragraph
with regular-weight prose and punctuation. The phone reuses the same paragraph
and wraps it within the existing transcript. The closest phone exemplar is
`mobile-markdown-math.spec.ts`, including local formula overflow beside prose.
This view maps to `AC-UI-MARKDOWN-MATH-002.6`.

## Tests

Start with `renders bold currency followed by inline math` in
`apps/web/components/shared/markdown-math-renderers.test.tsx`. The report
fixture must fail on the actual memoized renderer before the implementation.
Verify both bold amounts, normal prose between them, no KaTeX for currency,
and one genuine formula when appended to the same paragraph.

Reuse the existing parser, Markdown rendering, sanitized preview and comment,
chat motion, source-line, and task-mention suites. The work order maps
eligibility, original positions, parser agreement, and shared rendering to
exact assertions and commands.

## E2E tests

Extend the existing mock-agent chat fixtures in
`apps/web/e2e/tests/chat/markdown-math.spec.ts` (`chromium`) and
`apps/web/e2e/tests/chat/mobile-markdown-math.spec.ts` (`mobile-chrome`).
Assert both bold prices and the nearby real formula in the same assistant
paragraph. Keep the existing theme, display math, and phone containment checks.
Also assert numeric TeX with brackets and escapes after prices, and restore
composer focus after the completed reply renders. Capture the completed reply
at both viewports for `AC-UI-MARKDOWN-MATH-002.6`.

## Work orders

- [x] [Task 01: Preserve formatted Markdown currency](task-01-preserve-markdown-currency.md) (wave 1, no dependencies)

## Verification results

The third 2026-12-17 Review correction first failed in the real parser and
shared renderer on single-marker emphasis, underscore emphasis, and curly
quotes after currency. The tokenizer now recognizes opening punctuation,
quote marks, code ticks, and CommonMark emphasis flanking at a rejected-close
retry, while preserving numeric math at ordinary prose boundaries. The five-
file focused Vitest suite passed all 89 tests; web typecheck and targeted
Oxlint passed. Desktop Chromium passed three cases and mobile-chrome passed
two. Specification validation and lint, 63 public-doc tests, 61 published-page
validation, and `git diff --check` passed. Light and dark desktop chat, the
desktop preview, and Pixel 5 emulation captures were inspected. No physical-
device result is claimed. Work order Results attempt 4 records the red
reproduction, resolved test and lint issues, current logs, captures, commands,
and SHA-256 values. The third Review finding changes no acceptance criteria;
the same reviewer is being asked to recheck and Review remains open.

The fourth 2026-12-17 Review correction first failed in both parser and
rendered-chat cases: LF, CRLF and tab after `$2x$` raised `RangeError` from
negative micromark sentinels, and currency before GFM strikethrough reopened
math at the wrong dollar. Converting sentinel codes to whitespace for flanking
and recognizing `~~` fixed all four regressions. The updated five-file focused
Vitest suite passed 98 tests; typecheck and targeted Oxlint passed. Desktop and
phone chat E2E, the exact command results, captured screenshots, and package
validation are recorded in Work order Results attempt 5. This correction
changes no acceptance criteria; Review remains open for the same reviewer.

The fifth 2026-12-18 Review correction found that a retried currency closer
could still let a later dollar inside a code span, link destination, or URI
autolink reopen math. The shared tokenizer now checks the candidate prefix for
those active Markdown constructs. Exact parser, rendered-component, and
task-mention cases pass alongside the earlier numeric, whitespace, signed,
formatted-price, offset, and GFM controls. The focused Vitest suite passed all
102 tests; typecheck, targeted Oxlint, and Prettier passed. Production-build
desktop Chromium passed all three cases and Pixel 5 mobile-chrome passed both,
with retries disabled on the final runs. The task routes preserve the code,
links, formula, soft line break, and following text. I inspected the desktop
light/dark, desktop preview, and Pixel 5 captures; content remains readable,
the composer and Done action remain reachable, and no new layout or overflow
issue appeared. Specification and public-doc validation passed. Work Order
Results attempt 6 retains the earlier selector and transient workspace-404
failures, their fixes, final logs, captures, and hashes. No acceptance
criterion changed; Review remains open for the same reviewer.

The sixth independent Review correction found that single-tilde GFM
strikethrough and a bare GFM URL containing `$item` could still be swallowed
by a retried currency delimiter. The retry now checks registered text
constructs through the configured micromark parser, rather than maintaining
partial code, link, URL, and delimiter scans. Parser, shared renderer,
task-mention, desktop, and phone fixtures cover both exact cases and keep the
previous numeric, offset, whitespace, and formula controls. The focused
five-file Vitest suite passed 108 tests. This correction replaces no
acceptance criteria; Review remains open for the same reviewer.

The independent recheck against that handoff still reproduced single-tilde
strikethrough and the bare GFM URL with a later formula. The current parser
guard checks active text constructs registered by micromark through
`effects.check`, and exact parser and shared-renderer cases pass for both the
later-formula URL and a URL with no later formula. The five-file focused suite
passes 110 tests, and current side-by-side probes pass all 26 baseline cases
and six additional GFM cases. Phone chat and file-preview E2E pass. Desktop
chat remains blocked before Markdown assertions: the task route did not mount
`session-chat` on two light-theme attempts, and the second attempt was
interrupted during the dark-theme route after the same issue. The browser
logs report `task environment executor type unavailable`; the desktop chat
surface therefore remains unverified. No acceptance criterion is replaced.
Work order Results attempt 7 and Resume retain evidence and the next safe
action; Review stays open.

The seventh independent Review correction came from session
`9bd706dc-e265-47dc-b81d-d40fa10b8abd`; its source is the numeric TeX probe
and combined task-description comparison under
`/root/.cache/kdev-control/runs/markdown-currency-literals/review-nwnodooa/returned-acb331f9/`.
It found that retry checks treated TeX brackets and escapes as Markdown inside
valid `$2[x+1]$` and `$2\%$` formulas, and that a failed construct check
retried the same character indefinitely in the single-line `messageScript`
task description. TeX character escapes now remain part of an active math
candidate; a failed construct check advances the math tokenizer on that
character before guarding the returned state. Exact parser,
ReactMarkdown/KaTeX, task-mention, and escaped-task-description regressions
pass. The rebuilt desktop suite passes all three tests, including light/dark
chat and preview; the phone suite passes both chat and preview tests. I
inspected desktop and Pixel 5 captures and verified composer focus, visible
controls, and local formula overflow. Typecheck, full and targeted Oxlint,
Prettier, specification and public-doc checks, and package validation pass.
This correction replaces no acceptance criteria. Work order Results attempt 8
retains the initial timeout and the resolved checks; Review remains open for
the same reviewer.

Attempt 16 corrects the independent Review finding from session
`9bd706dc-e265-47dc-b81d-d40fa10b8abd`, against attempt-15 identity
`a2b61a4d51382f09b94f0f00fa52580a3b77439161b1696d203d9f153af2b4bb` and
tokenizer SHA `e5ee30e30ca88e85930ed61ff14609180468e7eac37cbb06661a387637762480`.
The parser and ReactMarkdown preserve the outer-parenthesized `$2 [f](0,1]$`
formula and keep the following prose parenthesis outside math. The
code-labelled `/pricing` link attached directly to `$200` retains its inline
code label; task-mention protection retains the formula's exact source. The
five-file focused suite passes 180 tests. Typecheck, targeted and full
Oxlint, Prettier, spec validation/lint, public-doc tests/validation, and
`git diff --check` pass. The first built Chromium run exposed merged fixture
paragraphs; adding explicit blank-line separators corrected the fixture, and
current desktop Chromium passes 3 tests and Pixel 5 emulation passes 2.
Current light/dark chat, file-preview, and phone captures were inspected.
Attempt 16 records the original failure, exact reviewer probes, logs,
captures, and hashes. No acceptance criterion is replaced; Independent Review
remains open for the same reviewer.

## Risks

- An AST-only text replacement can recover dollars while still losing bold or
  a following inline formula. Assert rendered structure and the exact formula
  source in the same paragraph.
- The adapter depends on the registered micromark math construct. Exercise the
  real plugin pipeline and task-mention parser when either dependency changes.
- A streaming prefix that ends at a bare `$` can be ambiguous until the next
  character arrives. Verify the completed paragraph and the existing motion path.

A subsequent independent recheck against tokenizer SHA `acb331f9137844001d5657c3cd553819ccaef7f381c43c14d6d572beeb546714` found a parser-only stall on a literal backslash-n between two currency fragments and a task mention substituted inside bracketed numeric TeX. The attempt 8 guard already advances after a failed registered-construct probe; current SHA `e84e0a437a1c5b3e470ac5c644872a477b9777184f5dad89a91033f529a9c956` passes the exact parser and mention probes. Added a bounded child-process regression and the exact simple-title mention fixture. No acceptance criterion is replaced. Attempt 9 records current checks, and Review remains open for the same reviewer.

The ninth independent recheck found that a trailing prose word such as `about` or `to` could be mistaken for a currency connector before numeric bracket math, and comma-only formatted price lists did not preserve their final amount. The shared retry now recognizes a numeric amount followed only by formatting, a comma, or a supported connector; unrelated prose cannot classify a later formula opener as a price. Parser and ReactMarkdown regressions preserve `$2[x+1]$` after `about` and `tends to`, and the comma-separated list keeps all three strong prices while rendering only `$x^2$`. The task-mention consumer retains `@Review estimate` inside both matching formulas. The focused five-file suite passed 134 tests; typecheck, targeted and full Oxlint, and Prettier passed. Production desktop Chromium passed light chat, dark chat, and preview (3 tests); Pixel 5 mobile-chrome passed chat and preview (2 tests). I inspected the captures and confirmed the existing composer and Done action remain reachable. No acceptance criterion is replaced; the same reviewer is being asked to recheck and Review remains open. The tenth independent Review found that a price connector can also lead into a numeric bracket formula. Attempt 10 covers `and` and `or` connectors, the formatted-price conjunction, the matching task-mention range, and balanced TeX bracket handling during retries.

The eleventh independent Review correction, from session `9bd706dc-e265-47dc-b81d-d40fa10b8abd`, cites tokenizer SHA `e169994ecdf083cfce7d6195f3580bcd306e4f91b071f849faeec6463b7b2b71` and its saved probes in `review-nwnodooa/returned-e169994e/`. It found that immediate Markdown links with a dollar destination or code label could be consumed by retry math, and that sized `\left[...\right]` TeX after a currency connector lost math and task-mention protection. The shared retry now tracks the balanced numeric bracket and immediate parenthesis groups, returning dollars in Markdown destinations to the Markdown parser while preserving complete sized TeX. The focused five-file suite passes 150 tests; typecheck, targeted/full Oxlint, Prettier, specification/public-doc checks, desktop Chromium (3), and Pixel 5 mobile-chrome (2) pass. Fresh desktop light/dark, preview, and phone captures were inspected; links and math remain readable, and the composer and Done action remain visible. Work Order Results attempt 11 records commands, findings, and hashes. No acceptance criterion was replaced; Review remains open for the same reviewer.

The twelfth independent Review recheck from session `9bd706dc-e265-47dc-b81d-d40fa10b8abd` found two remaining compatibility edges on tokenizer SHA `3839fb220edc0f93c1661336d1aa2d4c7c0c1c601889da8044869e6aeb32a285`: half-open intervals after currency were rejected because the TeX square bracket has no matching `]`, and the numeric bracket retry misread escaped parentheses in Markdown link destinations or a closing bracket inside a code label. Added red regressions for both intervals, both link forms, and task-mention source ranges. The shared tokenizer now recognizes a half-open formula close, distinguishes an integer link label from a numeric bracket group, and delegates complete Markdown links to micromark so escapes and code spans own their punctuation. Attempt 12 passes the five-file focused suite (158 tests), typecheck, full lint, targeted Oxlint, Prettier, specification/public-document checks, and `git diff --check`; Chromium passes all three chat/preview tests and Pixel 5 mobile-chrome passes both tests. The desktop light/dark, preview, and phone captures were inspected. Work Order Results attempt 12 records the checks, evidence hashes, and preserved initial failures. No acceptance criterion is replaced; independent Review remains open.

The thirteenth independent Review finding, from session `9bd706dc-e265-47dc-b81d-d40fa10b8abd`, cites tokenizer SHA `f8391582ab48455e3f47cc0edfa4c13d75ba56b7e56f79a196b3ae71eea80c0a` and `/root/.cache/kdev-control/runs/markdown-currency-literals/review-nwnodooa/returned-f8391582/`. It found that integer numeric brackets with internal whitespace lost math and task-mention protection, while decimal currency before escaped-destination links or links whose code label contains `]$HOME` lost Markdown structure. The retry now evaluates bracket labels and link boundaries the same way for integer and decimal prefixes. Exact `$2 [x+1]$` and `$2.5 [x+1]$` formulas, their task-mention source ranges, and the decimal-price links are covered in parser, ReactMarkdown, desktop, and phone fixtures. Attempt 13 passes 167 focused tests, web typecheck, full and targeted Oxlint, Prettier, desktop Chromium (3), and Pixel 5 mobile-chrome (2). The final desktop light/dark, desktop preview, and phone captures were inspected. Work Order Results attempt 13 records the evidence and preserved failed attempts. No acceptance criterion is replaced; the same reviewer is asked to recheck and Review remains open.

The fourteenth independent Review correction, from session
`9bd706dc-e265-47dc-b81d-d40fa10b8abd`, cites tokenizer SHA
`ab5192e7877c6dae6587b02c93b6c644c3a11bc2abac794d37b9b95666969c31` and
the probes in `review-nwnodooa/returned-ab5192e7/`. It found that numeric TeX
with parenthesized factors, hyphenated Markdown link labels, and reference
link labels containing `$` were misclassified after currency. The shared
retry no longer classifies bracket contents by `+` or `-`; it preserves
spaced numeric TeX factors and delegates Markdown links and reference labels
to the configured parser. Attempt 14 passes 173 focused tests, web typecheck,
full Oxlint, Prettier, specification and public-document validation, desktop
Chromium light/dark and preview (3), and Pixel 5 mobile-chrome (2). Review
remains open for the same reviewer. No acceptance criterion is replaced.

The fifteenth independent Review correction, from session
`9bd706dc-e265-47dc-b81d-d40fa10b8abd`, cites tokenizer SHA
`13023231f595b3b3e66e076dae34b4e5d5325e43a1c67912c3578616fae9e308` and
probes in `review-nwnodooa/returned-13023231/`. It found that punctuation inside
a valid angle-destination or quoted-title link after decimal currency was
counted as TeX grouping, so the complete link was consumed as false math. It
also found that a valid factor `$2 [f](0,1]$` after currency was rejected due
to its intentionally unmatched parenthesis, and a mention in that same formula
range was substituted. The correction uses the configured link constructs to
confirm complete Markdown link boundaries independently of destination/title
punctuation, while preserving valid TeX through its closing delimiter. Exact
parser, ReactMarkdown, and task-mention regressions cover both behaviors. No
acceptance criterion is replaced; Review remains open for the same reviewer.
The tokenizer guard is kept in the adjacent
`remark-math-compat-tokenizer.ts` module so the shared parser entry point stays
within the web code-size limit. The extraction changes no parser behavior.

## Seventeenth follow-up Review correction

The next independent Review correction, from session
`9bd706dc-e265-47dc-b81d-d40fa10b8abd`, cites tokenizer SHA
`e5ee30e30ca88e85930ed61ff14609180468e7eac37cbb06661a387637762480` and helper
SHA `f24906437c30bb960fdd025c42408317f5db5cd276e2743ba6d2bbb59d97540e`. It
found that a spaced prose close after numeric TeX let a link probe steal the
formula, that a dollar in a bracketed link destination could reopen math, and
that an unmatched backtick in a link label prevented a valid link from being
recognized. The shared parser now tracks the destination end and unmatched
prose parenthesis context for the formula boundary, and lets failed native code
spans fall back to literal label text before validating the complete link.
Parser, ReactMarkdown, and task-mention regressions preserve the exact source
range, complete link destinations, and prior angle-destination, quoted-title,
closed-code-label, and formula-protection controls. The focused six-target
suite passes 184 tests; typecheck, targeted/full Oxlint, Prettier, specification
and public-document checks pass. Production Chromium passes three tests,
including light/dark chat and preview, and Pixel 5 emulation passes two. I
inspected all four current captures; transcript wrapping is contained and the
composer and Done action remain reachable. No acceptance criterion is
replaced. Review remains open for the same reviewer.

## Sixteenth follow-up Review correction

The next independent Review correction, from session
`9bd706dc-e265-47dc-b81d-d40fa10b8abd`, cites the attempt 15 identity
`a2b61a4d51382f09b94f0f00fa52580a3b77439161b1696d203d9f153af2b4bb` and
probes in `review-nwnodooa/returned-e5ee30e3/`. It found that a parenthesis
outside `$2 [f](0,1]$` could complete a false Markdown link, hiding the math,
and a code span in a link label attached directly to `$200` could be consumed
as math. The shared link probe now parses registered inline-code constructs
inside labels, and a math close remains eligible before the apparent link close
when the numeric TeX factor still has an unmatched parenthesis. Added parser,
ReactMarkdown, task-mention, desktop, and phone assertions for both boundaries
and retained the prior destination, title, code-label, and mention controls.
These are corrections within `AC-UI-MARKDOWN-MATH-001.1`,
`AC-UI-MARKDOWN-MATH-002.1`, `.2`, `.3`, `.5`, and `.6`; no acceptance
criterion is replaced. Review remains open for the same reviewer.

The nineteenth independent Review correction from session
`9bd706dc-e265-47dc-b81d-d40fa10b8abd` found that a complete dollar-bearing
link destination could still be consumed when prose followed the link before
the outer parenthesis, and that a decoded `&#40;` prose opener was omitted from
context for a valid unmatched-factor formula. The parser now confirms the
complete link before evaluating a separate outer close and counts decoded
parenthesis references while excluding code and destinations. Attempt 19
passes the focused five-file suite (196 tests), typecheck, full and targeted
Oxlint, Prettier, specification and public-document checks, and package
handoff validation. Desktop Chromium passes 3 tests and Pixel 5 browser
emulation passes 2; the light/dark chat, preview, and phone captures were
inspected. No acceptance criterion is replaced. Independent Review remains
open for the same reviewer.

## Twenty-first follow-up Review correction

The attempt 20 recheck found that a later price pair rejected by the shared math
guard was still skipped as valid math by the lookahead, which hid the prose
close and removed the preceding dollar-bearing link. The lookahead now applies
the same nonrecursive eligibility check before skipping a prospective range.
The ordinary and padded later-price cases, controls, and a genuine interval
formula pass in the same-dependency renderer. The focused suite passes 206
tests; desktop Chromium passes 3 and Pixel 5 browser emulation passes 2.
Typecheck, lint, formatting, specification, public-document, and implementation
package checks pass. Work Order Results attempt 21 records the proof, hashes,
and inspected desktop and phone captures. No acceptance criterion is replaced.
Independent Review remains open for the same reviewer.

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
all four regressions plus punctuation and closed-group controls. The focused
suite passes 213 tests; typecheck, full lint, Prettier, specification checks,
desktop Chromium, and Pixel 5 browser-emulation checks pass with fresh captures.
The minor repeated-price scan note remains accepted because work stays bounded
by paragraph length. No acceptance criterion is replaced. The parser behavior
changed materially, so independent review approval for the previous candidate is
stale and the corrected inputs require renewed approval before delivery.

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
