export const SANDBOX_URI_PREFIX = "sandbox:/mnt/data/";
export const MAX_SANDBOX_URI_BYTES = 4096;
const MARKDOWN_SANDBOX_CANDIDATE = "kandevSandboxDestination";

type SandboxNode = { data?: Record<string, unknown> };

export function setMarkdownSandboxCandidate(node: unknown, value: string): void {
  if (!node || typeof node !== "object") return;
  const target = node as SandboxNode;
  const data = (target.data ??= {});
  data[MARKDOWN_SANDBOX_CANDIDATE] = value;
}

export function readMarkdownSandboxCandidate(node: unknown): string | null {
  if (!node || typeof node !== "object") return null;
  const data = (node as SandboxNode).data;
  const value = data?.[MARKDOWN_SANDBOX_CANDIDATE];
  return typeof value === "string" && value.length > 0 ? value : null;
}

const DOUBLE_ENCODING = /%[0-9A-Fa-f]{2}/;
const UTF8_DECODER = new TextDecoder("utf-8", { fatal: true });

function isUnreservedByte(value: number): boolean {
  return (
    (value >= 0x41 && value <= 0x5a) ||
    (value >= 0x61 && value <= 0x7a) ||
    (value >= 0x30 && value <= 0x39) ||
    value === 0x2d ||
    value === 0x2e ||
    value === 0x5f ||
    value === 0x7e
  );
}

function isUpperHex(value: string): boolean {
  return /^[0-9A-F]$/.test(value);
}

function hexValue(value: string): number {
  return Number.parseInt(value, 16);
}

function isControlCodePoint(value: number): boolean {
  return value <= 0x1f || (value >= 0x7f && value <= 0x9f);
}

export function canonicalSandboxSegment(segment: string): string {
  let encoded = "";
  for (const byte of new TextEncoder().encode(segment)) {
    if (isUnreservedByte(byte)) {
      encoded += String.fromCharCode(byte);
    } else {
      encoded += `%${byte.toString(16).toUpperCase().padStart(2, "0")}`;
    }
  }
  return encoded;
}

function decodeCanonicalSegment(segment: string): string | null {
  if (!segment) return null;
  const bytes: number[] = [];
  for (let index = 0; index < segment.length; index += 1) {
    const char = segment[index];
    const code = char.charCodeAt(0);
    if (code > 0x7f) return null;
    if (isUnreservedByte(code)) {
      bytes.push(code);
      continue;
    }
    if (char !== "%") return null;
    const high = segment[index + 1];
    const low = segment[index + 2];
    if (high === undefined || low === undefined || !isUpperHex(high) || !isUpperHex(low)) {
      return null;
    }
    bytes.push((hexValue(high) << 4) | hexValue(low));
    index += 2;
  }
  try {
    return UTF8_DECODER.decode(Uint8Array.from(bytes));
  } catch {
    return null;
  }
}

function isValidDecodedSegment(decoded: string): boolean {
  if (!decoded || decoded === "." || decoded === "..") return false;
  if (decoded.includes("/") || decoded.includes("\\")) return false;
  if (DOUBLE_ENCODING.test(decoded)) return false;
  for (const character of decoded) {
    const code = character.codePointAt(0);
    if (code !== undefined && isControlCodePoint(code)) return false;
  }
  return true;
}

/** Accepts only exact `sandbox:/mnt/data/` names with canonical UTF-8 segments. */
export function isCanonicalSandboxUri(value: string): boolean {
  if (typeof value !== "string") return false;
  if (new TextEncoder().encode(value).length > MAX_SANDBOX_URI_BYTES) return false;
  if (!value.startsWith(SANDBOX_URI_PREFIX)) return false;
  const remainder = value.slice(SANDBOX_URI_PREFIX.length);
  if (!remainder) return false;
  const segments = remainder.split("/");
  for (const segment of segments) {
    const decoded = decodeCanonicalSegment(segment);
    if (decoded === null || !isValidDecodedSegment(decoded)) return false;
    if (canonicalSandboxSegment(decoded) !== segment) return false;
  }
  return true;
}

/** Derives the exact full-workspace-path sandbox name for a preview path. */
export function defaultSandboxUri(path: string): string | null {
  if (typeof path !== "string" || !path.trim() || path.includes("\0")) return null;
  const normalized = path.replaceAll("\\", "/");
  if (normalized.startsWith("/") || /^[a-z][a-z0-9+.-]*:/i.test(normalized)) return null;
  const segments = normalized.split("/").filter((segment) => segment !== "" && segment !== ".");
  if (segments.length === 0 || segments.includes("..")) return null;
  const encoded = segments.map(canonicalSandboxSegment).join("/");
  const uri = `${SANDBOX_URI_PREFIX}${encoded}`;
  return isCanonicalSandboxUri(uri) ? uri : null;
}
