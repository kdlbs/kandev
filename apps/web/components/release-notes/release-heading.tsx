"use client";

import type { ReactNode } from "react";
import { IconExternalLink } from "@tabler/icons-react";
import { useTranslation } from "react-i18next";

export function ReleaseHeading({
  title,
  date,
  releaseUrl,
  actions,
  nested = false,
  versionPicker,
  metadata,
}: {
  title: string;
  date?: string;
  releaseUrl: string;
  actions?: ReactNode;
  nested?: boolean;
  versionPicker?: ReactNode;
  metadata?: ReactNode;
}) {
  const { t } = useTranslation("system");
  const Heading = nested ? "h4" : "h3";
  return (
    <header className="flex flex-wrap items-baseline justify-between gap-x-4">
      <div className="min-w-0">
        <div className="flex flex-wrap items-baseline gap-x-2">
          <Heading className="text-base leading-snug font-semibold break-words">{title}</Heading>
          {versionPicker}
        </div>
        {(date || metadata) && (
          <div className="flex flex-wrap items-baseline gap-x-3 text-xs text-muted-foreground">
            {date && <time dateTime={date}>{date}</time>}
            {metadata}
          </div>
        )}
      </div>
      <div className="flex flex-wrap items-center gap-x-3">
        {actions}
        <a
          href={releaseUrl}
          target="_blank"
          rel="noopener noreferrer"
          className="inline-flex min-h-11 cursor-pointer items-center gap-1 text-xs text-muted-foreground underline-offset-4 hover:text-foreground hover:underline md:min-h-7 [@media(pointer:coarse)]:min-h-11"
        >
          {t("changelogViewOnGitHub")}
          <IconExternalLink className="size-3" aria-hidden="true" />
        </a>
      </div>
    </header>
  );
}
