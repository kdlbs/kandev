export const reportFilenameShapePattern = /^\p{L}[\p{L}\p{N}]*(?:[-_.][\p{L}\p{N}]+)*$/u;
export const cjkLetterPattern =
  /[\p{Script=Han}\p{Script=Hiragana}\p{Script=Katakana}\p{Script=Hangul}]/u;
export const filenameVowelPattern =
  /[aeiouyàáâãäåèéêëìíîïòóôõöùúûüýÿαεηιουωάέήίόύώϊϋΐΰаеёиоуыэюя]/iu;

export function hasSequentialAlphabetRun(value: string): boolean {
  const codePoints = [...value].map((letter) => letter.codePointAt(0) ?? 0);
  if (codePoints.length < 2) return false;
  const step = codePoints[1] - codePoints[0];
  if (step !== 1 && step !== -1) return false;
  return codePoints.every(
    (codePoint, index) => index === 0 || codePoint - codePoints[index - 1] === step,
  );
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
