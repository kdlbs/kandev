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

function hasLongAlphabetRun(value: string): boolean {
  const codePoints = [...value.toLowerCase()].filter((letter) => letter >= "a" && letter <= "z");
  if (codePoints.length < 3) return false;
  let longestRun = 1;
  let runLength = 1;
  let previousStep = 0;
  for (let index = 1; index < codePoints.length; index++) {
    const step = codePoints[index].charCodeAt(0) - codePoints[index - 1].charCodeAt(0);
    if (step === 1 || step === -1) {
      runLength = step === previousStep ? runLength + 1 : 2;
      previousStep = step;
    } else {
      runLength = 1;
      previousStep = 0;
    }
    longestRun = Math.max(longestRun, runLength);
  }
  return longestRun >= Math.min(4, codePoints.length - 1);
}

const cjkReportPattern = /[\p{Script=Han}\p{Script=Hiragana}\p{Script=Katakana}\p{Script=Hangul}]/u;
function hasWordLikeReportFilename(endpoint: string): boolean {
  const other = stripTeXGroups(endpoint.trim());
  if (hasTeXCommand(endpoint) || !/^[A-Za-z]+$/u.test(other) || other.length < 3) return false;
  const letters = other.toLowerCase();
  const vowels = letters.match(/[aeiou]/g)?.length ?? 0;
  if (vowels === 0 || vowels > 2 || vowels === letters.length) return false;
  return !hasLongAlphabetRun(letters);
}

export function hasStandaloneReportFilename(slashEndpoint: string, otherEndpoint: string): boolean {
  const other = stripTeXGroups(otherEndpoint.trim());
  if (hasTeXCommand(otherEndpoint)) return false;
  if (cjkReportPattern.test(other)) return true;
  const directory = stripTeXGroups(slashEndpoint)
    .split("/")
    .find((segment) => /^(?=.*\p{L}{2})\p{L}[\p{L}\p{N}]*$/u.test(segment));
  const versionedDirectory = directory !== undefined && /\d/u.test(directory);
  if (versionedDirectory) {
    if (/^[\p{L}\p{N}]+$/u.test(other)) {
      return (other.match(/\p{L}/gu)?.length ?? 0) >= 3;
    }
    return (other.match(/[A-Za-z]+/g) ?? []).some(hasWordLikeReportFilename);
  }
  if (/[-_.0-9]/u.test(other)) {
    return (other.match(/[A-Za-z]+/g) ?? []).some(hasWordLikeReportFilename);
  }
  return hasWordLikeReportFilename(other);
}
