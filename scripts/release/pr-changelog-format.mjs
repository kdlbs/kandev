export const fragmentBytes = 32 * 1024;
export const pluginChangelogBytes = 2 * 1024 * 1024;
export const pluginChangelogReleaseLimit = 12;
export const pluginChangelogEntryLimit = 1000;
export const fragmentDirectory = ".changelog";
export const fragmentPattern = /^\.changelog\/pr-([1-9][0-9]*)\.json$/u;
export const isFragmentPath = (path) =>
  path === fragmentDirectory || path.startsWith(`${fragmentDirectory}/`);

const invalidCharacters = /[\p{Cc}\p{Cs}\p{Zl}\p{Zp}]/u;
const whitespace = /\p{White_Space}/u;

export const mediaURLPattern =
  /^https:\/\/(?:raw\.githubusercontent\.com|media\.githubusercontent\.com|github\.com\/user-attachments)\/[A-Za-z0-9._~/%-]+$/;

function note(value) {
  if (typeof value !== "string" || invalidCharacters.test(value))
    throw new Error("invalid note text");
  let start = 0;
  let end = value.length;
  while (start < end && whitespace.test(value[start])) start++;
  while (end > start && whitespace.test(value[end - 1])) end--;
  const trimmed = value.slice(start, end);
  if ([...trimmed].length > 280) throw new Error("note exceeds 280 characters");
  return trimmed;
}

export function rejectDuplicateKeys(text) {
  const objects = [];
  for (const match of text.matchAll(/"(?:[^"\\]|\\[\s\S])*"(\s*:)?|[{}]/g)) {
    if (match[0] === "{") objects.push(new Set());
    else if (match[0] === "}") objects.pop();
    else if (match[1]) {
      const key = JSON.parse(match[0].slice(0, -1));
      const keys = objects.at(-1);
      if (keys.has(key)) throw new Error("duplicate JSON key");
      keys.add(key);
    }
  }
}

function checkObject(value, fields) {
  if (
    !value ||
    Array.isArray(value) ||
    typeof value !== "object" ||
    Object.keys(value).some((key) => !fields.includes(key))
  ) {
    throw new Error("unexpected JSON fields");
  }
}

export function parseFragment(raw) {
  if (raw.length > fragmentBytes) throw new Error("fragment exceeds 32 KiB");
  let text;
  let value;
  try {
    text = new TextDecoder("utf-8", { fatal: true, ignoreBOM: true }).decode(
      raw,
    );
    value = JSON.parse(text);
  } catch {
    throw new Error("fragment must contain valid UTF-8 JSON");
  }
  rejectDuplicateKeys(text);
  checkObject(value, ["schemaVersion", "summary", "media", "category"]);
  if (value.schemaVersion !== 2) throw new Error("unsupported schema version");
  const summary = note(value.summary);
  if (!summary) throw new Error("entry has no summary");
  const entry = { schemaVersion: 2, summary };
  if (Object.hasOwn(value, "category")) {
    if (!["warning", "breaking"].includes(value.category))
      throw new Error("invalid entry category");
    entry.category = value.category;
  }
  if (!Object.hasOwn(value, "media")) return entry;
  checkObject(value.media, ["url", "alt"]);
  const alt = note(value.media.alt);
  const url = value.media.url;
  if (
    !alt ||
    typeof url !== "string" ||
    url.length > 1024 ||
    !mediaURLPattern.test(url)
  ) {
    throw new Error("invalid image URL or alternative text");
  }
  return { ...entry, media: { url, alt } };
}
