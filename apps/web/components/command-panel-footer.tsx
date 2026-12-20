"use client";

import { useEffect, useRef, type Dispatch, type SetStateAction } from "react";
import { useTranslation } from "react-i18next";
import type { TFunction } from "i18next";
import { Command, CommandEmpty, CommandInput, CommandList } from "@kandev/ui/command";
import { Popover, PopoverAnchor } from "@kandev/ui/popover";
import { usePaletteTaskActions } from "@/hooks/use-palette-task-actions";
import { PaletteTaskHost } from "./palette-task-host";
import { PaletteTaskContext } from "./command-panel-results";
import { CommandPanelDialog } from "./command-panel-dialog";
import { Kbd, KbdGroup } from "@kandev/ui/kbd";
import type { CommandPanelMode, CommandItem as CommandItemType } from "@/lib/commands/types";
import { ConversationSearchStatus } from "./command-panel-conversation";
import type {
  ConversationSearchState,
  ConversationTask as Task,
} from "@/lib/types/conversation-search";
import type { CommandPanelLiveTask } from "@/lib/commands/task-result-activity";
import type { FileSearchResult } from "@/lib/types/backend";
import { WorkspaceContentSearch } from "@/components/workspace-content-search";
import {
  CommandPanelScopeSwitcher,
  getAdjacentCommandPanelScope,
  isCommandPanelScopeMode,
  type CommandPanelScopeMode,
} from "@/components/command-panel-scope-switcher";
import type { WorkspaceContentSearchError } from "@/hooks/domains/session/use-workspace-content-search";
import type { WorkspaceContentSearchResult } from "@/lib/types/backend";
import {
  CommandPanelConfirmation,
  dismissCommandConfirmation,
  getCommandConfirmationState,
} from "@/components/command-panel-confirmation";
import {
  CommandsListContent,
  FileSearchContent,
  MODE_COMMANDS,
  MODE_COMMAND_CHILDREN,
  MODE_SEARCH_CONTENT,
  MODE_SEARCH_FILES,
  MODE_SEARCH_TASKS,
  TaskSearchContent,
  type StepMap,
} from "@/components/command-panel-results";

export {
  MODE_COMMANDS,
  MODE_COMMAND_CHILDREN,
  MODE_SEARCH_CONTENT,
  MODE_SEARCH_FILES,
  MODE_SEARCH_TASKS,
  getFileResultValue,
  getTaskResultValue,
} from "@/components/command-panel-results";

// `mode` stays an untranslated discriminant — it is compared with `===`
// throughout. Only the labels it selects are copy.
function getInputPlaceholder(
  t: TFunction,
  mode: CommandPanelMode,
  inputCommand: CommandItemType | null,
) {
  if (mode === MODE_COMMAND_CHILDREN && inputCommand?.inputPlaceholder)
    return inputCommand.inputPlaceholder;
  if (mode === "input") return inputCommand?.inputPlaceholder ?? t("common:enterValue");
  if (mode === MODE_SEARCH_TASKS) return t("common:searchForTasks");
  if (mode === MODE_SEARCH_FILES) return t("common:searchForFiles");
  if (mode === MODE_SEARCH_CONTENT) return t("common:searchTaskContents");
  return t("common:typeACommand");
}

function getEnterLabel(t: TFunction, mode: CommandPanelMode) {
  if (mode === "input") return t("common:confirm");
  if (mode === MODE_SEARCH_TASKS || mode === MODE_SEARCH_FILES || mode === MODE_SEARCH_CONTENT) {
    return t("common:open");
  }
  return t("common:select");
}

function getModeLabel(t: TFunction, mode: CommandPanelMode, inputCommand: CommandItemType | null) {
  if (mode === "input" || mode === MODE_COMMAND_CHILDREN) return inputCommand?.label;
  if (mode === MODE_SEARCH_TASKS) return t("common:tasks");
  if (mode === MODE_SEARCH_FILES) return t("common:files");
  if (mode === MODE_SEARCH_CONTENT) return t("common:contents");
  return null;
}

function CommandPanelFooter({
  mode,
  actions,
}: {
  mode: CommandPanelMode;
  actions: ReturnType<typeof usePaletteTaskActions>;
}) {
  const { t } = useTranslation();
  const isScopeMode = isCommandPanelScopeMode(mode);
  return (
    <div className="border-t border-border px-3 py-1.5 hidden sm:flex items-center gap-3 text-[0.6rem] text-muted-foreground">
      {isScopeMode && (
        <>
          <KbdGroup>
            <Kbd>↑</Kbd>
            <Kbd>↓</Kbd>
            <span>{t("common:navigate")}</span>
          </KbdGroup>
          <KbdGroup>
            <Kbd>Tab</Kbd>
            <span>{t("common:switchMode")}</span>
          </KbdGroup>
        </>
      )}
      <KbdGroup>
        <Kbd>↵</Kbd>
        <span>{getEnterLabel(t, mode)}</span>
      </KbdGroup>
      {!isScopeMode && (
        <KbdGroup>
          <Kbd>⌫</Kbd>
          <span>{t("common:back")}</span>
        </KbdGroup>
      )}
      <KbdGroup>
        {/* A key name, not copy — it labels the physical key. */}
        <Kbd>esc</Kbd>
        <span>{t(mode === MODE_COMMAND_CHILDREN ? "common:back" : "common:close")}</span>
      </KbdGroup>
      {actions.selected && (
        <PopoverAnchor asChild>
          <button
            type="button"
            className="ml-auto flex min-h-7 cursor-pointer items-center gap-1 rounded-md px-2 text-xs font-medium text-foreground hover:bg-muted focus-visible:ring-2 [@media(pointer:coarse)]:min-h-11"
            data-testid="palette-task-actions-trigger"
            aria-haspopup="dialog"
            aria-expanded={actions.active}
            onClick={() => actions.selected && actions.show?.(actions.selected)}
          >
            {t("common:commandGroupActions")}
            {actions.hint && <Kbd>{actions.hint}</Kbd>}
          </button>
        </PopoverAnchor>
      )}
    </div>
  );
}

export type CommandPanelViewProps = {
  modeRequestVersion?: number;
  onEscapeKeyDown?: (event: KeyboardEvent) => void;
  open: boolean;
  setOpen: (open: boolean) => void;
  mode: CommandPanelMode;
  inputCommand: CommandItemType | null;
  selectedValue: string;
  setSelectedValue: Dispatch<SetStateAction<string>>;
  search: string;
  setSearch: (value: string) => void;
  handleKeyDown: (e: React.KeyboardEvent) => void;
  onScopeChange: (mode: CommandPanelScopeMode) => void;
  goBack: () => void;
  fileResults: FileSearchResult[];
  isSearchingFiles: boolean;
  handleFileSelect: (filePath: string) => void;
  contentResults: WorkspaceContentSearchResult[];
  isSearchingContent: boolean;
  contentSearchError: WorkspaceContentSearchError | null;
  activeSessionId: string | null;
  workspaceSearchAvailable: boolean;
  handleContentSelect: (result: WorkspaceContentSearchResult) => void;
  commands: CommandItemType[];
  grouped: Array<[string, CommandItemType[]]>;
  handleSelect: (cmd: CommandItemType) => void;
  isSearching: boolean;
  taskResults: Task[];
  conversationState?: ConversationSearchState;
  stepMap: StepMap;
  repoMap: Map<string, string>;
  liveTasksById: Map<string, CommandPanelLiveTask>;
  lastStepIdByWorkflowId: ReadonlyMap<string, string>;
  handleTaskSelect: (task: Task) => void;
};

function CommandPanelInputHeader({
  mode,
  inputCommand,
  search,
  setSearch,
  handleKeyDown,
  onScopeChange,
  goBack,
  workspaceSearchAvailable,
}: CommandPanelViewProps) {
  const { t } = useTranslation();
  const isTopLevelMode = isCommandPanelScopeMode(mode);
  const modeLabel = getModeLabel(t, mode, inputCommand);
  const onInputKeyDown = (event: React.KeyboardEvent) => {
    if (
      isTopLevelMode &&
      event.key === "Tab" &&
      !event.altKey &&
      !event.ctrlKey &&
      !event.metaKey
    ) {
      event.preventDefault();
      onScopeChange(getAdjacentCommandPanelScope(mode, event.shiftKey, workspaceSearchAvailable));
      return;
    }
    handleKeyDown(event);
  };
  return (
    // Four scope tabs do not fit beside the input on a phone, and the tablist
    // does not shrink, so the input would collapse to a few characters. The
    // min-width forces the tablist onto its own row instead of squeezing the
    // query out of view.
    <div className="flex min-h-10 flex-wrap items-center border-b border-border [&>[data-slot=command-input-wrapper]]:min-w-44 [&>[data-slot=command-input-wrapper]]:flex-1 [&>[data-slot=command-input-wrapper]]:pb-1">
      {!isTopLevelMode && (
        <button
          onClick={goBack}
          aria-label={t("common:back")}
          className="shrink-0 pl-2 flex min-h-10 max-md:min-h-11 [@media(pointer:coarse)]:min-h-11 cursor-pointer items-center gap-1 text-xs text-muted-foreground transition-colors hover:text-foreground"
        >
          <span>←</span>
          <span>{modeLabel}</span>
          <span className="text-muted-foreground/50">›</span>
        </button>
      )}
      <CommandInput
        className="[@media(pointer:coarse)]:text-base"
        placeholder={getInputPlaceholder(t, mode, inputCommand)}
        value={search}
        onValueChange={setSearch}
        onKeyDown={onInputKeyDown}
      />
      {isTopLevelMode && (
        <CommandPanelScopeSwitcher
          mode={mode}
          onScopeChange={onScopeChange}
          workspaceSearchAvailable={workspaceSearchAvailable}
        />
      )}
    </div>
  );
}

function CommandPanelResultList(props: CommandPanelViewProps) {
  const { t } = useTranslation();
  const {
    mode,
    inputCommand,
    search,
    fileResults,
    isSearchingFiles,
    handleFileSelect,
    contentResults,
    isSearchingContent,
    contentSearchError,
    activeSessionId,
    handleContentSelect,
    commands,
    grouped,
    handleSelect,
    isSearching,
    taskResults,
    stepMap,
    repoMap,
    liveTasksById,
    lastStepIdByWorkflowId,
    handleTaskSelect,
  } = props;
  const { confirmationCommand, visibleCommands, visibleGroups } = getCommandConfirmationState(
    commands,
    grouped,
  );
  return (
    <CommandList className="overscroll-contain">
      {confirmationCommand && <CommandPanelConfirmation command={confirmationCommand} />}
      {(mode === MODE_COMMANDS || mode === MODE_COMMAND_CHILDREN) && (
        <CommandsListContent
          commands={visibleCommands}
          grouped={visibleGroups}
          search={search}
          onSelect={handleSelect}
          taskResults={taskResults}
          isSearching={isSearching}
          stepMap={stepMap}
          repoMap={repoMap}
          liveTasksById={liveTasksById}
          lastStepIdByWorkflowId={lastStepIdByWorkflowId}
          onTaskSelect={handleTaskSelect}
        />
      )}
      {mode === MODE_SEARCH_TASKS && (
        <TaskSearchContent
          tasks={taskResults}
          isSearching={isSearching}
          search={search}
          stepMap={stepMap}
          repoMap={repoMap}
          liveTasksById={liveTasksById}
          lastStepIdByWorkflowId={lastStepIdByWorkflowId}
          onSelect={handleTaskSelect}
        />
      )}
      {mode === MODE_SEARCH_FILES && (
        <FileSearchContent
          files={fileResults}
          isSearching={isSearchingFiles}
          search={search}
          sessionId={activeSessionId}
          onSelect={handleFileSelect}
        />
      )}
      {mode === MODE_SEARCH_CONTENT && (
        <WorkspaceContentSearch
          results={contentResults}
          isSearching={isSearchingContent}
          error={contentSearchError}
          search={search}
          sessionId={activeSessionId}
          onSelect={handleContentSelect}
        />
      )}
      {mode === "input" &&
        (!search.trim() ? (
          <CommandEmpty>{inputCommand?.inputPlaceholder ?? t("common:enterAValue")}</CommandEmpty>
        ) : (
          <CommandEmpty>{t("common:pressEnterToConfirm")}</CommandEmpty>
        ))}
    </CommandList>
  );
}

export function CommandPanelView(props: CommandPanelViewProps) {
  const {
    open,
    setOpen,
    mode,
    selectedValue,
    setSelectedValue,
    workspaceSearchAvailable,
    onScopeChange,
  } = props;
  const actions = usePaletteTaskActions(props);
  const focusReturnRef = useRef<HTMLElement | null>(null);
  const { target } = actions;
  const workspaceModeUnavailable =
    !workspaceSearchAvailable && (mode === MODE_SEARCH_FILES || mode === MODE_SEARCH_CONTENT);
  const renderedProps = workspaceModeUnavailable ? { ...props, mode: MODE_COMMANDS } : props;

  useEffect(() => {
    if (workspaceModeUnavailable) onScopeChange("commands");
  }, [onScopeChange, workspaceModeUnavailable]);

  const handleOpenChange = (nextOpen: boolean) => {
    if (!nextOpen) dismissCommandConfirmation(props.commands);
    setOpen(nextOpen);
  };

  return (
    <Popover
      modal
      open={actions.active}
      onOpenChange={(next) => {
        if (!next) actions.close();
      }}
    >
      <CommandPanelDialog
        open={open}
        onOpenChange={handleOpenChange}
        contentProps={{
          onEscapeKeyDown: props.onEscapeKeyDown,
          onOpenAutoFocus: () => {
            const opener = document.activeElement;
            focusReturnRef.current =
              opener instanceof HTMLElement && opener !== document.body ? opener : null;
          },
        }}
        overlayClassName="supports-backdrop-filter:backdrop-blur-none!"
      >
        <Command
          ref={actions.root}
          onKeyDownCapture={actions.shortcut}
          data-palette-actions-scope={actions.selected ? true : undefined}
          // Mode changes replace whole group trees. Filtering before render avoids
          // cmdk's deferred sorter retaining a group after that group unmounts.
          shouldFilter={false}
          loop
          // cmdk's built-in vim bindings intercept Ctrl/Cmd+K, +P, +J, +N as
          // list-navigation shortcuts and call `event.preventDefault()` on the
          // React (bubble) dispatch, which runs before this event reaches our
          // `window`-level `useKeyboardShortcut` listeners. That collided with
          // the app's own COMMAND_PANEL-open (Ctrl/Cmd+K) and COMMAND_PANEL
          // (Ctrl/Cmd+P) shortcuts: once `useKeyboardShortcut` started bailing
          // on `event.defaultPrevented` (see that hook's core-vs-plugin
          // precedence guard), cmdk's vim-binding preventDefault silently
          // suppressed the panel's own close/reopen toggle. Disable vim
          // bindings here so this palette's Ctrl/Cmd+K and +P always reach the
          // app-level toggle instead of cmdk's internal navigation.
          vimBindings={false}
          value={selectedValue}
          onValueChange={actions.active ? undefined : setSelectedValue}
        >
          <CommandPanelInputHeader {...renderedProps} />
          {mode === MODE_COMMAND_CHILDREN && props.inputCommand?.context && (
            <div className="truncate border-b px-3 py-1 text-xs text-muted-foreground">
              {props.inputCommand.context}
            </div>
          )}
          <PaletteTaskContext.Provider value={actions.show}>
            <CommandPanelResultList {...renderedProps} />
          </PaletteTaskContext.Provider>
          {(mode === MODE_COMMANDS || mode === MODE_SEARCH_TASKS) && (
            <ConversationSearchStatus state={props.conversationState} />
          )}
          <CommandPanelFooter actions={actions} mode={renderedProps.mode} />
        </Command>
      </CommandPanelDialog>
      {target && (
        <PaletteTaskHost
          key={target.task.id}
          taskId={target.task.id}
          title={target.task.title}
          workspaceId={target.workspaceId}
          focusReturnRef={focusReturnRef}
          active={actions.active}
          shortcut={actions.shortcut}
          close={actions.close}
          restore={actions.restore}
          dispatch={actions.dispatch}
          openTask={() => props.handleTaskSelect(target.task)}
        />
      )}
    </Popover>
  );
}
