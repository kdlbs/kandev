"use client";

import { EntryCategory } from "./entry-category";
import { useTranslation } from "react-i18next";
import { usePluginChangelog } from "@/hooks/domains/plugins/use-plugin-changelog";
import type { PluginChangelog, PluginRelease } from "@/lib/plugin-changelog";

export function PluginVersions({ plugin }: { plugin: PluginChangelog }) {
  const { t } = useTranslation("system");
  return (
    <p
      className="flex flex-wrap gap-x-3 text-xs text-muted-foreground"
      data-testid="plugin-changelog-versions"
    >
      <span>
        {t("changelogInstalledVersion", { version: plugin.installed.replace(/^v/i, "") })}
      </span>
      {plugin.available && (
        <span>
          {t("changelogAvailableVersion", { version: plugin.available.replace(/^v/i, "") })}
        </span>
      )}
    </p>
  );
}

export function PluginReleaseNotes({
  plugin,
  release,
}: {
  plugin: PluginChangelog;
  release: PluginRelease;
}) {
  const { t } = useTranslation("system");
  const repositoryURL = release.release_url.replace(/\/releases\/tag\/[^/]+$/, "");
  return (
    <article
      className="min-w-0 space-y-3 rounded-lg border p-4"
      data-testid={`plugin-changelog-${plugin.id}-${release.version}`}
    >
      <header className="flex flex-wrap items-baseline justify-between gap-x-4">
        <h3 className="font-medium">
          {plugin.name} · v{release.version}
        </h3>
        <a
          href={release.release_url}
          target="_blank"
          rel="noopener noreferrer"
          className="inline-flex min-h-11 items-center text-sm underline underline-offset-4 md:min-h-7"
        >
          {t("changelogViewOnGitHub")}
        </a>
      </header>
      <PluginVersions plugin={plugin} />
      <ul className="space-y-3">
        {release.entries.map((entry) => (
          <li key={entry.pr} className="space-y-2 break-words">
            <EntryCategory category={entry.category}>
              {entry.summary}{" "}
              <a
                href={`${repositoryURL}/pull/${entry.pr}`}
                target="_blank"
                rel="noopener noreferrer"
                className="inline-flex min-h-11 items-center text-sm underline underline-offset-4 md:min-h-7"
              >
                {t("github:prTaskStatusNumber", { number: entry.pr })}
              </a>
            </EntryCategory>
            {entry.media && (
              <img
                className="max-h-64 max-w-full rounded-md object-contain"
                src={entry.media.url}
                alt={entry.media.alt}
                loading="lazy"
                referrerPolicy="no-referrer"
              />
            )}
          </li>
        ))}
      </ul>
    </article>
  );
}

export function PluginChangelogHighlights() {
  const { t } = useTranslation("system");
  const plugins = usePluginChangelog().filter(
    (plugin) => plugin.releases.length || plugin.available,
  );
  if (!plugins.length) return null;
  return (
    <section className="space-y-3 border-t pt-4">
      <h3 className="font-medium">{t("changelogInstalledPlugins")}</h3>
      {plugins.map((plugin) => {
        const release =
          plugin.releases.find((item) => item.version === plugin.available) ?? plugin.releases[0];
        return (
          <div className="space-y-2" key={plugin.id}>
            {release ? (
              <PluginReleaseNotes plugin={plugin} release={release} />
            ) : (
              <div>
                <h4>{plugin.name}</h4>
                <PluginVersions plugin={plugin} />
              </div>
            )}
            {plugin.available && release?.version !== plugin.available && (
              <p className="text-sm text-muted-foreground">{t("changelogNoUpdateNotes")}</p>
            )}
          </div>
        );
      })}
    </section>
  );
}
