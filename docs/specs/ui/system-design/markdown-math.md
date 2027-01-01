---
status: current
system: ui
requirements:
  - REQ-UI-MARKDOWN-MATH-001
  - REQ-UI-MARKDOWN-MATH-002
---

# Markdown Math System Design

## Purpose and boundaries

The shared Markdown pipeline owns formula presentation. This change adds no backend API or persistence contract.
The [comment Markdown contract](../requirements/comment-markdown.md) continues to own existing formatting and link behavior.
The [chat motion design](chat-motion.md) continues to own animation eligibility and source offsets.

## Requirement mapping

| Requirement              | Design sections                                                 |
| ------------------------ | --------------------------------------------------------------- |
| REQ-UI-MARKDOWN-MATH-001 | Shared pipeline, Renderer integration, Presentation and mobile  |
| REQ-UI-MARKDOWN-MATH-002 | Syntax compatibility, Safety and failure behavior, Verification |

## Shared pipeline

Add `remark-math`, `rehype-katex`, and `katex` as web runtime dependencies.
Add `@types/katex` as a development dependency. Update `apps/pnpm-lock.yaml` through pnpm.
Import `katex/dist/katex.min.css` from the Vite entry at `apps/web/src/main.tsx`
before the application stylesheet. This lets Vite bundle the referenced font
assets. Fonts remain bundled assets, without a CDN dependency.

`components/shared/markdown-components.tsx` exports both plugin lists.
The remark list retains GFM, breaks, and emoji, then adds math through `remarkMathCompat`.
The rehype list contains KaTeX with trust disabled and the standard HTML/MathML output.
Use `PluggableList` where available instead of adding another untyped array.

## Syntax compatibility

`remarkMathCompat` in `lib/markdown/remark-math-compat.ts` installs `remark-math` and wraps the registered micromark math text tokenizer.
The shared renderer and the task-mention parser install the same plugin so they agree on math source ranges.
The wrapper checks the original token and the next character before the tokenizer accepts an inline math match.
For a one-dollar delimiter pair, reject the candidate when either inner edge is whitespace or each dollar sign is immediately followed by an ASCII digit.
Use the tokenizer's failure continuation so Markdown can resolve emphasis and links and recognize a later formula from the original source.
Keep the closing offsets of rejected candidates for the current parse. If micromark retries at one of those offsets, apply a secondary boundary check before accepting the next candidate so the rejected close cannot consume a later formula opener, code span, or link delimiter. Recognize opening punctuation, quote marks, code ticks, and CommonMark left-flanking emphasis runs at that boundary. Preserve valid numeric math such as `$2x$` when the retry reaches it through ordinary prose.
Within an active math candidate, treat TeX character escapes as math data rather than Markdown constructs. When a registered Markdown construct check fails, pass the current code point to the math tokenizer before guarding its returned state; do not retry a failed construct at the same offset. This preserves escaped and bracketed TeX after currency and prevents a failed retry from stalling a single-line message.
When a retried candidate starts with a numeric prefix and a bracket group, defer configured Markdown construct checks inside the group and evaluate the same syntax for integer and decimal prefixes. Permit internal spacing, so both `$2 [x+1]$` and `$2.5 [x+1]$` remain math. Do not classify bracket contents as TeX from punctuation such as `+` or `-`; link labels may contain the same characters. Preserve a dollar inside a spaced numeric bracket label as Markdown, while allowing a closing dollar after a half-open interval such as `$2 [0,1)$`. After a closed numeric bracket, confirm a following Markdown link with the configured link-start and link-end constructs before returning dollars in its destination or title to Markdown. Distinguish the link's own close from an independent prose-group close that follows it: a dollar remains in a complete link destination when the link closes before the prose group, even when prose follows the link before the group close. Count escaped literal prose parentheses from their `characterEscape` tokens and decoded character references such as `&#40;`, while code spans and link destinations remain outside prose depth. Let link constructs handle angle destinations, quoted titles, escapes, and their punctuation; do not infer a complete link from balanced parentheses alone. If the link construct is incomplete, preserve the math candidate through its closing delimiter, including valid TeX factors with unmatched grouping punctuation such as `$2 [f](0,1]$`. This also preserves escaped destinations and `]$HOME` inside code labels; the decimal point alone does not choose the grammar. Track an immediately following parenthesis group after a closed numeric bracket so TeX such as `$2[x+1](y)$` remains intact. Sized TeX such as `$2\\left[x+1\\right]$` remains math. Continue checking configured constructs outside numeric TeX groups to preserve code, link, and autolink behavior. Track opening and closing dollar delimiter run lengths so a mismatched run remains inside the math candidate and later boundary checks still run. Recognize a colon after a letter or digit, including across closing emphasis markers, parenthesized unit groups, percent/degree suffix symbols, and Markdown backslash escapes on those suffixes, as a prose-label boundary when formula content immediately follows the closing dollar. When a numeric-bracket link probe finds an apparent link destination before its closing dollar, return to Markdown before a dollar inside that link so complete links keep their destinations and titles, unless the destination is a TeX interval factor. Keep a resource with a title as Markdown, treat a Markdown-escaped parenthesis or other punctuation escape as destination data rather than a TeX control sequence, and do not use bracket label spelling or rejected-candidate retry depth to choose ownership. A destination ending in an unmatched `]` is a TeX interval factor when it has a top-level `,` or `;` separating two non-empty TeX endpoint expressions, unless the opening candidate is a rejected price prefix, the resource has a title or leading, dotted, or year-like path syntax, or it appears in a native Markdown link context. A native link context occurs when an unmatched prose opening parenthesis precedes the candidate and the speculative resource close is followed by that prose group's matching close, allowing intermediate prose words, punctuation, or whitespace. Find that matching close across ordinary prose constructs, escaped parentheses, character references, and complete inline math ranges; in a native link context the link owns the destination dollar. A native link context also occurs for an unfinished prose group when the speculative resource destination has report path shape and the resource close is followed after optional Unicode whitespace or Markdown emphasis delimiters by a Unicode prose letter or number before sentence punctuation or the end of the input; supplementary Unicode letters may arrive as UTF-16 surrogate pairs and both code units are evaluated together. The complete Markdown resource then owns the destination dollar. Without that report path shape, a valid TeX interval remains math even when ordinary prose follows. When closing parentheses belong to nested prose groups instead, the matching TeX interval endpoints keep math. Destination ownership uses retry provenance and surrounding parsed prose. A retried candidate that is a nested rejected closer inside an unmatched prose parenthesis group is an explicit math opener; a candidate reopened inside a price conjunction outside that context is a price delimiter. Maintain unmatched prose-parenthesis depth incrementally from newly appended parser events with a per-event-array cache so each candidate processes only new tokens. After title, leading-path, dotted-word, and year-like path controls, validate both TeX interval endpoints. A report-shaped slash endpoint has a letter-start alphanumeric directory segment with at least two letters plus a numeric ID segment. Its opposite endpoint has report filename structure when it starts with a letter, uses letters and numbers with optional `-`, `_`, or `.` separators, does not end with a separator, and has at least one letter segment of two letters; TeX commands, arithmetic operators such as `+` or `-` between single-letter operands, TeX subscript grouping remnants such as `x_`, numerals, and single-letter variables are not filename structure. When a complete Markdown resource and a valid TeX interval destination overlap inside an unmatched prose parenthesis, preserve Markdown resource ownership for report-shaped destinations followed by Unicode prose continuation letters, numbers, formatted prose, or Unicode whitespace before sentence punctuation. For standalone sentence-end resources without continuation, report path shape and report filename structure qualify as a Markdown resource from parsed paragraph, label, and path context: leading comparison or price-list prose, ordinary Markdown link labels, and report-shaped directories contribute positive evidence, while cost or estimate leads, formula-like labels, and symbolic directories contribute negative evidence. A positive total keeps the Markdown resource; otherwise a valid overlapping TeX interval remains math. Candidate numeric width, decimals, zero-padding, connector wording, and endpoint filename spelling do not choose ownership. This preserves `qa1/12,defect]`, `qa1/12,report-def]`, `qa1/12,cfg]`, `qa1/12,qtr]`, `qa1/12,config]`, `qa1/12,πλάνο]`, `qa/7,report]`, `qa/7,kpi]`, `qa/7,revenue]`, `qa/7,overview]`, `qa/7,audit]`, and `qa/7,πλάνο]` across arbitrary labels and report amounts from `$9` through `$300`, while keeping `ab/2,xyr]`, `xyr,ab/2]`, `uv/2,avg]`, `ab/2,beta]`, `avg,uv/2]`, `ab1/2,uvwz]`, `ab/2,uvwz]`, `ab/2,ratio]`, `ab/2,abcd]`, `ab1/2]`, arithmetic differences (`x-y`, `x+y`), TeX subscripts (`x_{1]`), numeric numerators, and numeric or short product endpoints as math across coefficient amounts `$2`, `$99`, `$99.5`, `$100`, `$100.5`, `$125`, `$1000`, and `$002`, regardless of uppercase, Greek, numeric-coefficient, variable, or formatted labels. A fresh-line retry records the rejected closer's ending source line in a per-parser set and checks only the immediately preceding line, restoring multiline LF, CRLF, and CR rejected prices for any price width while keeping tabs, spaces, and prose without prices on the native math path. Otherwise, when either endpoint contains a slash-word segment (a pure-letter segment of at least two letters, or at least two multi-character letter-bearing segments such as `src1/ui2` after stripping balanced TeX groups and ignoring TeX commands), keep the TeX factor only when opener provenance is explicit math and yield to the complete Markdown link resource for price delimiters; a single letter-bearing numerator such as `ab1/2` is not a slash-word segment, and an endpoint spelling such as `0` or `1` does not grant math precedence to a price delimiter. Single-letter slash fractions such as `x/2` and `x/y` remain unambiguous math. Do not decide by numeric ID width, numeric denominator width, interval side, or label spelling; report path shape and the standalone parsed-context rule above are the structural evidence, so `$12` and `$12.5` intervals stay math while `$7` and `$7.25` report links stay anchors and unlabeled or labeled serial lists keep their links. Strip balanced TeX brace groups with one depth-tracking scan and one linear removal pass, so nested groups are not repeatedly rescanned. Do not count letters inside TeX groups or command arguments as path words. An endpoint containing a TeX control sequence (a backslash followed by an ASCII letter) is accepted; otherwise allow symbolic letters and products, numbers, decimal points, fractions with a non-edge slash, operators, parentheses, balanced braces with internal commas, whitespace, and Unicode symbols, and reject unescaped backslashes, unbalanced braces, top-level endpoint commas, and other punctuation. Keep a closing dollar at the end of a TeX factor destination inside the math candidate; an earlier dollar still returns to Markdown, and a rejected currency boundary cannot consume a later formula or link. Keep ordinary link destinations and document titles intact. Run configured `labelEnd` boundary checks for complete labels, but snapshot and restore label token balance and inactivity fields after speculative constructs so math lookahead preserves the enclosing link without mutating its live label state.
When deciding whether a rejected numeric delimiter closes a price range, match a numeric amount followed only by formatting markers and a comma or supported connector (`and`, `or`, `to`, `through`, `about`, or `or about`). Do not classify a later formula opener from ordinary prose that merely ends with one of those words. Recognize comma-only formatted price lists as ranges, too.
For example, `**$123.45**, or about **$67/day**` produces two `strong` nodes with literal dollar signs.
Valid `$E = mc^2$`, `$2x$`, and `$100$` continue through the upstream tokenizer. Ordinary Markdown constructs handle escaped dollars and code.
A formula that starts with a digit and is followed immediately by a digit after the closing dollar can use spacing after the delimiter.
Backslash escapes remain available for other ambiguous literal dollars.

After parsing, a paragraph containing only a double-dollar expression becomes a display math node if the parser produced inline math.
Use the source slice to distinguish double-dollar delimiters from single-dollar syntax.
Preserve source positions and create the standard math HAST markers through the library's node shape.
Multiline display math remains native parser behavior.
An expression embedded within a larger sentence retains native inline behavior.

## Renderer integration

All paths in this section are relative to `apps/web/`.

| Consumer                                                      | Rehype order                                                       |
| ------------------------------------------------------------- | ------------------------------------------------------------------ |
| `components/shared/memoized-markdown.tsx`                     | Shared KaTeX plugins, then motion plugins                          |
| `components/task/markdown-preview-content.tsx`                | Raw HTML, sanitizer with math markers, shared KaTeX plugins        |
| `components/task/simple/markdown-comment.tsx`                 | Existing comment sanitizer with math markers, shared KaTeX plugins |
| `components/task/chat/messages/kandev/document-renderers.tsx` | Shared KaTeX plugins                                               |

`MemoizedMarkdown` memoizes the combined plugin array and retains the normalized source for motion offsets.
KaTeX-generated nodes have no source mapping suitable for text animation.
Regression tests must prove that no motion spans enter generated HTML or MathML.
If necessary, explicitly skip KaTeX subtrees in `lib/markdown/chat-text-motion-plugin.ts`.

The same shared-plugin wiring also applies to these existing consumers:

- `components/github/pr-shared.tsx`
- `components/azure-devops/azure-devops-work-item-detail.tsx`
- `components/release-notes/release-notes-dialog.tsx`
- `components/diff/walkthrough-step-card.tsx`
- `components/diff/review-finding-card.tsx`
- `components/task/chat/queued-ghost-message.tsx`
- `components/settings/changelog-list.tsx`

Specialized clarification, share-snapshot, and authentication-hint pipelines stay outside this change.
Their plugin lists do not consume the shared math parser.

## Safety and failure behavior

Raw HTML remains enabled only on the existing preview surface.
`rehypeRaw` remains immediately followed by `rehypeSanitize`.
Extend each existing schema's code class allowlist with exact `math-inline` and `math-display` values.
Retain the existing language-class rule and all other attributes and protocol rules.
A small shared schema helper or constant can prevent the two schemas from drifting.
Do not permit arbitrary styles, HTML attributes, or MathML from raw input.
KaTeX runs after sanitization and supplies its own generated markup.

This follows the upstream [sanitizer math example](https://github.com/rehypejs/rehype-sanitize#example-math).
The [KaTeX plugin documentation](https://github.com/remarkjs/remark-math/tree/main/packages/rehype-katex) describes math markers and rendering behavior.
Trust remains false. Do not share mutable macro definitions across messages.
Invalid TeX uses the plugin's nonfatal fallback. Surrounding Markdown remains usable.
No global exception handler, new telemetry, or new localized UI copy is required.

## Presentation and mobile

Inline math participates in existing prose. Display math occupies a separate reading region.
The shared stylesheet supplies bounded horizontal scrolling for wide display formulas.
Ensure the left edge remains reachable when KaTeX centers an oversized expression.
Scope overflow styles to math containers rather than every generated span.
Preserve MathML accessibility and the visual HTML tree's existing accessibility attributes.

The phone entry point remains Task Chat or the current file preview.
The nearest exemplar is `e2e/tests/chat/mobile-markdown-wrap.spec.ts`, which proves local overflow containment.
The existing full-height chat or viewer remains the vertical scroll owner.
Formula overflow adds only a local horizontal reading region, with no new toolbar, drawer, or navigation.
Existing safe areas and composer placement remain unchanged.
The desktop and phone compositions are identical at the formula level.

## Verification

Component tests use the real shared plugins and component overrides.
They cover both sanitized pipelines, motion composition, currency, code, links, and invalid TeX.
Preview tests retain source-line comment coverage and existing raw-HTML safety assertions.
Browser tests prove bundled fonts, theme rendering, and phone overflow containment.
The [work order](../../../plans/markdown-math/task-01-render-math.md) owns exact commands and evidence.
The [currency work order](../../../plans/markdown-currency-literals/task-01-preserve-markdown-currency.md) covers formatted amounts beside formulas and parser agreement for task mentions.

## Documentation

During implementation, add a short Markdown math section to `docs/public/sessions-and-review.md`.
Describe inline math, display math, literal dollar escaping, and the supported reading surfaces.
This is reference content. Do not claim TipTap or share exports support formulas.
