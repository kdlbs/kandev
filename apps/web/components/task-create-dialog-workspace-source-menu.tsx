"use client";

import { Button } from "@kandev/ui/button";
import { controlSizingClassName } from "@kandev/ui/control-sizing";
import { useMemo, useRef, useState } from "react";
import { IconCode, IconFolder, IconPlus, IconStack2 } from "@tabler/icons-react";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@kandev/ui/tabs";
import { Popover, PopoverContent, PopoverTrigger } from "@kandev/ui/popover";
import { Tooltip, TooltipContent, TooltipTrigger } from "@kandev/ui/tooltip";
import { useTranslation } from "react-i18next";

import { FolderPicker } from "@/components/folder-picker";
import { cn } from "@/lib/utils";
import { usePopoverFocusReturn } from "@/lib/popover-focus-return";
import {
  RepositoryPicker,
  type LocalRepositoryChoice,
} from "@/components/task-create-dialog-repository-picker";
import { SaveRepositorySetDialog } from "@/components/task-create-dialog-repository-sets-save";
import { applyRepositorySet } from "@/components/task-create-dialog-repository-sets";
import type { TaskRepositorySetsConfig, TaskRepoRow } from "@/components/task-create-dialog-types";
import type { LocalRepository, Repository, RepositorySet } from "@/lib/types/http";
import type {
  RemoteRepository,
  UseRemoteRepositoriesResult,
} from "@/hooks/domains/integrations/use-remote-repositories";
import { useTaskCreateDialogPopoverContainer } from "@/hooks/use-task-create-dialog-popover-container";

type WorkspaceSourceMenuView = "repository" | "folder" | "set";

export type WorkspaceSourceMenuProps = {
  repositories: Repository[];
  discoveredRepositories: LocalRepository[];
  selectedLocalRows?: TaskRepoRow[];
  accessible: UseRemoteRepositoriesResult;
  workspaceId: string | null;
  remoteOriginMode?: boolean;
  selectionsCount?: number;
  repositoryLocked?: boolean;
  folderAvailable: boolean;
  folderDisabledReason?: string;
  repositorySets?: TaskRepositorySetsConfig;
  onSelectLocal: (choice: LocalRepositoryChoice) => void;
  onSelectRemote: (repository: RemoteRepository) => void;
  onPasteRemote: (url: string) => void;
  onSelectFolder: (path: string) => void;
  onCreateRepository?: () => void;
  onOpenRepositoryPicker?: () => void;
  onRefreshRepositories?: () => void;
  repositoriesRefreshing?: boolean;
  repositoryCreationOpen?: boolean;
};

export function DesktopWorkspaceSourceMenu(
  props: WorkspaceSourceMenuProps & { iconOnly?: boolean },
) {
  const { t } = useTranslation();
  const portalContainer = useTaskCreateDialogPopoverContainer();
  const [open, setOpen] = useState(false);
  const triggerRef = useRef<HTMLButtonElement>(null);
  const focusReturn = usePopoverFocusReturn(triggerRef);
  const label = sourceMenuLabel(t, props.selectionsCount ?? 0);
  const changeOpen = (next: boolean) => {
    if (next) {
      focusReturn.reset();
      props.onOpenRepositoryPicker?.();
      props.onRefreshRepositories?.();
    }
    setOpen(next);
  };
  const trigger = props.iconOnly ? (
    <Button
      ref={triggerRef}
      type="button"
      variant="ghost"
      size="icon"
      aria-haspopup="dialog"
      aria-label={label}
      data-testid="add-repository"
      className="phone-action shrink-0 text-muted-foreground hover:text-foreground"
    >
      <IconPlus className="size-4" aria-hidden="true" />
    </Button>
  ) : (
    <button
      ref={triggerRef}
      type="button"
      aria-haspopup="dialog"
      aria-label={label}
      data-testid="add-repository"
      className="inline-flex min-h-11 items-center justify-center gap-1.5 rounded-md px-2 text-xs text-muted-foreground hover:bg-muted hover:text-foreground sm:min-h-7 sm:text-[11px]"
    >
      <IconPlus className="size-3.5" aria-hidden="true" />
      <span>{label}</span>
    </button>
  );
  const popoverTrigger = <PopoverTrigger asChild>{trigger}</PopoverTrigger>;
  const triggerContent = props.iconOnly ? (
    <Tooltip>
      <TooltipTrigger asChild>{popoverTrigger}</TooltipTrigger>
      <TooltipContent side="top">{label}</TooltipContent>
    </Tooltip>
  ) : (
    popoverTrigger
  );
  return (
    <Popover open={open} onOpenChange={changeOpen}>
      {triggerContent}
      <PopoverContent
        align="start"
        collisionBoundary={portalContainer ?? undefined}
        className="w-[506px] max-h-[var(--radix-popover-content-available-height)] overflow-y-auto max-w-[calc(100vw-2rem)] p-0"
        data-testid="workspace-source-menu"
        portalContainer={portalContainer}
        onCloseAutoFocus={focusReturn.onCloseAutoFocus}
        onInteractOutside={focusReturn.onInteractOutside}
        onEscapeKeyDown={(event) => {
          if (props.repositoryCreationOpen) event.preventDefault();
        }}
        onPointerDownOutside={
          props.repositoryCreationOpen ? (event) => event.preventDefault() : undefined
        }
      >
        {open && <WorkspaceSourceMenuContent {...props} onClose={() => setOpen(false)} />}
      </PopoverContent>
    </Popover>
  );
}

export function WorkspaceSourceMenuContent(
  props: WorkspaceSourceMenuProps & { onClose: () => void; fillHeight?: boolean },
) {
  const { t } = useTranslation();
  const fillHeight = props.fillHeight === true;
  const tabs = [
    { value: "repository", label: t("workspaces:repositories"), Icon: IconCode },
    { value: "folder", label: t("common:folders"), Icon: IconFolder },
    { value: "set", label: t("task:repositorySetsTrigger"), Icon: IconStack2 },
  ] as const;
  const reason = props.folderAvailable
    ? undefined
    : (props.folderDisabledReason ?? t("task:addFolderExecutorUnknown"));
  return (
    <Tabs
      defaultValue="repository"
      className={cn("min-h-0 min-w-0 gap-0", fillHeight && "flex-1")}
      activationMode="manual"
    >
      <TabsList
        aria-label={t("task:addToWorkspace")}
        data-testid="workspace-source-menu-options"
        className={cn(
          "w-full shrink-0 group-data-horizontal/tabs:h-auto",
          fillHeight ? "rounded-lg bg-muted/80 p-1" : "rounded-none border-b bg-transparent p-1.5",
        )}
      >
        {tabs.map(({ value, label, Icon }) => (
          <TabsTrigger
            key={value}
            value={value}
            disabled={value === "folder" && !props.folderAvailable}
            className={cn(
              "min-w-0 cursor-pointer",
              fillHeight
                ? "min-h-11 data-[state=active]:bg-background data-[state=active]:shadow-sm dark:data-[state=active]:bg-foreground/10"
                : "min-h-7 [@media(pointer:coarse)]:!min-h-11 data-[state=active]:bg-muted",
            )}
            data-testid={`workspace-source-menu-${value}`}
          >
            <Icon className="hidden size-4 sm:block" aria-hidden="true" />
            <span className="truncate">{label}</span>
          </TabsTrigger>
        ))}
      </TabsList>
      {reason && <p className="px-3 pt-2 text-xs text-muted-foreground">{reason}</p>}
      {tabs.map(({ value }) => (
        <TabsContent
          key={value}
          value={value}
          className={cn(
            "min-w-0",
            (fillHeight || value === "repository") && "flex min-h-0 flex-col",
          )}
          data-testid={`workspace-source-view-${value}`}
        >
          <SourceViewBody {...props} view={value} />
        </TabsContent>
      ))}
    </Tabs>
  );
}

function SourceViewBody({
  view,
  onClose,
  ...props
}: Omit<WorkspaceSourceMenuProps, "selectionsCount" | "repositoryLocked"> & {
  view: WorkspaceSourceMenuView;
  onClose: () => void;
  repositoryLocked?: boolean;
  fillHeight?: boolean;
}) {
  const { t } = useTranslation();
  if (view === "repository") {
    return (
      <RepositoryPicker
        repositories={props.repositories}
        discoveredRepositories={props.discoveredRepositories}
        selectedLocalRows={props.selectedLocalRows}
        accessible={props.accessible}
        workspaceId={props.workspaceId}
        remoteOriginMode={props.remoteOriginMode}
        fillHeight={props.fillHeight}
        combinedSources
        onSelectLocal={(choice) => {
          props.onSelectLocal(choice);
          onClose();
        }}
        onSelectRemote={(repository) => {
          props.onSelectRemote(repository);
          onClose();
        }}
        onPasteRemote={(url) => {
          props.onPasteRemote(url);
          onClose();
        }}
        onRefresh={() => refreshRepositories(props)}
        refreshing={props.repositoriesRefreshing}
        onCreateRepository={
          props.onCreateRepository
            ? () => {
                props.onCreateRepository?.();
                onClose();
              }
            : undefined
        }
      />
    );
  }
  if (view === "folder") {
    return (
      <FolderPicker
        value=""
        autoOpen
        fillHeight={props.fillHeight}
        allowScratch={false}
        placeholder={t("task:folderPathPlaceholder")}
        onChange={(path) => {
          if (path) props.onSelectFolder(path);
          onClose();
        }}
      />
    );
  }
  if (!props.repositorySets) return <EmptySourceView />;
  return (
    <RepositorySetPickerView
      config={props.repositorySets}
      onApply={onClose}
      fillHeight={props.fillHeight}
    />
  );
}

function EmptySourceView() {
  const { t } = useTranslation();
  return <p className="p-4 text-sm text-muted-foreground">{t("task:repositorySetsUnavailable")}</p>;
}

export function RepositorySetPickerView({
  config,
  onApply,
  fillHeight,
}: {
  fillHeight?: boolean;
  config: TaskRepositorySetsConfig;
  onApply: () => void;
}) {
  const { t } = useTranslation();
  const [query, setQuery] = useState("");
  const matches = config.sets.filter((set) =>
    set.name.toLowerCase().includes(query.trim().toLowerCase()),
  );
  return (
    <div
      className={cn(
        "flex min-h-0 flex-col p-1",
        fillHeight ? "flex-1" : "max-h-[min(360px,calc(100vh-16rem))] overflow-y-auto",
      )}
      data-testid="workspace-source-set-picker"
    >
      {config.sets.length > 0 && (
        <input
          autoFocus
          type="search"
          value={query}
          onChange={(event) => setQuery(event.target.value)}
          aria-label={t("task:searchRepositorySets")}
          placeholder={t("task:searchRepositorySets")}
          className={controlSizingClassName(
            "standard",
            "m-1 shrink-0 rounded-md border border-border/60 bg-muted/30 px-2 text-xs",
          )}
        />
      )}
      <div
        className={
          fillHeight
            ? "flex min-h-0 flex-1 flex-col overflow-y-auto overscroll-contain"
            : "contents"
        }
      >
        {matches.length === 0 ? (
          <p className="p-3 text-xs text-muted-foreground">
            {config.sets.length ? t("task:noResultsFound") : t("task:repositorySetsEmpty")}
          </p>
        ) : (
          matches.map((set) => (
            <RepositorySetOption key={set.id} set={set} config={config} onApply={onApply} />
          ))
        )}
      </div>
      {config.save ? (
        <button
          type="button"
          className="mt-1 min-h-11 rounded-md border-t border-border px-3 py-2 text-left text-xs font-medium hover:bg-muted sm:min-h-7 sm:px-2 sm:py-1 [@media(pointer:coarse)]:!min-h-11"
          data-testid="repository-set-save-action"
          onClick={() => config.save?.setOpen(true)}
        >
          {t("task:repositorySetsSaveAction")}
        </button>
      ) : null}
      {config.save ? <RepositorySetSaveDialog config={config.save} /> : null}
    </div>
  );
}

function RepositorySetOption({
  set,
  config,
  onApply,
}: {
  set: RepositorySet;
  config: TaskRepositorySetsConfig;
  onApply: () => void;
}) {
  const { t } = useTranslation();
  const outcome = useMemo(
    () =>
      applyRepositorySet({
        rows: config.rows ?? config.save?.rows ?? [],
        set,
        repositories: config.repositories ?? config.save?.repositories ?? [],
      }),
    [config.repositories, config.rows, config.save?.repositories, config.save?.rows, set],
  );
  return (
    <button
      type="button"
      className="flex min-h-11 flex-col items-start rounded-md px-3 py-2 text-left text-xs hover:bg-muted sm:min-h-7 sm:px-2 sm:py-1 [@media(pointer:coarse)]:!min-h-11"
      data-testid="repository-set-option"
      data-repository-set-id={set.id}
      onClick={() => {
        config.onApply(set);
        onApply();
      }}
    >
      <span className="text-xs font-medium">{set.name}</span>
      <span className="text-xs text-muted-foreground">
        {t("task:repositorySetsMemberCount", { count: set.repositories.length })}
        {outcome.missingCount > 0
          ? ` ${t("task:repositorySetsMissingMembers", { count: outcome.missingCount })}`
          : ""}
      </span>
    </button>
  );
}

function RepositorySetSaveDialog({
  config,
}: {
  config: NonNullable<TaskRepositorySetsConfig["save"]>;
}) {
  return (
    <SaveRepositorySetDialog
      open={config.open}
      onOpenChange={config.setOpen}
      workspaceId={config.workspaceId}
      rows={config.rows}
      selections={config.selections}
      repositories={config.repositories}
      isLocalExecutor={config.isLocalExecutor}
      freshBranchEnabled={config.freshBranchEnabled}
    />
  );
}

export function sourceMenuLabel(
  t: (key: string, options?: { count: number }) => string,
  count: number,
) {
  return count === 0 ? t("task:addRepositoryFolder") : t("task:add");
}

function refreshRepositories({ accessible, onRefreshRepositories }: WorkspaceSourceMenuProps) {
  accessible.refresh?.();
  onRefreshRepositories?.();
}
