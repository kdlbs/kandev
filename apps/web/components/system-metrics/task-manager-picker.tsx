"use client";

import { useTranslation } from "react-i18next";
import { IconChevronDown, IconList } from "@tabler/icons-react";
import { Command, CommandEmpty, CommandInput, CommandItem, CommandList } from "@kandev/ui/command";
import { Popover, PopoverContent, PopoverTrigger } from "@kandev/ui/popover";
import type { SessionResourceEntry, ResourceSessionRow } from "@/lib/types/session-resources";
import { cn } from "@/lib/utils";
import { useResourceFormat } from "./session-resource-details";
import { rowCpu, rowMemory } from "./task-manager-model";

export type PerformanceWindow = 1 | 5 | 15;
export const PERFORMANCE_WINDOWS: readonly PerformanceWindow[] = [1, 5, 15];

function sessionSecondary(row: ResourceSessionRow) {
  return [row.executor_label || row.executor_type, row.session_name].filter(Boolean).join(" · ");
}

function SessionOption({
  session,
  entry,
  selected,
  onSelect,
}: {
  session: ResourceSessionRow;
  entry: SessionResourceEntry | undefined;
  selected: boolean;
  onSelect: () => void;
}) {
  const format = useResourceFormat();
  const cpu = rowCpu(entry);
  const memory = rowMemory(entry);
  const detail = sessionSecondary(session);
  return (
    <CommandItem
      value={`${session.task_title} ${detail} ${session.session_id}`}
      onSelect={onSelect}
      data-checked={selected}
      data-testid={`task-manager-session-option-${session.session_id}`}
      className="flex min-h-11 cursor-pointer items-center gap-3 rounded-md px-2.5 py-2 data-[checked=true]:bg-primary/15 sm:min-h-9 [&>svg]:hidden"
    >
      <span className="min-w-0 flex-1">
        <span className="block truncate text-xs font-medium">{session.task_title}</span>
        {detail && (
          <span className="block truncate text-[11px] text-muted-foreground">{detail}</span>
        )}
      </span>
      {cpu != null && (
        <span className="shrink-0 whitespace-nowrap text-right tabular-nums">
          {format.cores(cpu)}
        </span>
      )}
      {memory != null && (
        <span className="w-16 shrink-0 whitespace-nowrap text-right text-muted-foreground tabular-nums">
          {format.bytes(memory)}
        </span>
      )}
    </CommandItem>
  );
}

export function SessionPicker({
  sessions,
  frames,
  selectedSessionId,
  open,
  onOpenChange,
  onChange,
}: {
  sessions: ResourceSessionRow[];
  frames: Record<string, SessionResourceEntry>;
  selectedSessionId: string | null;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onChange: (sessionId: string | null) => void;
}) {
  const { t } = useTranslation();
  const selected = sessions.find((row) => row.session_id === selectedSessionId) ?? null;
  const selectedSecondary = selected ? sessionSecondary(selected) : "";
  return (
    <Popover open={open} onOpenChange={onOpenChange}>
      <PopoverTrigger asChild>
        <button
          type="button"
          role="combobox"
          aria-expanded={open}
          aria-haspopup="listbox"
          aria-label={t("system:taskManagerChooseSession")}
          data-testid="task-manager-session-picker"
          className="flex min-h-7 min-w-0 cursor-pointer items-center gap-2 rounded-md border bg-background px-2.5 text-xs outline-none hover:bg-muted/50 focus-visible:ring-2 focus-visible:ring-ring max-sm:min-h-11 max-sm:w-full sm:min-w-72 sm:max-w-96"
        >
          <IconList className="size-3.5 shrink-0 text-muted-foreground" aria-hidden="true" />
          {selected ? (
            <span className="flex min-w-0 flex-1 items-baseline gap-2 overflow-hidden">
              <span className="min-w-0 truncate font-medium">{selected.task_title}</span>
              {selectedSecondary && (
                <span className="min-w-0 truncate text-muted-foreground">{selectedSecondary}</span>
              )}
            </span>
          ) : (
            <span className="min-w-0 flex-1 truncate text-muted-foreground">
              {t("system:taskManagerChooseSession")}
            </span>
          )}
          <IconChevronDown className="size-3.5 shrink-0 text-muted-foreground" aria-hidden="true" />
        </button>
      </PopoverTrigger>
      <PopoverContent
        align="end"
        className="w-[min(26rem,calc(100vw-2rem))] p-0"
        data-testid="task-manager-session-picker-content"
        onOpenAutoFocus={(event) => {
          event.preventDefault();
          (event.currentTarget as HTMLElement | null)
            ?.querySelector<HTMLInputElement>("input")
            ?.focus();
        }}
        onEscapeKeyDown={(event) => {
          event.preventDefault();
          event.stopPropagation();
          onOpenChange(false);
        }}
      >
        <Command>
          <CommandInput
            placeholder={t("system:taskManagerSearchSessions")}
            aria-label={t("system:taskManagerSearchSessions")}
            data-testid="task-manager-session-search"
          />
          <CommandList className="max-h-80">
            <CommandEmpty>{t("system:taskManagerNoMatchingSessions")}</CommandEmpty>
            {sessions.map((session) => (
              <SessionOption
                key={session.session_id}
                session={session}
                entry={frames[session.session_id]}
                selected={session.session_id === selectedSessionId}
                onSelect={() => {
                  onChange(session.session_id);
                  onOpenChange(false);
                }}
              />
            ))}
          </CommandList>
        </Command>
      </PopoverContent>
    </Popover>
  );
}

export function PerformanceWindowControl({
  value,
  onChange,
}: {
  value: PerformanceWindow;
  onChange: (value: PerformanceWindow) => void;
}) {
  const { t } = useTranslation();
  return (
    <div
      role="group"
      aria-label={t("system:taskManagerPerformanceRange")}
      data-testid="task-manager-window-control"
      className="inline-flex shrink-0 items-center gap-0.5 rounded-lg bg-muted p-0.5 max-sm:grid max-sm:w-full max-sm:grid-cols-3"
    >
      {PERFORMANCE_WINDOWS.map((minutes) => (
        <button
          key={minutes}
          type="button"
          aria-pressed={value === minutes}
          onClick={() => onChange(minutes)}
          className={cn(
            "min-h-6 cursor-pointer rounded-md px-2.5 text-xs font-medium text-muted-foreground outline-none hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring max-sm:min-h-11 [@media(pointer:coarse)]:min-h-11",
            value === minutes && "bg-background text-foreground shadow-sm",
          )}
        >
          {t("system:metricsLastMinutes", { minutes })}
        </button>
      ))}
    </div>
  );
}
