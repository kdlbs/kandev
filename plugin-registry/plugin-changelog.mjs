import {
  mediaURLPattern,
  pluginChangelogEntryLimit,
  pluginChangelogReleaseLimit,
} from "../scripts/release/pr-changelog-format.mjs";

const versionPattern = /^\d+\.\d+\.\d+$/;
const note = (value) =>
  typeof value === "string" &&
  value.trim() &&
  [...value].length <= 280 &&
  !/[\p{Cc}\p{Cs}\p{Zl}\p{Zp}]/u.test(value);

function validEntry(entry) {
  if (
    !entry ||
    !Number.isSafeInteger(entry.pr) ||
    entry.pr <= 0 ||
    !note(entry.summary)
  )
    return false;
  const { media, category } = entry;
  if (category !== undefined && !["warning", "breaking"].includes(category))
    return false;
  return (
    media === undefined ||
    (media &&
      typeof media.url === "string" &&
      media.url.length <= 1024 &&
      mediaURLPattern.test(media.url) &&
      note(media.alt))
  );
}

export function pluginChangelogReleases(
  raw,
  id,
  repo,
  version,
  compareVersions,
) {
  if (
    raw?.schema_version !== 1 ||
    raw.plugin_id !== id ||
    raw.repository !== repo ||
    raw.version !== version ||
    !Array.isArray(raw.releases) ||
    raw.releases.length > pluginChangelogReleaseLimit
  )
    return [];
  const seen = new Set();
  return raw.releases.flatMap((release) => {
    const {
      version: releaseVersion,
      date,
      release_url,
      entries,
    } = release ?? {};
    if (
      typeof releaseVersion !== "string" ||
      !versionPattern.test(releaseVersion) ||
      compareVersions(releaseVersion, version) > 0 ||
      seen.has(releaseVersion) ||
      typeof date !== "string" ||
      !/^\d{4}-\d{2}-\d{2}$/.test(date) ||
      ![releaseVersion, `v${releaseVersion}`].some(
        (tag) =>
          release_url === `https://github.com/${repo}/releases/tag/${tag}`,
      ) ||
      !Array.isArray(entries) ||
      !entries.length ||
      entries.length > pluginChangelogEntryLimit ||
      !entries.every(validEntry) ||
      new Set(entries.map((entry) => entry.pr)).size !== entries.length
    )
      return [];
    seen.add(releaseVersion);
    return [
      {
        version: releaseVersion,
        date,
        release_url,
        entries: entries.map(({ pr, summary, media, category }) => ({
          pr,
          summary,
          ...(category ? { category } : {}),
          ...(media ? { media: { url: media.url, alt: media.alt } } : {}),
        })),
      },
    ];
  });
}
