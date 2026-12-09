"use client";

import { useCallback, useMemo } from "react";
import { useTranslation } from "react-i18next";
import { usePathname, useRouter, useSearchParams } from "@/lib/routing/client-router";
import { ReleaseEntryBody } from "@/components/release-notes/release-entry-body";
import { Card, CardContent, CardHeader, CardTitle } from "@kandev/ui/card";
import { Badge } from "@kandev/ui/badge";
import {
  Pagination,
  PaginationContent,
  PaginationItem,
  PaginationLink,
  PaginationNext,
  PaginationPrevious,
  PaginationEllipsis,
} from "@kandev/ui/pagination";
import { controlSizingClassName } from "@kandev/ui/control-sizing";
import type { PluginChangelog } from "@/lib/plugin-changelog";
import { usePluginChangelog } from "@/hooks/domains/plugins/use-plugin-changelog";
import {
  PluginReleaseNotes,
  PluginVersions,
} from "@/components/release-notes/plugin-release-notes";
import { IconExternalLink } from "@tabler/icons-react";
import { getChangelog, type ChangelogEntry } from "@/lib/changelog";
import { getReleaseUrl } from "@/lib/release-notes";

const PAGE_SIZE = 10;
const PAGE_PARAM = "page";

function parsePageParam(raw: string | null, totalPages: number): number {
  if (!raw) return 1;
  const parsed = Number.parseInt(raw, 10);
  if (Number.isNaN(parsed) || parsed < 1) return 1;
  if (parsed > totalPages) return totalPages;
  return parsed;
}

function ChangelogEntryCard({ entry }: { entry: ChangelogEntry }) {
  const { t } = useTranslation();
  const releaseUrl = getReleaseUrl(entry.version);

  return (
    <Card>
      <CardHeader>
        <div className="flex items-center justify-between">
          {/* Version, date and the release notes body are all release data. */}
          <CardTitle className="text-base flex items-center gap-2">
            <span>Kandev</span>
            <Badge variant="secondary">v{entry.version}</Badge>
            {entry.date && (
              <span className="text-sm font-normal text-muted-foreground">{entry.date}</span>
            )}
          </CardTitle>
          <a
            href={releaseUrl}
            target="_blank"
            rel="noopener noreferrer"
            className="inline-flex items-center gap-1 text-xs text-muted-foreground hover:text-foreground transition-colors cursor-pointer"
          >
            {t("system:changelogViewOnGitHub")}
            <IconExternalLink className="h-3 w-3" />
          </a>
        </div>
      </CardHeader>
      <CardContent>
        <ReleaseEntryBody entry={entry} hideVersion />
      </CardContent>
    </Card>
  );
}

function buildPageNumbers(currentPage: number, totalPages: number): (number | "ellipsis")[] {
  if (totalPages <= 5) return Array.from({ length: totalPages }, (_, i) => i + 1);

  const pages: (number | "ellipsis")[] = [1];
  if (currentPage > 3) pages.push("ellipsis");

  const start = Math.max(2, currentPage - 1);
  const end = Math.min(totalPages - 1, currentPage + 1);
  for (let i = start; i <= end; i++) pages.push(i);

  if (currentPage < totalPages - 2) pages.push("ellipsis");
  pages.push(totalPages);

  return pages;
}

function ChangelogPagination({
  currentPage,
  totalPages,
  pageHref,
}: {
  currentPage: number;
  totalPages: number;
  pageHref: (page: number) => string;
}) {
  if (totalPages <= 1) return null;
  const pageNumbers = buildPageNumbers(currentPage, totalPages);
  return (
    <Pagination data-testid="changelog-pagination">
      <PaginationContent>
        <PaginationItem>
          <PaginationPrevious
            href={currentPage > 1 ? pageHref(currentPage - 1) : undefined}
            aria-disabled={currentPage === 1 || undefined}
            className={currentPage === 1 ? "pointer-events-none opacity-50" : "cursor-pointer"}
          />
        </PaginationItem>
        {pageNumbers.map((page, i) =>
          page === "ellipsis" ? (
            <PaginationItem key={`ellipsis-${i}`}>
              <PaginationEllipsis />
            </PaginationItem>
          ) : (
            <PaginationItem key={page}>
              <PaginationLink
                isActive={currentPage === page}
                href={pageHref(page)}
                className="cursor-pointer"
                data-testid={`changelog-page-${page}`}
              >
                {page}
              </PaginationLink>
            </PaginationItem>
          ),
        )}
        <PaginationItem>
          <PaginationNext
            href={currentPage < totalPages ? pageHref(currentPage + 1) : undefined}
            aria-disabled={currentPage === totalPages || undefined}
            className={
              currentPage === totalPages ? "pointer-events-none opacity-50" : "cursor-pointer"
            }
          />
        </PaginationItem>
      </PaginationContent>
    </Pagination>
  );
}

function ProductFilter({
  selected,
  plugins,
  onChange,
}: {
  selected: string;
  plugins: PluginChangelog[];
  onChange: (product: string) => void;
}) {
  const { t } = useTranslation();
  return (
    <label className="block space-y-1">
      <span className="text-sm font-medium">{t("system:changelogProduct")}</span>
      <select
        className={controlSizingClassName(
          "standard",
          "block w-full rounded-md border bg-background px-2 text-sm sm:w-64",
        )}
        value={selected}
        onChange={(event) => onChange(event.target.value)}
      >
        <option value="">{t("system:changelogAllProducts")}</option>
        <option value="@host">Kandev</option>
        {plugins.map((plugin) => (
          <option key={plugin.id} value={plugin.id}>
            {plugin.name}
          </option>
        ))}
      </select>
    </label>
  );
}

export function ChangelogList() {
  const { t } = useTranslation();
  const plugins = usePluginChangelog();
  const router = useRouter();
  const pathname = usePathname();
  const searchParams = useSearchParams();
  const filter = searchParams.get("product") ?? "";
  const filteredPlugin = plugins.find((plugin) => plugin.id === filter);
  const changelog = useMemo(() => {
    const host =
      !filter || filter === "@host"
        ? getChangelog().map((entry) => ({
            kind: "host" as const,
            date: entry.date,
            entry,
          }))
        : [];
    const others = plugins
      .filter((plugin) => !filter || plugin.id === filter)
      .flatMap((plugin) =>
        plugin.releases.map((release) => ({
          kind: "plugin" as const,
          date: release.date,
          plugin,
          release,
        })),
      );
    return [...host, ...others].sort((a, b) => b.date.localeCompare(a.date));
  }, [filter, plugins]);

  const totalPages = Math.max(1, Math.ceil(changelog.length / PAGE_SIZE));
  const currentPage = parsePageParam(searchParams.get(PAGE_PARAM), totalPages);

  const pageHref = useCallback(
    (next: number) => {
      const clamped = Math.min(Math.max(1, next), totalPages);
      const params = new URLSearchParams(searchParams.toString());
      if (clamped === 1) {
        params.delete(PAGE_PARAM);
      } else {
        params.set(PAGE_PARAM, String(clamped));
      }
      const qs = params.toString();
      return qs ? `${pathname}?${qs}` : pathname;
    },
    [pathname, searchParams, totalPages],
  );

  const pageEntries = useMemo(() => {
    const start = (currentPage - 1) * PAGE_SIZE;
    return changelog.slice(start, start + PAGE_SIZE);
  }, [changelog, currentPage]);

  return (
    <div className="space-y-4">
      <ProductFilter
        selected={filter}
        plugins={plugins}
        onChange={(product) => {
          const params = new URLSearchParams(searchParams.toString());
          params.delete(PAGE_PARAM);
          if (product) params.set("product", product);
          else params.delete("product");
          router.replace(params.size ? `${pathname}?${params}` : pathname, { scroll: false });
        }}
      />
      {(filteredPlugin ? [filteredPlugin] : plugins.filter((plugin) => !filter && plugin.available))
        .filter(
          (plugin) =>
            !plugin.releases.some(
              (release) => release.version === (plugin.available ?? plugin.installed),
            ),
        )
        .map((plugin) => (
          <section className="rounded-lg border p-4" key={plugin.id}>
            <h3>{plugin.name}</h3>
            <PluginVersions plugin={plugin} />
            {plugin.available && (
              <p className="text-sm text-muted-foreground">{t("system:changelogNoUpdateNotes")}</p>
            )}
          </section>
        ))}
      {changelog.length === 0 && (
        <p className="text-sm text-muted-foreground">{t("system:changelogEmpty")}</p>
      )}
      {pageEntries.map((item) =>
        item.kind === "host" ? (
          <ChangelogEntryCard key={item.entry.version} entry={item.entry} />
        ) : (
          <PluginReleaseNotes
            key={`${item.plugin.id}/${item.release.version}`}
            plugin={item.plugin}
            release={item.release}
          />
        ),
      )}
      <ChangelogPagination totalPages={totalPages} currentPage={currentPage} pageHref={pageHref} />
    </div>
  );
}
