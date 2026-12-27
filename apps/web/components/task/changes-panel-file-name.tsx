"use client";

import type { TFunction } from "i18next";
import { useTranslation } from "react-i18next";
import { IconGitFork } from "@tabler/icons-react";
import { Tooltip, TooltipContent, TooltipTrigger } from "@kandev/ui/tooltip";
import { cn } from "@/lib/utils";
import type { ChangedFile } from "./changes-panel-helpers";

export function isEmbeddedRepositoryFile(
  file: Pick<ChangedFile, "path" | "status" | "staged">,
): boolean {
  return !file.staged && file.status === "untracked" && file.path.endsWith("/");
}

export function embeddedRepositoryHelp(t: TFunction, repositoryName?: string): string {
  if (repositoryName) {
    return t("task:embeddedRepositoryHelpNamed", { repository: repositoryName });
  }
  return t("task:embeddedRepositoryHelp");
}

export function EmbeddedRepositoryIndicator({
  label,
  className,
}: {
  label: string;
  className?: string;
}) {
  return (
    <span
      role="img"
      aria-label={label}
      data-testid="embedded-repository-indicator"
      className={cn("inline-flex shrink-0 items-center text-muted-foreground", className)}
    >
      <IconGitFork aria-hidden="true" className="size-3" />
    </span>
  );
}

export function FileIdentityButton({
  file,
  folder,
  name,
  showFolder,
  readOnly,
}: {
  file: ChangedFile;
  folder: string;
  name: string;
  showFolder: boolean;
  readOnly?: boolean;
}) {
  const { t } = useTranslation();
  const embeddedRepository = !readOnly && isEmbeddedRepositoryFile(file);
  const identity = (
    <button type="button" className="min-w-0 text-left cursor-pointer" title={file.path}>
      <p className="flex text-foreground text-xs min-w-0">
        {embeddedRepository && (
          <EmbeddedRepositoryIndicator
            label={t("task:embeddedRepository")}
            className="mr-1 self-center"
          />
        )}
        {showFolder && <ChangesPanelFileFolder folder={folder} trailingSlash />}
        <ChangesPanelFileName name={name} />
      </p>
    </button>
  );
  if (!embeddedRepository) return identity;
  return (
    <Tooltip>
      <TooltipTrigger asChild>{identity}</TooltipTrigger>
      <TooltipContent data-testid="embedded-repository-help">
        <span className="block font-medium">{t("task:embeddedRepository")}</span>
        <span className="block whitespace-normal">
          {embeddedRepositoryHelp(t, file.repositoryName)}
        </span>
      </TooltipContent>
    </Tooltip>
  );
}

export function ChangesPanelFileName({
  name,
  touchMode = false,
}: {
  name: string;
  touchMode?: boolean;
}) {
  return (
    <span
      data-testid="changes-file-name"
      className={
        touchMode
          ? "min-w-0 max-w-full whitespace-normal [overflow-wrap:anywhere] text-xs font-medium leading-4"
          : "font-medium text-foreground truncate min-w-0"
      }
    >
      {name}
    </span>
  );
}

export function ChangesPanelFileFolder({
  folder,
  touchMode = false,
  trailingSlash = false,
}: {
  folder: string;
  touchMode?: boolean;
  trailingSlash?: boolean;
}) {
  return (
    <span
      className={
        touchMode
          ? "min-w-0 [overflow-wrap:anywhere]"
          : "text-foreground/60 truncate min-w-0 [flex-shrink:9999]"
      }
    >
      {folder}
      {trailingSlash ? "/" : ""}
    </span>
  );
}
