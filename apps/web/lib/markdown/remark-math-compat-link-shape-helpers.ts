export const reportFilenameShapePattern = /^\p{L}[\p{L}\p{N}]*(?:[-_.][\p{L}\p{N}]+)*$/u;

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

const mathLabelOperand = String.raw`(?:\\[A-Za-z]+|\p{L}(?:[_^](?:\{[^{}]*\}|[A-Za-z0-9]))?)`;
const mathLabelExpressionPattern = new RegExp(
  String.raw`^(?:${mathLabelOperand}(?:\s*[+\-*/=]\s*${mathLabelOperand})+|${mathLabelOperand}[_^](?:\{[^{}]*\}|[A-Za-z0-9])|(?:\\[A-Za-z]+\s*)+)$`,
  "u",
);

export function isMathResourceLabel(label: string): boolean {
  const trimmed = label.trim();
  if (trimmed.length === 0) return false;
  if (/^\p{Ll}{1,2}$/u.test(trimmed)) return true;
  return mathLabelExpressionPattern.test(trimmed);
}
