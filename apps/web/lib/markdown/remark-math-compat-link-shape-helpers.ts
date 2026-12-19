export const reportFilenameShapePattern = /^\p{L}[\p{L}\p{N}]*(?:[-_.][\p{L}\p{N}]+)*$/u;
export const cjkLetterPattern =
  /[\p{Script=Han}\p{Script=Hiragana}\p{Script=Katakana}\p{Script=Hangul}]/u;

export function hasAlphabetRun(value: string, minLength = 3): boolean {
  const codePoints = [...value].map((letter) => letter.codePointAt(0) ?? 0);
  if (codePoints.length < minLength || codePoints.length < 3) return false;
  let runLength = 1;
  let previousStep = 0;
  for (let index = 1; index < codePoints.length; index++) {
    const step = codePoints[index] - codePoints[index - 1];
    if (step === 1 || step === -1) {
      runLength = step === previousStep ? runLength + 1 : 2;
      previousStep = step;
    } else {
      runLength = 1;
      previousStep = 0;
    }
    if (runLength >= minLength) return true;
  }
  return false;
}

export function codePointCharacter(code: number): string | undefined {
  if (code < 0 || code > 0x10ffff) return undefined;
  try {
    return String.fromCodePoint(code);
  } catch {
    return undefined;
  }
}

export function isHighSurrogate(code: number): boolean {
  return code >= 0xd800 && code <= 0xdbff;
}

export function isLowSurrogate(code: number): boolean {
  return code >= 0xdc00 && code <= 0xdfff;
}

export function isProbeWhitespace(code: number): boolean {
  if (code < 0) return true;
  const character = codePointCharacter(code);
  return character !== undefined && /\s/u.test(character);
}

export function isProbeProseCharacter(character: string): boolean {
  return /[\p{L}\p{N}]/u.test(character);
}

export function isProbeFormattingDelimiter(code: number): boolean {
  return code === 42 || code === 95 || code === 126;
}

export function findIntervalSeparator(body: string): number {
  let depth = 0;
  for (let index = 0; index < body.length; index++) {
    const character = body[index];
    if (character === "\\") {
      index++;
      continue;
    }
    if (character === "{" || character === "(") {
      depth++;
    } else if (character === "}" || character === ")") {
      depth--;
    } else if (depth === 0 && (character === "," || character === ";")) {
      return index;
    }
  }
  return -1;
}

export function isYearLikeEndpoint(endpoint: string): boolean {
  return /^\d{4,}$/u.test(endpoint.trim());
}

export function hasLeadingPathSyntax(body: string): boolean {
  const trimmed = body.trim();
  return /^(?:\/|#|\?|\.{1,2}\/)/u.test(trimmed) || /^[A-Za-z][A-Za-z0-9+.-]*:/u.test(trimmed);
}

export function hasValidBracesAndCommas(value: string): boolean {
  let braceDepth = 0;
  for (const character of value) {
    if (character === "{") {
      braceDepth++;
    } else if (character === "}") {
      braceDepth--;
      if (braceDepth < 0) return false;
    } else if (character === "," && braceDepth === 0) {
      return false;
    }
  }
  return braceDepth === 0;
}

type ProseConnectorToken = { type: string; end: { offset: number } };

export function precedingProseConnector<Token extends ProseConnectorToken>(
  events: Array<[string, Token, unknown]>,
  openingOffset: number,
  serialize: (token: Token) => string,
): string | undefined {
  let inspected = 0;
  for (let index = events.length - 1; index >= 0 && inspected < 64; index--, inspected++) {
    const [kind, token] = events[index];
    if (kind !== "enter" || token.type !== "data") continue;
    if (token.end.offset > openingOffset) continue;
    if (token.end.offset < openingOffset) return undefined;
    const text = serialize(token).trimEnd();
    return text.match(/(?:^|[^\p{L}])(or|and|then)$/iu)?.[1]?.toLowerCase();
  }
  return undefined;
}
