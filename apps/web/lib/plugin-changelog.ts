import type { MarketplaceEntry, PluginRecord } from "@/lib/types/plugins";

export type PluginReleaseEntry = {
  pr: number;
  summary: string;
  category?: "warning" | "breaking";
  media?: { url: string; alt: string };
};

export type PluginRelease = {
  version: string;
  date: string;
  release_url: string;
  entries: PluginReleaseEntry[];
};

export type PluginChangelog = {
  id: string;
  name: string;
  installed: string;
  available?: string;
  releases: PluginRelease[];
};

const mediaURL =
  /^https:\/\/(?:raw\.githubusercontent\.com|media\.githubusercontent\.com|github\.com\/user-attachments)\/[A-Za-z0-9._~/%-]+$/;
const releaseURL =
  /^https:\/\/github\.com\/([A-Za-z0-9_.-]+\/[A-Za-z0-9_.-]+)\/releases\/tag\/v?(\d+\.\d+\.\d+)$/;
const repoURL = /^https:\/\/github\.com\/([A-Za-z0-9_.-]+\/[A-Za-z0-9_.-]+)\/?$/i;

function isReleaseEntry(item: unknown): item is PluginReleaseEntry {
  if (!item || typeof item !== "object") return false;
  const { summary, pr, media, category } = item as Partial<PluginReleaseEntry>;
  return (
    (category === undefined || category === "warning" || category === "breaking") &&
    Number.isSafeInteger(pr) &&
    Number(pr) > 0 &&
    typeof summary === "string" &&
    !!summary.trim() &&
    [...summary].length <= 280 &&
    (!media ||
      (typeof media.alt === "string" &&
        !!media.alt.trim() &&
        typeof media.url === "string" &&
        mediaURL.test(media.url)))
  );
}

function isRelease(item: unknown, repository?: string): item is PluginRelease {
  if (!item || typeof item !== "object") return false;
  const { version, release_url, entries, date } = item as Partial<PluginRelease>;
  const match = typeof release_url === "string" ? releaseURL.exec(release_url) : null;
  return (
    !!match &&
    match[2] === version &&
    (!repository || match[1].toLowerCase() === repository) &&
    typeof date === "string" &&
    /^\d{4}-\d{2}-\d{2}$/.test(date) &&
    Array.isArray(entries) &&
    entries.length > 0 &&
    entries.length <= 1000 &&
    entries.every(isReleaseEntry)
  );
}

export function getInstalledPluginChangelog(
  installed: readonly PluginRecord[],
  catalog: ReadonlyMap<string, MarketplaceEntry>,
): PluginChangelog[] {
  return installed
    .filter((plugin) => plugin.status !== "uninstalled")
    .map((plugin) => {
      const published = catalog.get(plugin.id);
      const repository = repoURL.exec(plugin.repo_url ?? "")?.[1].toLowerCase();
      const releases = Array.isArray(published?.changelog)
        ? published.changelog
            .slice(0, 12)
            .filter((item) => isRelease(item, repository))
            .sort(
              (a, b) =>
                b.date.localeCompare(a.date) ||
                b.version.localeCompare(a.version, undefined, { numeric: true }),
            )
        : [];
      return {
        id: plugin.id,
        name: plugin.display_name || plugin.id,
        installed: plugin.version,
        available:
          published?.install_state === "update_available" &&
          published.installed_version === plugin.version
            ? published.version
            : undefined,
        releases,
      };
    });
}
