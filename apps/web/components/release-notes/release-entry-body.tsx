"use client";

import { type ReactNode, useState } from "react";
import ReactMarkdown from "react-markdown";
import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import {
  markdownComponents,
  rehypePlugins,
  remarkPlugins,
} from "@/components/shared/markdown-components";
import type { ChangelogEntry } from "@/lib/changelog";
import { getReleaseUrl } from "@/lib/release-notes";
import { EntryCategoryLabel } from "./entry-category";
import { ReleaseHeading } from "./release-heading";

const productName = "Kandev";

function categoryFromLabel(label: ReactNode) {
  if (label === "Breaking change") return "breaking";
  if (label === "Warning") return "warning";
}

function isSeverityHeading(label: ReactNode) {
  return label === "Warnings" || label === "Breaking Changes";
}

export function ReleaseEntryBody({
  entry,
  versionPicker,
}: {
  entry: ChangelogEntry;
  versionPicker?: ReactNode;
}) {
  const { t } = useTranslation("system");
  const [commitVersion, setCommitVersion] = useState<string>();
  const viewCommits = commitVersion === entry.version;
  const commits = entry.commits ?? entry.notes;
  const notes = entry.commits === undefined ? "" : entry.notes;
  const active = viewCommits ? commits : notes;
  return (
    <article className="min-w-0 space-y-3" data-testid={`host-changelog-${entry.version}`}>
      <ReleaseHeading
        title={versionPicker ? productName : `${productName} v${entry.version}`}
        versionPicker={versionPicker}
        date={entry.date}
        releaseUrl={getReleaseUrl(entry.version)}
        actions={
          commits && (
            <Button
              type="button"
              size="sm"
              variant="ghost"
              className="min-h-11 cursor-pointer px-1.5 text-xs md:min-h-7 [@media(pointer:coarse)]:min-h-11"
              aria-pressed={viewCommits}
              onClick={() => setCommitVersion(viewCommits ? undefined : entry.version)}
            >
              {t(viewCommits ? "changelogViewEntries" : "changelogViewCommits")}
            </Button>
          )
        }
      />
      {active ? (
        <div className="markdown-body [&_a]:text-muted-foreground! [&_a:hover]:text-foreground! [&_h4]:text-xs! [&_h4]:font-medium! [&_h4]:text-muted-foreground! [&_ul]:my-2!">
          <ReactMarkdown
            remarkPlugins={remarkPlugins}
            rehypePlugins={rehypePlugins}
            components={{
              ...markdownComponents,
              h3: ({ children }) =>
                !viewCommits && isSeverityHeading(children) ? null : <h4>{children}</h4>,
              strong: ({ children }) => {
                const category = viewCommits ? undefined : categoryFromLabel(children);
                return category ? (
                  <EntryCategoryLabel category={category} />
                ) : (
                  <strong>{children}</strong>
                );
              },
            }}
          >
            {active}
          </ReactMarkdown>
        </div>
      ) : (
        <p className="text-sm text-muted-foreground">{t("changelogEmpty")}</p>
      )}
    </article>
  );
}
