const whitespaceCharacter = /^\s$/u;
const punctuationOrSymbolCharacter = /^[\p{P}\p{S}]$/u;
const openingPunctuationCharacter = /^[\p{Ps}\p{Pi}]$/u;

export function isWhitespaceCharacter(value: string | undefined): boolean {
  return value !== undefined && whitespaceCharacter.test(value);
}

export function isPunctuationOrSymbol(value: string | undefined): boolean {
  return value !== undefined && punctuationOrSymbolCharacter.test(value);
}

function hasInlineContentAfterColon(afterDollar: string): boolean {
  return (
    !isWhitespaceCharacter(afterDollar) &&
    (!isPunctuationOrSymbol(afterDollar) ||
      afterDollar === "\\" ||
      openingPunctuationCharacter.test(afterDollar))
  );
}

function skipParenthesizedUnit(beforeDollar: string[], closingIndex: number): number {
  let depth = 0;
  for (let index = closingIndex; index >= 0; index--) {
    if (beforeDollar[index] === ")") {
      depth++;
    } else if (beforeDollar[index] === "(") {
      depth--;
      if (depth === 0) return index - 1;
    }
  }
  return -1;
}

function isLabelSuffixCharacter(character: string): boolean {
  return /^[*_~%‰°\s]$/u.test(character);
}

function isEscapedLabelSuffix(beforeDollar: string[], index: number): boolean {
  return (
    beforeDollar[index] === "\\" &&
    index + 1 < beforeDollar.length &&
    isLabelSuffixCharacter(beforeDollar[index + 1])
  );
}

function skipLabelSuffixCharacters(beforeDollar: string[], startIndex: number): number {
  let index = startIndex;
  while (index >= 0) {
    if (isLabelSuffixCharacter(beforeDollar[index])) {
      index--;
      continue;
    }
    if (isEscapedLabelSuffix(beforeDollar, index)) {
      index--;
      continue;
    }
    break;
  }
  return index;
}

function skipLabelDecorations(beforeDollar: string[], startIndex: number): number {
  let index = startIndex;
  for (;;) {
    const next = skipLabelSuffixCharacters(beforeDollar, index);
    if (next < 0 || beforeDollar[next] !== ")") return next;
    index = skipParenthesizedUnit(beforeDollar, next);
    if (index < 0) return -1;
  }
}

export function isProseLabelColonOpener(
  beforeDollar: string[],
  afterDollar: string | undefined,
): boolean {
  if (beforeDollar.at(-1) !== ":" || afterDollar === undefined) return false;
  if (!hasInlineContentAfterColon(afterDollar)) return false;
  const index = skipLabelDecorations(beforeDollar, beforeDollar.length - 2);
  return index >= 0 && /[\p{L}\p{N}]/u.test(beforeDollar[index]);
}

type SourceToken = {
  type: string;
  start: { offset: number };
  end: { offset: number };
};

type ProseContext<Token extends SourceToken> = {
  events: Array<[string, Token, unknown]>;
  sliceSerialize(token: Pick<Token, "start" | "end">): string;
};

function isPriorProseToken(kind: string, token: SourceToken, beforeOffset: number): boolean {
  return (
    kind === "enter" &&
    (token.type === "data" ||
      token.type === "characterEscape" ||
      token.type === "characterReference") &&
    token.start.offset < beforeOffset &&
    token.end.offset <= beforeOffset
  );
}

function advanceEscapedParenthesis(source: string, depth: number): number {
  if (source === "\\(") return depth + 1;
  if (source === "\\)" && depth > 0) return depth - 1;
  return depth;
}

function advanceParenthesisDepth(source: string, depth: number, tokenType: string): number {
  if (tokenType === "characterEscape") return advanceEscapedParenthesis(source, depth);
  if (tokenType === "characterReference") {
    const character = parenthesisCharacterReference(source);
    return advanceParenthesisCharacter(character, depth);
  }

  let escaped = false;
  for (const character of source) {
    if (escaped) {
      escaped = false;
    } else if (character === "\\") {
      escaped = true;
    } else if (character === "(") {
      depth++;
    } else if (character === ")" && depth > 0) {
      depth--;
    }
  }
  return depth;
}

export function parenthesisCharacterReference(source: string): string | undefined {
  if (source === "&lpar;") return "(";
  if (source === "&rpar;") return ")";

  const numeric = source.match(/^&#(?:([0-9]+)|[xX]([0-9a-fA-F]+));$/u);
  if (!numeric) return undefined;

  const codePoint = Number.parseInt(numeric[1] ?? numeric[2], numeric[1] ? 10 : 16);
  if (codePoint === 40) return "(";
  if (codePoint === 41) return ")";
  return undefined;
}

function advanceParenthesisCharacter(character: string | undefined, depth: number): number {
  if (character === "(") return depth + 1;
  if (character === ")" && depth > 0) return depth - 1;
  return depth;
}

type ProseDepthState = {
  index: number;
  depth: number;
  seen: Set<string>;
};

const proseDepthCache = new WeakMap<Array<[string, SourceToken, unknown]>, ProseDepthState>();

export function hasCurrencyEvidenceOnPreviousLine<Token extends SourceToken>(
  events: Array<[string, Token, unknown]>,
  currencyCloseOffsets: number[] | undefined,
  openingOffset: number,
): boolean {
  if (!currencyCloseOffsets || currencyCloseOffsets.length === 0) return false;
  let lineBreakStart: number | undefined;
  let currentLineStart = 0;
  for (let index = events.length - 1; index >= 0; index--) {
    const [kind, token] = events[index];
    if (kind !== "enter" || token.type !== "lineEnding" || token.end.offset > openingOffset) {
      continue;
    }
    if (lineBreakStart === undefined) {
      if (token.end.offset !== openingOffset) return false;
      lineBreakStart = token.start.offset;
      continue;
    }
    currentLineStart = token.end.offset;
    break;
  }
  if (lineBreakStart === undefined || lineBreakStart <= currentLineStart) return false;
  for (let index = currencyCloseOffsets.length - 1; index >= 0; index--) {
    const offset = currencyCloseOffsets[index];
    if (offset >= lineBreakStart || offset < currentLineStart) continue;
    return true;
  }
  return false;
}

export function unmatchedProseParenthesisDepth<Token extends SourceToken>(
  context: ProseContext<Token>,
  beforeOffset: number,
): number {
  let state = proseDepthCache.get(context.events);
  if (!state || state.index > context.events.length) {
    state = { index: 0, depth: 0, seen: new Set<string>() };
    proseDepthCache.set(context.events, state);
  }

  while (state.index < context.events.length) {
    const [kind, token] = context.events[state.index];
    if (!isPriorProseToken(kind, token, beforeOffset)) {
      if (token.end.offset > beforeOffset && token.type === "data") break;
      state.index++;
      continue;
    }

    const range = `${token.start.offset}:${token.end.offset}`;
    if (!state.seen.has(range)) {
      state.seen.add(range);
      state.depth = advanceParenthesisDepth(context.sliceSerialize(token), state.depth, token.type);
    }
    state.index++;
  }

  return state.depth;
}
