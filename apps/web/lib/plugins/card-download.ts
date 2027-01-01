import { useCallback, useContext, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { CardUserGestureContext } from "./card-user-gesture";

export type CardDownloadMime = "text/plain" | "text/csv" | "application/json";

export type CardDownloadInput = {
  filename: string;
  content: string;
  mime?: CardDownloadMime;
};

export const MAX_DOWNLOAD_BYTES = 1024 * 1024;
const MAX_DOWNLOAD_FILENAME_BYTES = 200;
const DOWNLOAD_URL_REVOKE_DELAY_MS = 1_000;
const DEFAULT_DOWNLOAD_STEM = "export";
const DOWNLOAD_EXTENSIONS: Record<CardDownloadMime, string> = {
  "text/plain": ".txt",
  "text/csv": ".csv",
  "application/json": ".json",
};
const WINDOWS_RESERVED_NAME = /^(con|prn|aux|nul|com[1-9]|lpt[1-9])$/i;
const INVISIBLE_OR_CONTROL_CHARS =
  /[\u0000-\u001f\u007f\u061c\u200b-\u200f\u202a-\u202e\u2066-\u2069\ufeff]/g;
const FORBIDDEN_FILENAME_CHARS = /[<>:"|?*]/g;
const CSV_FORMULA_PREFIX = /^\ufeff?[=+\-@\t\r]|^[\ufeff \t\r\n]*[=+\-@]/;

export function isAllowedDownloadMime(mime: unknown): mime is CardDownloadMime {
  return (
    typeof mime === "string" && Object.prototype.hasOwnProperty.call(DOWNLOAD_EXTENSIONS, mime)
  );
}

function truncateUtf8(value: string, maxBytes: number): string {
  const encoder = new TextEncoder();
  if (encoder.encode(value).byteLength <= maxBytes) return value;
  let result = "";
  let bytes = 0;
  for (const char of value) {
    const charBytes = encoder.encode(char).byteLength;
    if (bytes + charBytes > maxBytes) break;
    result += char;
    bytes += charBytes;
  }
  return result;
}

export function sanitizeDownloadFilename(rawName: unknown, mime: CardDownloadMime): string {
  const extension = DOWNLOAD_EXTENSIONS[mime];
  const raw = typeof rawName === "string" ? rawName : "";
  const base = raw.split(/[\\/]/).pop() ?? "";
  const cleaned = base
    .replace(INVISIBLE_OR_CONTROL_CHARS, "")
    .replace(FORBIDDEN_FILENAME_CHARS, "-")
    .replace(/\s+/g, " ")
    .replace(/^[.\s-]+|[.\s-]+$/g, "");

  const lastDot = cleaned.lastIndexOf(".");
  let stem = lastDot > 0 ? cleaned.slice(0, lastDot).replace(/^[.\s-]+|[.\s-]+$/g, "") : cleaned;
  if (!stem) stem = DEFAULT_DOWNLOAD_STEM;
  const firstSegment = stem.split(".")[0] ?? "";
  if (WINDOWS_RESERVED_NAME.test(firstSegment)) stem = `${DEFAULT_DOWNLOAD_STEM}-${stem}`;

  const maxStemBytes = MAX_DOWNLOAD_FILENAME_BYTES - extension.length;
  stem = truncateUtf8(stem, maxStemBytes).replace(/^[.\s-]+|[.\s-]+$/g, "");
  return `${stem || DEFAULT_DOWNLOAD_STEM}${extension}`;
}

function isCsvDelimiter(ch: string | undefined): boolean {
  return ch === "," || ch === "\n" || ch === "\r";
}

function readQuotedCsvField(content: string, start: number): { value: string; nextIndex: number } {
  let value = "";
  let i = start + 1;
  while (i < content.length) {
    const ch = content[i]!;
    if (ch !== '"') {
      value += ch;
      i += 1;
      continue;
    }
    if (content[i + 1] === '"') {
      value += '"';
      i += 2;
      continue;
    }
    i += 1;
    break;
  }
  while (i < content.length && !isCsvDelimiter(content[i])) {
    value += content[i]!;
    i += 1;
  }
  return { value, nextIndex: i };
}

function readPlainCsvField(content: string, start: number): { value: string; nextIndex: number } {
  let i = start;
  while (i < content.length && !isCsvDelimiter(content[i])) {
    i += 1;
  }
  return { value: content.slice(start, i), nextIndex: i };
}

function neutralizeCsvCell(value: string, wasQuoted: boolean): string {
  const safe = CSV_FORMULA_PREFIX.test(value) ? `'${value}` : value;
  if (!wasQuoted && !/[",\r\n]/.test(safe)) return safe;
  return `"${safe.replace(/"/g, '""')}"`;
}

export function neutralizeCsvFormulas(content: string): string {
  let out = "";
  let i = 0;

  while (i < content.length) {
    const wasQuoted = content[i] === '"';
    const field = wasQuoted ? readQuotedCsvField(content, i) : readPlainCsvField(content, i);
    out += neutralizeCsvCell(field.value, wasQuoted);
    i = field.nextIndex;

    const ch = content[i];
    if (!ch) break;
    if (ch === "\r" && content[i + 1] === "\n") {
      out += "\r\n";
      i += 2;
    } else {
      out += ch;
      i += 1;
    }
  }

  return out;
}

export function triggerDownload(bytes: Uint8Array<ArrayBuffer>, safeName: string): void {
  const blob = new Blob([bytes], { type: "application/octet-stream" });
  const url = URL.createObjectURL(blob);
  try {
    const link = document.createElement("a");
    link.href = url;
    link.download = safeName;
    link.rel = "noopener noreferrer";
    link.style.display = "none";
    document.body.appendChild(link);
    link.click();
    link.remove();
  } finally {
    window.setTimeout(() => URL.revokeObjectURL(url), DOWNLOAD_URL_REVOKE_DELAY_MS);
  }
}

export function useCardDownload(
  isLive: () => boolean,
  hasUserActivation: () => boolean,
): {
  run: (input: CardDownloadInput) => Promise<boolean>;
  readonly pending: boolean;
  readonly error: string;
  readonly done: boolean;
} {
  const { t } = useTranslation("plugins");
  const userGesture = useContext(CardUserGestureContext);
  const [pending, setPending] = useState(false);
  const [error, setError] = useState("");
  const [done, setDone] = useState(false);
  const inFlight = useRef(false);

  const run = useCallback(
    async (input: CardDownloadInput): Promise<boolean> => {
      if (inFlight.current) return false;
      if (!userGesture.consume() || !hasUserActivation()) {
        setError(t("chatCardTaskClickRequired"));
        setDone(false);
        return false;
      }
      if (!isLive()) {
        setError(t("chatCardTaskRequiresLive"));
        setDone(false);
        return false;
      }
      const mime = input?.mime === undefined ? "text/plain" : input.mime;
      if (!isAllowedDownloadMime(mime)) {
        setError(t("chatCardDownloadTypeNotAllowed"));
        setDone(false);
        return false;
      }
      if (typeof input?.content !== "string") {
        setError(t("chatCardDownloadInvalidContent"));
        setDone(false);
        return false;
      }

      inFlight.current = true;
      setPending(true);
      setError("");
      setDone(false);
      try {
        const prepared = mime === "text/csv" ? neutralizeCsvFormulas(input.content) : input.content;
        const bytes = new TextEncoder().encode(prepared);
        if (bytes.byteLength > MAX_DOWNLOAD_BYTES) {
          setError(t("chatCardDownloadTooLarge"));
          return false;
        }
        triggerDownload(bytes, sanitizeDownloadFilename(input.filename, mime));
        setDone(true);
        return true;
      } catch {
        setError(t("chatCardTaskActionError"));
        return false;
      } finally {
        inFlight.current = false;
        setPending(false);
      }
    },
    [isLive, hasUserActivation, t, userGesture],
  );

  return { run, pending, error, done };
}
