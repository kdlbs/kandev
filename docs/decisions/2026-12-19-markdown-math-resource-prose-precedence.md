# ADR-2026-12-19-markdown-math-resource-prose-precedence: Use prose continuation to resolve overlapping Markdown resources and TeX intervals

**Status:** deprecated
**Date:** 2026-12-19
**Area:** frontend

> **Withdrawn:** No separate user or product approval authorized this ADR's
> changes to two existing outputs (trailing-prose formula becoming a link and
> a sentence-end versioned report link becoming math). The implementation now
> preserves both outputs and scopes Unicode prose continuation to report path
> shapes, as described in the Markdown math system design and plan attempt 49.

## Context

Inside an unmatched prose parenthesis, a destination such as
`[f](ux,ab/2]$)` or `[pricing](qa1/12,qtr]$)` can be parsed simultaneously as
a complete Markdown link resource and as a TeX interval destination inside an
inline math candidate. The endpoint strings alone cannot separate arbitrary
variable names from arbitrary report filenames: `ux`, `αθ`, `qtr`, `cfg`, `ui`,
and `abc` all have valid interpretations on both sides. Classifying by vowel or
consonant shape, alphabet order, script, numeric width, or price width kept
producing paired counterexamples.

## Decision

Resolve the overlap from parsed prose context as follows:

1. Keep the existing native link contexts: a resource with a title, leading,
   dotted, or year-like path syntax, or a resource close followed by the
   enclosing prose group's matching close.
2. When the enclosing prose parenthesis is unfinished, give the intervening
   prose to the Markdown resource when the speculative resource close is
   followed by optional whitespace and then prose continuation letters before
   sentence punctuation or the end of the input. The complete Markdown resource
   then owns the destination dollar.
3. Otherwise, when the resource close is followed only by closing delimiters,
   sentence punctuation, existing Markdown constructs, or the end of the input,
   valid TeX interval endpoints remain math under explicit math-opener
   provenance.

The rule is implemented as a tokenizer continuation probe after the resource
close. It does not inspect endpoint spelling, label spelling, script, or
numeric width. It applies to all overlapping inputs, not only a narrowed set of
examples.

## Consequences

- Report links followed by explanatory prose, such as
  `[pricing](qa1/12,qtr]$) for details.` and
  `[pricing](qa/7,report]$) for details.`, remain anchors regardless of
  filename or directory spelling.
- TeX interval factors followed by sentence punctuation, such as
  `[f](ux,ab/2]$).` and `[f](αθ,ab/12]$).`, remain complete formulas
  regardless of variable names or endpoint order.
- Trials, titles, leading paths, dotted paths, year-like paths, and closed
  prose groups keep their existing Markdown behavior.
- A formula placed inside an unfinished prose parenthesis and followed by
  ordinary continuation words after its speculative resource close would be
  classified as a Markdown resource under this precedence. This is the
  documented tie-breaker for genuinely ambiguous input; callers that need a
  formula there must separate it from the resource grammar.

## Alternatives Considered

1. **Classify endpoints by word-like spelling, vowels and consonants, alphabet
   runs, script, or length.** Rejected because arbitrary variables and real
   filenames overlap; each threshold produced new pairs such as `ux` versus
   `qtr` or `αθ` versus `πλάνο`.
2. **Decide by price, coefficient, report ID, or denominator digit width.**
   Rejected because one- and two-digit prices and IDs appear on both sides of
   the overlap and the existing compatibility contract forbids width
   ownership.
3. **Decide by bracket label or prose label spelling.** Rejected because
   labels are user content and format labels remain links or formulas
   independently.
4. **Always prefer math or always prefer Markdown links for overlapping
   syntax.** Rejected because each choice consumes either genuine complete
   report resources or genuine complete TeX interval formulas.
