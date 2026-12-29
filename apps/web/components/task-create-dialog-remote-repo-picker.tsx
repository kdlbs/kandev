"use client";

import { useTaskRepositoryOrder } from "./task-repository-order-context";
import { useMemo, useRef, useState } from "react";
import { IconLink } from "@tabler/icons-react";
import { cn } from "@/lib/utils";
import { Popover, PopoverContent, PopoverTrigger } from "@kandev/ui/popover";
import { MobilePickerSheet } from "@/components/task/mobile/mobile-picker-sheet";
import { useTouchDrawer } from "@/hooks/use-compact-task-chrome";
import type {
  RemoteRepository,
  UseRemoteRepositoriesResult,
} from "@/hooks/domains/integrations/use-remote-repositories";
import { parseGitHubRepoUrl } from "@/lib/github/parse-url";
import { parseGitHubAnyUrl } from "@/hooks/domains/github/use-pr-info-by-url";
import type { TaskRemoteRepoRow } from "@/components/task-create-dialog-types";
import { useTaskCreateDialogPopoverContainer } from "@/hooks/use-task-create-dialog-popover-container";
import { RemoteRepositoryProviderIcon } from "@/components/task-create-dialog-remote-repo-provider-tabs";
import {
  RemoteRepositoryPickerPanel,
  type RemoteRepositoryTextSubmitResult,
} from "@/components/remote-repository-picker";
import { remoteRepositoryMatchesSelection } from "./task-create-dialog-remote-repo-identity";
import {
  looksLikeURL,
  looksLikeSupportedRemoteURL,
} from "@/components/workspace-source-picker/remote-url";
import { Trans, useTranslation } from "react-i18next";
import { t } from "@/lib/i18n";
import { matchGitLabProjectURL } from "@/lib/utils/gitlab-repo-url";
import { hasRegisteredRepositoryProviderCandidate } from "@/lib/plugins/repository-provider-url-resolution";
import type {
  RemoteRepositoryURLMetadata,
  RemoteRepoChipProps,
} from "./task-create-dialog-remote-repo-chip";

const TRUNCATE_THRESHOLD = 30;

// --- Repo pill ---------------------------------------------------------------

export function RemoteRepoPill({
  row,
  accessibleRepos,
  selectedRepositoryIdentities,
  onURLChange,
  disabled,
}: {
  row: TaskRemoteRepoRow;
  accessibleRepos: UseRemoteRepositoriesResult;
  selectedRepositoryIdentities: string[];
  onURLChange: RemoteRepoChipProps["onURLChange"];
  disabled?: boolean;
}) {
  const [open, setOpen] = useState(false);
  const triggerRef = useRef<HTMLButtonElement>(null);
  const usesTouchDrawer = useTouchDrawer();
  const portalContainer = useTaskCreateDialogPopoverContainer();
  const { t } = useTranslation();
  const triggerLabel = useMemo(() => computeTriggerLabel(row), [row]);
  const hasValue = !!row.url;
  const triggerButton = (
    <button
      ref={triggerRef}
      type="button"
      disabled={disabled}
      onClick={usesTouchDrawer ? () => setOpen(true) : undefined}
      name={`taskRepository-${row.key}`}
      data-testid="remote-repo-chip-trigger"
      className={cn(
        "h-7 inline-flex items-center gap-1.5 rounded-md px-2.5 text-xs bg-transparent",
        usesTouchDrawer && "min-h-11",
        "hover:bg-muted/60 cursor-pointer",
        disabled && "cursor-not-allowed",
        !hasValue && "text-muted-foreground",
      )}
    >
      <RepoTriggerIcon row={row} />
      <span className="truncate max-w-[240px]">{triggerLabel}</span>
    </button>
  );
  const pickerContent = (
    <RemoteRepoPickerContent
      accessible={accessibleRepos}
      selectedRepositoryIdentities={selectedRepositoryIdentities}
      onPick={(repo) => {
        onURLChange(repo.url, "picker", {
          provider: repo.provider,
          fullName: repo.fullName,
          defaultBranch: repo.defaultBranch,
          ...(repo.provider === "github" ? {} : { remoteUrl: repo.url }),
          ...(repo.providerHost ? { providerHost: repo.providerHost } : {}),
          ...(repo.providerScope ? { providerScope: repo.providerScope } : {}),
          providerRepoId: repo.id,
          providerOwner: repo.owner,
          providerName: repo.name,
        });
        setOpen(false);
      }}
      onPaste={(value) => {
        const metadata = gitLabPasteMetadata(value, accessibleRepos);
        if (metadata) onURLChange(value, "paste", metadata);
        else onURLChange(value, "paste");
        setOpen(false);
      }}
    />
  );
  if (usesTouchDrawer) {
    return (
      <>
        {triggerButton}
        <MobilePickerSheet
          open={open}
          onOpenChange={setOpen}
          title={t("common:repository")}
          contentTestId="remote-repo-popover-content"
          onCloseAutoFocus={(event) => {
            event.preventDefault();
            triggerRef.current?.focus();
          }}
        >
          {pickerContent}
        </MobilePickerSheet>
      </>
    );
  }
  return (
    <Popover open={open} onOpenChange={setOpen}>
      <PopoverTrigger asChild>{triggerButton}</PopoverTrigger>
      <PopoverContent
        data-testid="remote-repo-popover-content"
        className="w-[380px] max-w-[calc(100vw-2rem)] max-h-[min(420px,calc(100vh-12rem),var(--radix-popover-content-available-height))] overflow-hidden p-0"
        align="start"
        portalContainer={portalContainer}
      >
        {pickerContent}
      </PopoverContent>
    </Popover>
  );
}

function RepoTriggerIcon({ row }: { row: TaskRemoteRepoRow }) {
  if (row.source === "picker") {
    // A GitHub URL alone identifies the icon, but does not require a provider connection.
    const provider = row.provider || (parseGitHubRepoUrl(row.url, row.providerHost) && "github");
    if (provider) return <RemoteRepositoryProviderIcon provider={provider} />;
  }
  return <IconLink className="h-3 w-3 shrink-0 text-muted-foreground" />;
}

export function computeTriggerLabel(row: TaskRemoteRepoRow): string {
  if (!row.url) return t("task:pickOrPasteARepo");
  if (row.source === "picker" && row.fullName) return row.fullName;
  return truncateMiddle(stripScheme(row.url), TRUNCATE_THRESHOLD);
}

function stripScheme(url: string): string {
  return url.replace(/^https?:\/\//, "").replace(/^www\./, "");
}

function truncateMiddle(value: string, max: number): string {
  if (value.length <= max) return value;
  const keep = Math.max(1, Math.floor((max - 1) / 2));
  return `${value.slice(0, keep)}…${value.slice(value.length - keep)}`;
}

// --- Popover content ---------------------------------------------------------

function StagedRemoteUrlHint() {
  return (
    <div className="shrink-0 px-2 pt-1 text-xs text-muted-foreground">
      <Trans i18nKey="task:remoteUrlPressEnter">
        <span className="font-medium text-foreground">Remote URL</span> - press Enter to submit it.
      </Trans>
    </div>
  );
}

export function RemoteRepoPickerContent({
  accessible,
  selectedRepositoryIdentities,
  onPick,
  onPaste,
}: {
  accessible: UseRemoteRepositoriesResult;
  selectedRepositoryIdentities: string[];
  onPick: (repo: RemoteRepository) => void;
  onPaste: (value: string) => void;
}) {
  const { t } = useTranslation();
  const { order, refresh, sortMenu } = useTaskRepositoryOrder();
  const matchesURL = accessible.matchesURL ?? looksLikeSupportedRemoteURL;
  const isSubmittable = (value: string) => {
    const url = value.trim();
    return (
      Boolean(parseGitHubAnyUrl(url, accessible.githubHost)) ||
      matchesURL(url) ||
      Boolean(matchGitLabProjectURL(url, accessible.gitlabHost))
    );
  };
  return (
    <RemoteRepositoryPickerPanel
      repositoryOrder={order}
      searchAction={sortMenu}
      accessible={
        order
          ? {
              ...accessible,
              refresh: () => {
                refresh();
                accessible.refresh?.();
              },
            }
          : accessible
      }
      onPick={onPick}
      isRepoSelected={(repo) =>
        selectedRepositoryIdentities.some((identity) =>
          remoteRepositoryMatchesSelection(repo, identity),
        )
      }
      isTextSubmittable={isSubmittable}
      onSubmitText={(value): RemoteRepositoryTextSubmitResult => {
        const trimmed = value.trim();
        if (isSubmittable(trimmed)) {
          onPaste(trimmed);
          return { status: "accepted" };
        }
        if (looksLikeURL(trimmed)) {
          return { status: "rejected", message: t("task:enterRepositoryUrl") };
        }
        return { status: "ignored" };
      }}
      stagedHint={<StagedRemoteUrlHint />}
      placeholder={t("task:searchRepositoriesOrPasteARemote")}
      hideSubmitErrorWhenUnavailable
    />
  );
}

/**
 * A configured self-managed GitLab project needs a provider hint because the
 * locator host is not one of the public built-in hosts. GitHub and registered
 * plugin candidates keep their existing inspection routes.
 */
export function gitLabPasteMetadata(
  value: string,
  accessible: Pick<UseRemoteRepositoriesResult, "githubHost" | "gitlabHost">,
): RemoteRepositoryURLMetadata | undefined {
  if (parseGitHubAnyUrl(value, accessible.githubHost)) return undefined;
  if (hasRegisteredRepositoryProviderCandidate(value)) return undefined;
  return configuredGitLabRepositoryMetadata(value, accessible.gitlabHost);
}

/**
 * Builds the provider hint for a locator on the configured self-managed GitLab
 * origin. Callers that have already ruled out a plugin match use this after
 * inspection settles; the paste handler additionally keeps GitHub and plugin
 * candidates on their existing routes.
 */
export function configuredGitLabRepositoryMetadata(
  value: string,
  gitlabHost: string | undefined,
): RemoteRepositoryURLMetadata | undefined {
  const match = matchGitLabProjectURL(value, gitlabHost);
  if (!match) return undefined;
  const separator = match.projectPath.lastIndexOf("/");
  if (separator <= 0) return undefined;
  return {
    provider: "gitlab",
    fullName: match.projectPath,
    defaultBranch: "",
    providerHost: match.origin,
    providerOwner: match.projectPath.slice(0, separator),
    providerName: match.projectPath.slice(separator + 1),
  };
}
