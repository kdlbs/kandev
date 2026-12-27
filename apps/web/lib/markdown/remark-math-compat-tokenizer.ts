import {
  isProseLabelColonOpener,
  isPunctuationOrSymbol,
  isWhitespaceCharacter,
  unmatchedProseParenthesisDepth,
} from "./remark-math-compat-prose-context";
import { configuredTextConstructs, numericBracketLinkProbe } from "./remark-math-compat-link-probe";
import {
  createRejectedCloserState,
  recordRejectedCloser,
} from "./remark-math-compat-rejected-closers";

type TokenPoint = {
  line: number;
  column: number;
  offset: number;
  _bufferIndex: number;
  _index: number;
};

type MathToken = {
  type: string;
  start: TokenPoint;
  end: TokenPoint;
};

type LabelToken = MathToken & {
  _balanced?: boolean;
  _inactive?: boolean;
};

type MathTokenizerContext = {
  events: Array<[string, MathToken, unknown]>;
  now(): TokenPoint;
  parser: {
    constructs: {
      text: Record<number, MarkdownTextConstruct | MarkdownTextConstruct[] | undefined>;
    };
  };
  previous: TokenizerCode;
  sliceSerialize(token: Pick<MathToken, "start" | "end">): string;
};

type TokenizerCode = number | null;
type TokenizerState = (code: TokenizerCode) => TokenizerState | undefined;
type MathTextConstruct = {
  name?: string;
  tokenize: (
    this: MathTokenizerContext,
    effects: unknown,
    ok: TokenizerState,
    nok: TokenizerState,
  ) => TokenizerState | undefined;
};
type MarkdownTextConstruct = MathTextConstruct & {
  previous?: (code: TokenizerCode) => boolean;
};
type MathTokenizerEffects = {
  attempt(
    constructs: MarkdownTextConstruct[],
    ok: TokenizerState,
    nok: TokenizerState,
  ): TokenizerState;
  check(
    constructs: MarkdownTextConstruct[],
    ok: TokenizerState,
    nok: TokenizerState,
  ): TokenizerState;
  consume(code: TokenizerCode): void;
  enter(type: string): MathToken;
  exit(type: string): MathToken;
};
type NumericBracketPrefix = {
  active: boolean;
  hasIntegerDigit: boolean;
  hasDecimalPoint: boolean;
  hasFractionDigit: boolean;
  trailingWhitespace: boolean;
};
type RetryTokenizer = {
  context: MathTokenizerContext;
  effects: MathTokenizerEffects;
  nok: TokenizerState;
  openingOffset: number;
  bracketDepth: number;
  followingParenDepth: number;
  afterNumericBracketGroup: boolean;
  escapeNext: boolean;
  recentCharacters: string;
  numericBracketPrefix: NumericBracketPrefix;
  numericBracketLabel?: boolean;
  markdownLinkEndOffset?: number;
  markdownLinkDestinationEndOffset?: number;
  markdownLinkDestinationIsTeXFactor?: boolean;
  proseParenthesisDepth: number;
  mathTextConstruct: MarkdownTextConstruct;
  explicitMathOpener: boolean;
  proseReportScore: number;
  openingRunLength: number;
  closingRunLength: number;
};
export type MathExtension = {
  text?: Record<number, MathTextConstruct | MathTextConstruct[] | undefined>;
};

const openingPunctuationCharacter = /^[\p{Ps}\p{Pi}]$/u;

function hasWhitespaceAtMathBoundary(raw: string): boolean {
  const inner = raw.slice(1, -1);
  return /^\s|\s$/u.test(inner);
}

function isAsciiDigit(code: number | null): boolean {
  return code !== null && code >= 48 && code <= 57;
}

function lastMathTextToken(events: MathTokenizerContext["events"]): MathToken | undefined {
  for (let index = events.length - 1; index >= 0; index--) {
    const [kind, token] = events[index];
    if (kind === "exit" && token.type === "mathText") return token;
  }
  return undefined;
}

function leadingProseReportScore(context: MathTokenizerContext): number {
  for (let index = 0; index < context.events.length && index < 16; index++) {
    const [kind, token] = context.events[index];
    if (kind !== "enter" || token.type !== "data") continue;
    const match = context.sliceSerialize(token).match(/^[^\p{L}]*([\p{L}]+)/u);
    if (!match) continue;
    const word = match[1].toLowerCase();
    if (word === "cost" || word === "estimate") return -2;
    if (word === "compare" || word === "prices") return 2;
    return 0;
  }
  return 0;
}

function rejectsInlineMath(raw: string, nextCode: number | null): boolean {
  if (!raw.startsWith("$") || raw.startsWith("$$") || !raw.endsWith("$")) return false;
  return hasWhitespaceAtMathBoundary(raw) || isCurrencyDelimiterPair(raw, nextCode);
}

function isCurrencyDelimiterPair(raw: string, nextCode: number | null): boolean {
  return isAsciiDigit(raw.charCodeAt(1)) && isAsciiDigit(nextCode);
}

function hasCurrencySeparator(raw: string): boolean {
  const inner = raw.slice(1, -1);
  const amount = inner.match(/^\s*[+-]?\d[\d,]*(?:\.\d+)?(?:\/[A-Za-z][A-Za-z0-9_-]*)?/u);
  if (!amount) return false;

  const separator = inner
    .slice(amount[0].length)
    .replace(/(?:\*{1,2}|_{1,2})/gu, "")
    .trim();
  return (
    separator === "," || /^(?:,\s*)?(?:and|or|then|to|through|about|or\s+about)$/iu.test(separator)
  );
}

function tokenizerCodeCharacter(code: number | null): string | undefined {
  if (code === null) return undefined;
  return code < 0 ? " " : String.fromCodePoint(code);
}

function advanceNumericBracketPrefix(
  prefix: NumericBracketPrefix,
  code: number,
): NumericBracketPrefix {
  if (!prefix.active) return prefix;
  if (isAsciiDigit(code) && !prefix.trailingWhitespace) {
    return prefix.hasDecimalPoint
      ? { ...prefix, hasFractionDigit: true }
      : { ...prefix, hasIntegerDigit: true };
  }

  const character = tokenizerCodeCharacter(code);
  if (
    character === "." &&
    prefix.hasIntegerDigit &&
    !prefix.hasDecimalPoint &&
    !prefix.trailingWhitespace
  ) {
    return { ...prefix, hasDecimalPoint: true };
  }

  if (
    isWhitespaceCharacter(character) &&
    prefix.hasIntegerDigit &&
    (!prefix.hasDecimalPoint || prefix.hasFractionDigit)
  ) {
    return { ...prefix, trailingWhitespace: true };
  }

  return { ...prefix, active: false };
}

function isNumericBracketOpener(prefix: NumericBracketPrefix, code: number): boolean {
  return (
    code === 91 &&
    prefix.active &&
    prefix.hasIntegerDigit &&
    (!prefix.hasDecimalPoint || prefix.hasFractionDigit)
  );
}

function advanceBracketGroup(
  retry: RetryTokenizer,
  code: number,
  recentCharacters: string,
): RetryTokenizer {
  const bracketDepth = retry.escapeNext
    ? retry.bracketDepth
    : advanceDepth(retry.bracketDepth, code, 91, 93);
  return {
    ...retry,
    bracketDepth,
    afterNumericBracketGroup: bracketDepth === 0,
    escapeNext: advanceEscapeState(retry.escapeNext, code),
    recentCharacters,
  };
}

function advanceFollowingParenthesis(
  retry: RetryTokenizer,
  code: number,
  recentCharacters: string,
): RetryTokenizer {
  const followingParenDepth = retry.escapeNext
    ? retry.followingParenDepth
    : advanceDepth(retry.followingParenDepth, code, 40, 41);
  return {
    ...retry,
    followingParenDepth,
    afterNumericBracketGroup: followingParenDepth === 0,
    escapeNext: advanceEscapeState(retry.escapeNext, code),
    recentCharacters,
  };
}

function advanceEscapeState(escapeNext: boolean, code: number): boolean {
  return code === 92 && !escapeNext;
}

function advanceDepth(depth: number, code: number, opening: number, closing: number): number {
  if (code === opening) return depth + 1;
  if (code === closing) return depth - 1;
  return depth;
}

function startBracketGroup(
  retry: RetryTokenizer,
  recentCharacters: string,
  isNumericBracket: boolean,
): RetryTokenizer {
  return {
    ...retry,
    bracketDepth: 1,
    followingParenDepth: 0,
    afterNumericBracketGroup: false,
    escapeNext: false,
    recentCharacters,
    numericBracketPrefix: { ...retry.numericBracketPrefix, active: false },
    numericBracketLabel:
      isNumericBracket && retry.numericBracketPrefix.trailingWhitespace ? true : undefined,
  };
}

function advanceRetryPosition(retry: RetryTokenizer, code: number): RetryTokenizer {
  const recentCharacters = `${retry.recentCharacters}${tokenizerCodeCharacter(code) ?? ""}`.slice(
    -5,
  );
  if (retry.bracketDepth > 0) {
    return advanceBracketGroup(retry, code, recentCharacters);
  }

  if (retry.followingParenDepth > 0) {
    return advanceFollowingParenthesis(retry, code, recentCharacters);
  }

  if (retry.afterNumericBracketGroup && code === 40) {
    return {
      ...retry,
      followingParenDepth: 1,
      afterNumericBracketGroup: false,
      escapeNext: false,
      recentCharacters,
    };
  }

  if (retry.afterNumericBracketGroup && code === 91) {
    return {
      ...retry,
      bracketDepth: 1,
      afterNumericBracketGroup: false,
      recentCharacters,
      numericBracketLabel: undefined,
    };
  }

  const startsNumericBracket = isNumericBracketOpener(retry.numericBracketPrefix, code);
  const startsSizedTexBracket = code === 91 && retry.recentCharacters.endsWith("\\left");
  if (startsNumericBracket || startsSizedTexBracket) {
    return startBracketGroup(retry, recentCharacters, startsNumericBracket);
  }

  return {
    ...retry,
    afterNumericBracketGroup: false,
    recentCharacters,
    numericBracketPrefix: advanceNumericBracketPrefix(retry.numericBracketPrefix, code),
    numericBracketLabel: undefined,
  };
}

function isInsideNumericGroup(retry: RetryTokenizer, next: RetryTokenizer): boolean {
  return (
    retry.bracketDepth > 0 ||
    next.bracketDepth > 0 ||
    retry.followingParenDepth > 0 ||
    next.followingParenDepth > 0
  );
}

function isMathCloserBeforeLinkEnd(retry: RetryTokenizer, offset: number): boolean {
  return (
    retry.markdownLinkDestinationEndOffset === offset + 1 &&
    retry.markdownLinkDestinationIsTeXFactor === true
  );
}

function returnsToMarkdown(retry: RetryTokenizer, code: number, offset: number): boolean {
  if (
    code === 36 &&
    retry.markdownLinkEndOffset !== undefined &&
    offset < retry.markdownLinkEndOffset &&
    !isMathCloserBeforeLinkEnd(retry, offset)
  ) {
    return true;
  }
  if (
    code === 36 &&
    retry.bracketDepth > 0 &&
    retry.numericBracketLabel &&
    !retry.escapeNext &&
    retry.recentCharacters.at(-1) !== ")"
  ) {
    return true;
  }
  if (retry.numericBracketLabel && code === 96) return true;
  return false;
}

function isLeftFlankingDelimiterRun(
  before: string | undefined,
  after: string | undefined,
): boolean {
  return (
    after !== undefined &&
    !isWhitespaceCharacter(after) &&
    (!isPunctuationOrSymbol(after) ||
      isWhitespaceCharacter(before) ||
      isPunctuationOrSymbol(before))
  );
}

function isRightFlankingDelimiterRun(
  before: string | undefined,
  after: string | undefined,
): boolean {
  return (
    before !== undefined &&
    !isWhitespaceCharacter(before) &&
    (!isPunctuationOrSymbol(before) || isWhitespaceCharacter(after) || isPunctuationOrSymbol(after))
  );
}

function isSimpleInlineOpener(
  marker: string | undefined,
  beforeMarker: string | undefined,
  afterDollar: string | undefined,
): boolean {
  if (marker === "`" || (marker !== undefined && openingPunctuationCharacter.test(marker))) {
    return true;
  }

  return (
    (marker === "'" || marker === '"') && isLeftFlankingDelimiterRun(beforeMarker, afterDollar)
  );
}

function isDelimiterRunOpener(
  beforeDollar: string[],
  marker: string | undefined,
  afterDollar: string | undefined,
): boolean {
  if (marker !== "*" && marker !== "_") return false;

  let runStart = beforeDollar.length - 1;
  while (runStart > 0 && beforeDollar[runStart - 1] === marker) runStart--;

  const beforeRun = beforeDollar[runStart - 1];
  const leftFlanking = isLeftFlankingDelimiterRun(beforeRun, afterDollar);
  if (!leftFlanking || marker === "*") return leftFlanking;

  return !isRightFlankingDelimiterRun(beforeRun, afterDollar) || isPunctuationOrSymbol(beforeRun);
}

function endsAtInlineOpener(raw: string, nextCode: number | null): boolean {
  const beforeDollar = Array.from(raw.slice(0, -1));
  const marker = beforeDollar.at(-1);
  const beforeMarker = beforeDollar.at(-2);
  const afterDollar = tokenizerCodeCharacter(nextCode);

  if (isProseLabelColonOpener(beforeDollar, afterDollar)) return true;
  if (isSimpleInlineOpener(marker, beforeMarker, afterDollar)) return true;
  return isDelimiterRunOpener(beforeDollar, marker, afterDollar);
}

function snapshotLabelState(
  events: MathTokenizerContext["events"],
): Array<{ token: LabelToken; balanced: boolean | undefined; inactive: boolean | undefined }> {
  const seen = new Set<MathToken>();
  const snapshot: Array<{
    token: LabelToken;
    balanced: boolean | undefined;
    inactive: boolean | undefined;
  }> = [];
  for (const [, eventToken] of events) {
    if (seen.has(eventToken)) continue;
    seen.add(eventToken);
    if (eventToken.type !== "labelLink" && eventToken.type !== "labelImage") continue;
    const token = eventToken as LabelToken;
    snapshot.push({ token, balanced: token._balanced, inactive: token._inactive });
  }
  return snapshot;
}

function restoreLabelState(
  snapshot: Array<{
    token: LabelToken;
    balanced: boolean | undefined;
    inactive: boolean | undefined;
  }>,
): void {
  for (const { token, balanced, inactive } of snapshot) {
    if (balanced === undefined) {
      delete token._balanced;
    } else {
      token._balanced = balanced;
    }
    if (inactive === undefined) {
      delete token._inactive;
    } else {
      token._inactive = inactive;
    }
  }
}

function continueGuardedMath(
  state: TokenizerState,
  retry: RetryTokenizer,
  code: number,
  offset: number,
): TokenizerState | undefined {
  if (returnsToMarkdown(retry, code, offset)) return retry.nok(code);

  const nextRetry = advanceRetryPosition(retry, code);
  const startsNumericBracket = isNumericBracketOpener(retry.numericBracketPrefix, code);
  if (startsNumericBracket) {
    let markdownLinkEndOffset: number | undefined;
    let markdownLinkDestinationEndOffset: number | undefined;
    let markdownLinkDestinationIsTeXFactor = false;
    const linkProbe = numericBracketLinkProbe(
      retry.context,
      {
        proseDepth: retry.proseParenthesisDepth,
        mathTextConstruct: retry.mathTextConstruct,
        explicitMathOpener: retry.explicitMathOpener,
        proseReportScore: retry.proseReportScore,
      },
      (endOffset, destinationEndOffset, _hasOuterProseClose, destinationIsTeXFactor) => {
        markdownLinkEndOffset = endOffset;
        markdownLinkDestinationEndOffset = destinationEndOffset;
        markdownLinkDestinationIsTeXFactor = destinationIsTeXFactor;
      },
    );
    if (linkProbe) {
      return retry.effects.check(
        [linkProbe],
        (nextCode) =>
          guardRetryState(state(nextCode), {
            ...nextRetry,
            markdownLinkEndOffset,
            markdownLinkDestinationEndOffset,
            markdownLinkDestinationIsTeXFactor,
          }),
        (nextCode) => guardRetryState(state(nextCode), nextRetry),
      )(code);
    }
  }

  // Keep configured Markdown constructs out of numeric TeX bracket and parenthesis groups.
  if (!isInsideNumericGroup(retry, nextRetry)) {
    const constructs = configuredTextConstructs(retry.context, code);
    if (constructs.length > 0) {
      const labelState = snapshotLabelState(retry.context.events);
      return retry.effects.check(
        constructs,
        (nextCode) => {
          restoreLabelState(labelState);
          return retry.nok(nextCode);
        },
        (nextCode) => {
          restoreLabelState(labelState);
          return guardRetryState(state(nextCode), nextRetry);
        },
      )(code);
    }
  }

  return guardRetryState(state(code), nextRetry);
}

function guardRetryState(
  state: TokenizerState | undefined,
  retry: RetryTokenizer,
): TokenizerState | undefined {
  if (!state) return undefined;

  return (code) => {
    if (code === null) return state(code);

    const offset = retry.context.now().offset;
    if (code === 36 && offset === retry.openingOffset + retry.openingRunLength) {
      return guardRetryState(state(code), {
        ...retry,
        openingRunLength: retry.openingRunLength + 1,
      });
    }

    if (retry.closingRunLength > 0) {
      if (code === 36) {
        return guardRetryState(state(code), {
          ...retry,
          closingRunLength: retry.closingRunLength + 1,
        });
      }
      if (retry.closingRunLength === retry.openingRunLength) return state(code);
      return continueGuardedMath(state, { ...retry, closingRunLength: 0 }, code, offset);
    }

    if (code === 36 && offset > retry.openingOffset) {
      if (returnsToMarkdown(retry, code, offset)) return retry.nok(code);
      return guardRetryState(state(code), { ...retry, closingRunLength: 1 });
    }

    return continueGuardedMath(state, retry, code, offset);
  };
}

export function guardSingleDollarTokenizer(construct: MathTextConstruct): void {
  const original = construct.tokenize;
  const mathTextConstruct: MarkdownTextConstruct = { ...construct, tokenize: original };
  const mathTextLookaheadConstruct: MarkdownTextConstruct = {
    ...mathTextConstruct,
    tokenize(effects, ok, nok) {
      const guardedOk: TokenizerState = (code) => {
        const token = lastMathTextToken(this.events);
        if (token && rejectsInlineMath(this.sliceSerialize(token), code)) return nok(code);
        return ok(code);
      };
      return mathTextConstruct.tokenize.call(this, effects, guardedOk, nok);
    },
  };
  const rejectedClosers = createRejectedCloserState<MathTokenizerContext["events"]>();

  construct.tokenize = function (effects, ok, nok) {
    const openingPoint = this.now();
    const openingOffset = openingPoint.offset;
    const proseParenthesisDepth = unmatchedProseParenthesisDepth(this, openingOffset);
    const rejectionKind = rejectedClosers.offsets.get(this.events)?.get(openingOffset);
    const followsRejectedCloser = rejectionKind !== undefined;
    const nestedRejectedCloser = rejectionKind === true;

    const guardedOk: TokenizerState = (code) => {
      const token = lastMathTextToken(this.events);
      if (token) {
        const raw = this.sliceSerialize(token);
        const rejected = rejectsInlineMath(raw, code);
        const retryAtMarkdownBoundary = followsRejectedCloser && endsAtInlineOpener(raw, code);
        if (rejected || retryAtMarkdownBoundary) {
          const isCurrency = isCurrencyDelimiterPair(raw, code) && hasCurrencySeparator(raw);
          const rememberRejectedCloser = !followsRejectedCloser || isCurrency;
          if (rejected && rememberRejectedCloser) {
            recordRejectedCloser({
              state: rejectedClosers,
              events: this.events,
              closeOffset: token.end.offset - 1,
              line: token.end.line,
              followsRejectedCloser,
              isCurrency,
            });
          }
          return nok(code);
        }
      }
      return ok(code);
    };

    const followsLineEnding = this.previous === -3 || this.previous === -4 || this.previous === -5;
    const freshLineGuarded =
      !followsRejectedCloser &&
      followsLineEnding &&
      proseParenthesisDepth > 0 &&
      openingPoint.line > 1 &&
      rejectedClosers.currencyLines.get(this.events)?.has(openingPoint.line - 1) === true;
    const start = original.call(this, effects, guardedOk, nok);
    if (!followsRejectedCloser && !freshLineGuarded) return start;
    return guardRetryState(start, {
      context: this,
      effects: effects as MathTokenizerEffects,
      nok,
      openingOffset,
      explicitMathOpener: (nestedRejectedCloser || freshLineGuarded) && proseParenthesisDepth > 0,
      proseReportScore: leadingProseReportScore(this),
      openingRunLength: 0,
      closingRunLength: 0,
      bracketDepth: 0,
      followingParenDepth: 0,
      afterNumericBracketGroup: false,
      escapeNext: false,
      recentCharacters: "",
      numericBracketPrefix: {
        active: true,
        hasIntegerDigit: false,
        hasDecimalPoint: false,
        hasFractionDigit: false,
        trailingWhitespace: false,
      },
      proseParenthesisDepth,
      mathTextConstruct: mathTextLookaheadConstruct,
    });
  };
}
