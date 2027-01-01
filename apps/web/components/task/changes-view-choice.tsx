"use client";

import {
  useCallback,
  useEffect,
  useMemo,
  useRef,
  type Ref,
  useSyncExternalStore,
  useState,
} from "react";
import { IconCheck, IconChevronDown, IconX } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import {
  DropdownMenu,
  DropdownMenuTrigger,
  DropdownMenuContent,
  DropdownMenuRadioGroup,
  DropdownMenuRadioItem,
} from "@kandev/ui/dropdown-menu";
import { useTranslation } from "react-i18next";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import { useAppStore } from "@/components/state-provider";
import { usePluginRegistry } from "@/lib/plugins/registry";
import type { PluginChangesViewRegistration } from "@/lib/plugins/registry-registration-types";
import type { ChangesViewRegistration } from "@/lib/plugins/types";
import { MobilePickerSheet } from "./mobile/mobile-picker-sheet";
import { useIsTaskArchived } from "./task-archived-context";
import { useTaskPanelWorkspaceId } from "./task-panel-context";
import { projectChangesView } from "./changes-view-projection";
import type { WorkingFileView } from "./changes-timeline-model";
import type { ChangedFile } from "./changes-panel-helpers";

const DEFAULT_KEY = "native";
const CHANGE_EVENT = "kandev:changes-view";
const unsavedChoices = new Map<string, { value: string }>();
const warned = new WeakMap<PluginChangesViewRegistration, Set<string>>();
const noChangesViews: readonly PluginChangesViewRegistration[] = [];
const nativeRenderer: ChangesViewRegistration["render"] = () => ({ kind: "native" });

function usePreferenceKey() {
  const taskId = useAppStore((state) => state.tasks.activeTaskId);
  const archived = useIsTaskArchived();
  const workspace = useTaskPanelWorkspaceId(archived ? null : taskId);
  const auth = useAppStore((state) => state.auth);
  let user: string[] | null = null;
  if (auth.mode === "disabled") user = ["local"];
  else if (auth.mode === "enabled" && auth.authenticated && auth.user?.id)
    user = ["user", auth.user.id];
  return user && workspace
    ? "kandev:changes-view:v1:" + JSON.stringify([...user, workspace])
    : null;
}

function readChoice(key: string | null) {
  if (!key) return DEFAULT_KEY;
  try {
    return unsavedChoices.get(key) ?? window.localStorage.getItem(key) ?? DEFAULT_KEY;
  } catch {
    return DEFAULT_KEY;
  }
}

function usePreference(key: string | null) {
  const subscribe = useCallback(
    (update: () => void) => {
      if (!key) return () => {};
      const sync = (event: StorageEvent) => {
        if (event.key !== null && event.key !== key) return;
        unsavedChoices.delete(key);
        update();
      };
      window.addEventListener("storage", sync);
      window.addEventListener(CHANGE_EVENT, update);
      return () => {
        window.removeEventListener("storage", sync);
        window.removeEventListener(CHANGE_EVENT, update);
      };
    },
    [key],
  );
  const snapshot = useSyncExternalStore(
    subscribe,
    () => readChoice(key),
    () => DEFAULT_KEY,
  );
  const select = (value: string) => {
    if (!key) return;
    try {
      if (value === DEFAULT_KEY) window.localStorage.removeItem(key);
      else window.localStorage.setItem(key, value);
      unsavedChoices.delete(key);
    } catch {
      unsavedChoices.set(key, { value });
    }
    window.dispatchEvent(new Event(CHANGE_EVENT));
  };
  return {
    choice: typeof snapshot === "string" ? snapshot : snapshot.value,
    select,
    unsaved: typeof snapshot !== "string",
  };
}

type ViewOption = {
  key: string;
  owner?: string;
  registration: ChangesViewRegistration | PluginChangesViewRegistration;
};

function useOptions(enabled: boolean) {
  const { t } = useTranslation();
  const registeredProviders = usePluginRegistry().getChangesViews();
  const providers = enabled ? registeredProviders : noChangesViews;
  const label = t("task:changesViewDefault");
  return useMemo(() => {
    const options: ViewOption[] = [
      {
        key: DEFAULT_KEY,
        registration: { id: DEFAULT_KEY, label, version: 1, render: nativeRenderer },
      },
    ];
    const counts = new Map<string, number>();
    for (const view of providers) {
      const key = JSON.stringify([view.pluginId, view.label]);
      counts.set(key, (counts.get(key) ?? 0) + 1);
    }
    for (const registration of providers) {
      const { pluginId, id, label } = registration;
      const unique = counts.get(JSON.stringify([pluginId, label])) === 1;
      options.push({
        key: JSON.stringify([pluginId, id]),
        owner: unique ? pluginId : pluginId + " / " + id,
        registration,
      });
    }
    return options;
  }, [label, providers]);
}

type ViewFiles = { unstagedFiles: ChangedFile[]; stagedFiles: ChangedFile[] };

export function useChangesViewChoice(
  files: ViewFiles,
  rootOrder: string[] | undefined,
  contextKey: string,
) {
  const enabled = useAppStore((state) => state.features.workbench);
  const preferenceKey = usePreferenceKey();
  const key = enabled ? preferenceKey : null;
  const { choice, select, unsaved } = usePreference(key);
  const options = useOptions(enabled);
  const matches = options.filter((option) => option.key === choice);
  const selected = matches.length === 1 ? matches[0] : undefined;
  const registration = selected?.registration;
  const provider = registration && "pluginId" in registration ? registration : undefined;
  const { unstagedFiles, stagedFiles } = files;
  // With no alternative installed, keep the native timeline's original arrays without copying files.
  const active = key && options.length > 1 ? registration : undefined;
  const projection = useMemo(
    () => projectChangesView({ stagedFiles, unstagedFiles, rootOrder }, active?.render),
    [active, stagedFiles, unstagedFiles, rootOrder, contextKey, key],
  );
  const unavailable = !selected || !!projection.failure;
  useEffect(() => {
    if (!provider || !projection.failure) return;
    const reasons = warned.get(provider) ?? new Set<string>();
    if (reasons.has(projection.failure)) return;
    reasons.add(projection.failure);
    warned.set(provider, reasons);
    console.warn(
      "[plugins] Changes view unavailable",
      provider.pluginId,
      provider.id,
      projection.failure,
    );
  }, [provider, projection.failure]);
  const view = useMemo<WorkingFileView | undefined>(
    () =>
      provider && !unavailable
        ? {
            key: choice,
            staged: projection.staged.groupsByRepository,
            unstaged: projection.unstaged.groupsByRepository,
          }
        : undefined,
    [choice, projection, provider, unavailable],
  );
  return {
    visible: enabled && !!key && (options.length > 1 || unavailable || unsaved),
    options,
    select,
    unsaved,
    unavailable,
    current: unavailable ? options[0] : (selected ?? options[0]),
    view,
    stagedFiles: projection.staged.files,
    unstagedFiles: projection.unstaged.files,
  };
}

type ViewChoice = ReturnType<typeof useChangesViewChoice>;

function OptionLabel({ option }: { option: ViewOption }) {
  return (
    <span className="flex min-w-0 flex-col items-start [overflow-wrap:anywhere]">
      <span>{option.registration.label}</span>
      {option.owner && <span className="text-xs text-muted-foreground">{option.owner}</span>}
    </span>
  );
}

function ChoiceControl({
  choice,
  label,
  triggerRef,
}: {
  choice: ViewChoice;
  label: string;
  triggerRef: Ref<HTMLButtonElement>;
}) {
  const { t } = useTranslation();
  const { isMobile, isFinePointer } = useResponsiveBreakpoint();
  const [open, setOpen] = useState(false);
  const touch = isMobile || !isFinePointer;
  const trigger = (
    <Button
      ref={triggerRef}
      type="button"
      variant="ghost"
      size="sm"
      className="h-7 max-md:h-11 [@media(pointer:coarse)]:h-11 min-w-0 max-w-[65%] cursor-pointer px-0 hover:bg-transparent"
      aria-label={label + " " + choice.current.registration.label}
      data-testid="changes-view-trigger"
    >
      <span className="flex min-w-0 items-center gap-1 rounded-md px-2 h-7 hover:bg-muted max-md:h-9 [@media(pointer:coarse)]:h-9">
        <span className="truncate">{choice.current.registration.label}</span>
        <IconChevronDown className="size-3.5 shrink-0" />
      </span>
    </Button>
  );
  if (touch) {
    return (
      <MobilePickerSheet
        autoFocus
        open={open}
        onOpenChange={setOpen}
        trigger={trigger}
        title={label}
        compactShort
        contentTestId="changes-view-options"
        headerAction={
          <Button
            size="icon"
            variant="ghost"
            className="cursor-pointer size-11"
            aria-label={t("common:close")}
            onClick={() => setOpen(false)}
          >
            <IconX className="size-4" />
          </Button>
        }
      >
        {choice.options.map((option) => (
          <button
            type="button"
            key={option.key}
            className="flex w-full min-h-11 cursor-pointer items-center justify-between gap-2 rounded-md px-3 py-2 text-left text-sm hover:bg-muted aria-current:bg-muted"
            aria-current={choice.current.key === option.key}
            onClick={() => {
              choice.select(option.key);
              setOpen(false);
            }}
          >
            <OptionLabel option={option} />
            {choice.current.key === option.key && <IconCheck className="size-4 shrink-0" />}
          </button>
        ))}
      </MobilePickerSheet>
    );
  }
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>{trigger}</DropdownMenuTrigger>
      <DropdownMenuContent
        align="end"
        className="min-w-48 max-w-72"
        data-testid="changes-view-options"
      >
        <DropdownMenuRadioGroup value={choice.current.key} onValueChange={choice.select}>
          {choice.options.map((option) => (
            <DropdownMenuRadioItem
              key={option.key}
              value={option.key}
              className="cursor-pointer"
              textValue={option.registration.label}
            >
              <OptionLabel option={option} />
            </DropdownMenuRadioItem>
          ))}
        </DropdownMenuRadioGroup>
      </DropdownMenuContent>
    </DropdownMenu>
  );
}

export function ChangesViewPicker({
  choice,
  fallbackFocus,
}: {
  choice: ViewChoice;
  fallbackFocus?: HTMLElement | null;
}) {
  const triggerRef = useRef<HTMLButtonElement>(null);
  const { t } = useTranslation();
  const label = t("task:changesWorkingFiles");
  return (
    <div className="shrink-0 text-xs max-md:px-2">
      <div className="flex items-center justify-between gap-1">
        <span className="text-muted-foreground">{label}</span>
        <ChoiceControl triggerRef={triggerRef} choice={choice} label={label} />
      </div>
      {choice.unavailable && (
        <div className="flex items-center flex-wrap justify-between gap-x-1">
          <span role="status" className="text-muted-foreground">
            {t("task:changesViewUnavailable")}
          </span>
          <Button
            type="button"
            variant="link"
            size="sm"
            className="cursor-pointer px-0 h-7 max-md:h-11 [@media(pointer:coarse)]:h-11"
            onClick={() => {
              const target = choice.options.length > 1 ? triggerRef.current : fallbackFocus;
              choice.select(DEFAULT_KEY);
              target?.focus();
            }}
          >
            {t("task:changesRestoreDefault")}
          </Button>
        </div>
      )}
      {choice.unsaved && (
        <div role="status" className="text-muted-foreground">
          {t("task:changesViewNotSaved")}
        </div>
      )}
    </div>
  );
}
