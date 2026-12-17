"use client";

import { useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { IconCheck, IconChevronDown } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { Popover, PopoverTrigger, PopoverContent } from "@kandev/ui/popover";
import { Command, CommandItem, CommandList } from "@kandev/ui/command";
import { MobilePickerSheet } from "@/components/task/mobile/mobile-picker-sheet";
import { useAppStore } from "@/components/state-provider";
import { useExecutorAvailabilityQuery } from "@/hooks/domains/system/use-executor-policy";
import { useRemoteAuthSpecs } from "@/hooks/domains/settings/use-remote-auth-specs";
import { useTouchDrawer } from "@/hooks/use-compact-task-chrome";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import { isAgentConfiguredOnExecutor } from "@/lib/agent-executor-compat";
import { useCommands } from "@/lib/commands/command-registry";
import type { Executor, ExecutorProfile } from "@/lib/types/http";
import type { QuickChatSetupDraft } from "./use-quick-chat-setup-draft";
import type { QuickChatDestination } from "./quick-chat-creation";

const host = "exec-worktree";
type Choice = { value: QuickChatDestination; label: string };
type Inputs = {
  executors: Executor[];
  defaultId?: string | null;
  explicit?: QuickChatDestination;
  policy: Record<string, string | undefined>;
  compatible: (profile: ExecutorProfile) => boolean;
  hostLabel: string;
};

function availableChoices({ executors, policy, compatible, hostLabel }: Inputs) {
  const options: Choice[] = [];
  if (!policy.worktree && !policy.local)
    options.push({ label: hostLabel, value: { executorId: host } });
  if (!policy.k8s)
    for (const e of executors) {
      if (e.type !== "k8s" || e.status !== "active") continue;
      for (const profile of e.profiles ?? []) {
        if (compatible({ ...profile, executor_type: e.type }))
          options.push({
            label: e.name + " · " + profile.name,
            value: { executorId: e.id, profileId: profile.id },
          });
      }
    }
  return options;
}

export function repositoryChoices(inputs: Inputs) {
  const options = availableChoices(inputs);
  const { executors, defaultId, explicit } = inputs;
  const current = executors.find((e) => e.id === defaultId);
  const isHost =
    !defaultId ||
    ["exec-local", host, "local", "local_pc", "worktree"].includes(defaultId) ||
    ["local", "local_pc", "worktree"].includes(current?.type ?? "");
  const fallback = !isHost && current && current.type !== "k8s" ? current.name : undefined;
  const preferred = isHost || fallback ? host : defaultId;
  const matches = options.filter(({ value }) =>
    explicit
      ? value.executorId === explicit.executorId && value.profileId === explicit.profileId
      : value.executorId === preferred,
  );
  const choice = matches.length === 1 ? matches[0] : undefined;
  return { options, choice, fallback: choice?.value.executorId === host ? fallback : undefined };
}

export function useRepositoryDestination(
  workspaceId: string,
  active: boolean,
  draft: QuickChatSetupDraft,
) {
  const { t } = useTranslation();
  const executors = useAppStore((s) => s.executors.items);
  const loaded = useAppStore((s) => s.settingsData.executorsLoaded);
  const defaultId = useAppStore(
    (s) => s.workspaces.items.find((w) => w.id === workspaceId)?.default_executor_id,
  );
  const agent = useAppStore((s) =>
    s.agentProfiles.items.find((a) => a.id === draft.agentProfileId),
  );
  const availability = useExecutorAvailabilityQuery(active);
  const policy = availability.data;
  const auth = useRemoteAuthSpecs();
  const loading = !loaded || !auth.loaded || availability.isLoading;
  const failed = !loading && (availability.isError || !policy || !executors.length);
  const { choice, options, fallback } = repositoryChoices({
    executors,
    defaultId,
    explicit: draft.destination,
    policy: policy?.effective ?? {},
    hostLabel: t("chat:destinationHost"),
    compatible: (p) => !agent || isAgentConfiguredOnExecutor(agent, p, auth.specs),
  });
  const selected = active && !loading && !failed ? choice?.value : undefined;
  return {
    active,
    retry: availability.refetch,
    loading,
    failed,
    choice,
    options,
    fallback,
    selected,
    blocked: active && !selected,
  };
}

type Model = ReturnType<typeof useRepositoryDestination>;
type Props = {
  model: Model;
  disabled: boolean;
  onChange: (patch: Partial<QuickChatSetupDraft>) => void;
};
function DestinationPicker({ model, disabled, onChange }: Props) {
  const { t } = useTranslation();
  const [open, setOpen] = useState(false);
  const ref = useRef<HTMLButtonElement>(null);
  const touch = useTouchDrawer();
  const { isMobile } = useResponsiveBreakpoint();
  const title = t("chat:destinationRunOn");
  const trigger = (
    <Button
      ref={ref}
      type="button"
      variant="ghost"
      disabled={disabled}
      aria-haspopup="dialog"
      aria-expanded={open}
      data-testid="quick-chat-destination"
      className="min-w-0 max-w-full gap-1 px-2 text-xs h-11 md:h-7 cursor-pointer"
      onClick={() => {
        if (touch || isMobile) setOpen(true);
      }}
    >
      <span className="truncate">
        {title}
        {model.choice && " · " + model.choice.label}
      </span>
      <IconChevronDown className="size-4" aria-hidden />
    </Button>
  );
  const menu = (
    <Command label={title} tabIndex={0} defaultValue={model.selected?.profileId ?? host}>
      <CommandList>
        {model.options.map((option) => (
          <CommandItem
            key={option.value.profileId ?? host}
            value={option.value.profileId ?? host}
            className="min-h-12 md:min-h-8"
            onSelect={() => {
              onChange({ destination: option.value });
              setOpen(false);
            }}
          >
            <span className="break-all">{option.label}</span>
            {option === model.choice && <IconCheck className="ml-auto size-4" aria-hidden />}
          </CommandItem>
        ))}
      </CommandList>
    </Command>
  );
  if (touch || isMobile)
    return (
      <>
        {trigger}
        <MobilePickerSheet
          open={open}
          onOpenChange={setOpen}
          title={title}
          contentTestId="quick-chat-destination-sheet"
          onCloseAutoFocus={(e) => {
            e.preventDefault();
            ref.current?.focus();
          }}
        >
          {menu}
        </MobilePickerSheet>
      </>
    );
  return (
    <Popover open={open} onOpenChange={setOpen}>
      <PopoverTrigger asChild>{trigger}</PopoverTrigger>
      <PopoverContent align="start" side="top" className="w-72 p-1">
        {menu}
      </PopoverContent>
    </Popover>
  );
}

function Recovery({ disabled, onChange }: Props) {
  const { t } = useTranslation();
  const create = useCommands().find((c) => c.id === "task-create" && !c.disabled)?.action;
  const close = useAppStore((s) => s.closeQuickChat);
  return (
    <div className="flex flex-wrap gap-2">
      <Button
        type="button"
        variant="link"
        disabled={disabled}
        className="px-0 h-11 md:h-7"
        onClick={() => onChange({ repositories: [], destination: undefined })}
      >
        {t("task:removeRepository")}
      </Button>
      {create && (
        <Button
          type="button"
          variant="link"
          disabled={disabled}
          className="px-0 h-11 md:h-7"
          onClick={() => {
            close();
            create();
          }}
        >
          {t("task:newTask")}
        </Button>
      )}
    </div>
  );
}

export function RepositoryDestination(props: Props) {
  const { model } = props;
  const { t } = useTranslation();
  const reset = useAppStore((s) => s.setSettingsData);
  if (!model.active) return null;
  if (model.loading) return <span role="status">{t("common:loading")}</span>;
  if (model.failed)
    return (
      <div role="alert">
        {t("chat:quickChatExecutorUnavailable")}{" "}
        <Button
          type="button"
          onClick={() => {
            void model.retry();
            reset({ executorsLoaded: false });
          }}
        >
          {t("task:tryAgain")}
        </Button>
        <Recovery {...props} />
      </div>
    );
  if (!model.options.length || model.fallback)
    return (
      <div
        role="status"
        className="rounded-md border border-amber-500/30 bg-amber-500/10 px-3 py-2 text-sm"
        data-testid="quick-chat-destination-warning"
      >
        {model.fallback
          ? t("chat:destinationFallback", { name: model.fallback })
          : t("chat:destinationBlocked")}
        {model.options.length > 1 && <DestinationPicker {...props} />}
        <Recovery {...props} />
      </div>
    );
  if (model.options.length === 1 && model.choice) {
    return model.choice.value.executorId === host ? null : (
      <span
        className="min-w-0 break-all text-sm sm:max-w-[45%]"
        data-testid="quick-chat-destination"
      >
        {t("chat:destinationRunOn")} · {model.choice.label}
      </span>
    );
  }
  return (
    <div className="min-w-0 sm:max-w-[45%]">
      {!model.choice && (
        <p role="status" className="text-sm">
          {t("chat:destinationChoose")}
        </p>
      )}
      <DestinationPicker {...props} />
    </div>
  );
}
