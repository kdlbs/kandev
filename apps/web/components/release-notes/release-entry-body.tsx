"use client";

import { useState } from "react";
import ReactMarkdown from "react-markdown";
import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import {
  markdownComponents,
  rehypePlugins,
  remarkPlugins,
} from "@/components/shared/markdown-components";
import type { ChangelogEntry } from "@/lib/changelog";

export function ReleaseEntryBody({
  entry,
  hideVersion = false,
}: {
  entry: ChangelogEntry;
  hideVersion?: boolean;
}) {
  const { t } = useTranslation("system");
  const [viewCommits, setViewCommits] = useState(false);
  const commits = entry.commits ?? entry.notes;
  const notes = entry.commits === undefined ? "" : entry.notes;
  const active = viewCommits ? commits : notes;
  return (
    <section className="space-y-2" data-testid={`host-changelog-${entry.version}`}>
      <header className="flex flex-wrap items-center justify-between gap-2">
        {!hideVersion && (
          <h3 className="text-sm font-medium">
            {t("changelogHostRelease")} · v{entry.version}
          </h3>
        )}
        {commits && (
          <Button
            type="button"
            variant="outline"
            aria-pressed={viewCommits}
            onClick={() => setViewCommits((value) => !value)}
          >
            {t(viewCommits ? "changelogViewEntries" : "changelogViewCommits")}
          </Button>
        )}
      </header>
      {active ? (
        <div className="markdown-body text-sm [&_li:has(>strong:first-child)]:rounded-md [&_li:has(>strong:first-child)]:border-l-2 [&_li:has(>strong:first-child)]:px-2">
          <ReactMarkdown
            remarkPlugins={remarkPlugins}
            rehypePlugins={rehypePlugins}
            components={{
              ...markdownComponents,
              strong: ({ children }) =>
                children === "Breaking change" ? (
                  <strong className="rounded border-2 border-destructive bg-destructive/10 px-1 text-base">
                    {children}
                  </strong>
                ) : (
                  <strong>{children}</strong>
                ),
            }}
          >
            {active}
          </ReactMarkdown>
        </div>
      ) : (
        <p className="text-sm text-muted-foreground">{t("changelogEmpty")}</p>
      )}
    </section>
  );
}
