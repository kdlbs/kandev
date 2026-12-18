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
