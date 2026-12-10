"use client";

import { EntryCategory } from "./entry-category";
import { ReleaseHeading } from "./release-heading";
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
  nested = false,
}: {
  plugin: PluginChangelog;
  release: PluginRelease;
  nested?: boolean;
}) {
  const { t } = useTranslation("system");
  const repositoryURL = release.release_url.replace(/\/releases\/tag\/[^/]+$/, "");
  return (
    <article
      className="min-w-0 space-y-2"
      data-testid={`plugin-changelog-${plugin.id}-${release.version}`}
    >
      <ReleaseHeading
        title={`${plugin.name} v${release.version}`}
        date={nested ? undefined : release.date}
        releaseUrl={release.release_url}
        nested={nested}
        metadata={
          (nested || release.version === (plugin.available ?? plugin.installed)) && (
            <PluginVersions plugin={plugin} />
          )
        }
      />
      <ul className="space-y-2 text-sm">
        {release.entries.map((entry) => (
          <li key={entry.pr} className="space-y-2 break-words">
            <EntryCategory category={entry.category}>
              {entry.summary}{" "}
              <a
                href={`${repositoryURL}/pull/${entry.pr}`}
                target="_blank"
                rel="noopener noreferrer"
                className="inline-flex min-h-11 cursor-pointer items-center text-xs text-muted-foreground underline-offset-4 hover:text-foreground hover:underline md:min-h-7 [@media(pointer:coarse)]:min-h-11"
              >
                {t("github:prTaskStatusNumber", { number: entry.pr })}
              </a>
            </EntryCategory>
            {entry.media && (
              <img
                className="max-h-64 max-w-full rounded-md object-contain -outline-offset-1 outline outline-black/10 dark:outline-white/10"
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
    <section className="border-t pt-4">
      <h3 className="text-sm font-semibold text-muted-foreground">
        {t("changelogInstalledPlugins")}
      </h3>
      <div className="space-y-4 pt-3">
        {plugins.map((plugin) => {
          const release =
            plugin.releases.find((item) => item.version === plugin.available) ?? plugin.releases[0];
          return (
            <div className="space-y-2" key={plugin.id}>
              {release ? (
                <PluginReleaseNotes plugin={plugin} release={release} nested />
              ) : (
                <div>
                  <h4 className="text-base font-semibold">{plugin.name}</h4>
                  <PluginVersions plugin={plugin} />
                </div>
              )}
              {plugin.available && release?.version !== plugin.available && (
                <p className="text-sm text-muted-foreground">{t("changelogNoUpdateNotes")}</p>
              )}
            </div>
          );
        })}
      </div>
    </section>
  );
}
