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

export function stripTeXGroups(value: string): string {
  const removalDelta = new Int32Array(value.length + 1);
  const openBraces: number[] = [];
  for (let index = 0; index < value.length; index++) {
    const character = value[index];
    if (character === "\\") {
      index++;
      continue;
    }
    if (character === "{") {
      openBraces.push(index);
      continue;
    }
    if (character === "}" && openBraces.length > 0) {
      const openIndex = openBraces.pop() ?? index;
      removalDelta[openIndex]++;
      removalDelta[index + 1]--;
    }
  }

  let result = "";
  let removalDepth = 0;
  for (let index = 0; index < value.length; index++) {
    removalDepth += removalDelta[index];
    if (removalDepth === 0) result += value[index];
  }
  return result;
}

export function hasTeXCommand(endpoint: string): boolean {
  return /\\[A-Za-z]/u.test(endpoint);
}
