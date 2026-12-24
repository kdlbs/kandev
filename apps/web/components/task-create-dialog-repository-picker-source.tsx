"use client";

import { controlSizingClassName } from "@kandev/ui/control-sizing";
import { IconChevronDown } from "@tabler/icons-react";
import { useCallback, useEffect, useRef, useState } from "react";
import {
  RemoteRepositoryProviderIcon,
  useRemoteRepositoryProviderLabel,
} from "@/components/task-create-dialog-remote-repo-provider-tabs";
import { cn } from "@/lib/utils";
import { Button } from "@kandev/ui/button";
import type { RemoteRepositoryProvider } from "@/hooks/domains/integrations/use-remote-repositories";
import { useTranslation } from "react-i18next";

export type RepositorySource = "local" | RemoteRepositoryProvider;

export function useRepositoryPickerSource(
  providerIds: RemoteRepositoryProvider[],
  scopeKey?: string,
  combinedSources = false,
) {
  const fallback = combinedSources ? "" : "local";
  const [source, setSource] = useState<RepositorySource>(fallback);
  const [unavailableProvider, setUnavailableProvider] = useState<RemoteRepositoryProvider | null>(
    null,
  );
  const restoredScopeRef = useRef<string | null>(null);
  const unavailableSource =
    source && source !== "local" && !providerIds.includes(source) ? source : null;

  useEffect(() => {
    if (!unavailableSource) return;
    setUnavailableProvider(unavailableSource);
    setSource(fallback);
  }, [fallback, unavailableSource]);

  useEffect(() => {
    if (!unavailableProvider || !providerIds.includes(unavailableProvider)) return;
    setUnavailableProvider(null);
  }, [providerIds, unavailableProvider]);

  useEffect(() => {
    if (!scopeKey || restoredScopeRef.current === scopeKey || providerIds.length === 0) return;
    restoredScopeRef.current = scopeKey;
    const stored = readStoredRepositorySource(scopeKey);
    if (stored && (stored === "local" || providerIds.includes(stored))) setSource(stored);
  }, [providerIds, scopeKey]);

  const selectSource = useCallback(
    (next: RepositorySource) => {
      setUnavailableProvider(null);
      setSource(next);
      if (scopeKey) sessionStorage.setItem(repositorySourceStorageKey(scopeKey), next);
    },
    [scopeKey],
  );

  return {
    activeSource: unavailableSource ?? source,
    unavailableProvider,
    selectSource,
  };
}

export function RepositorySourceUnavailableNotice({ onRefresh }: { onRefresh: () => void }) {
  const { t } = useTranslation();
  return (
    <div
      className="flex items-center justify-between gap-2 px-2 py-3 text-xs text-destructive"
      role="alert"
      data-testid="task-repository-source-unavailable"
    >
      <span className="min-w-0 break-words">{t("task:repositorySelectionUnavailable")}</span>
      <Button type="button" variant="outline" onClick={onRefresh} className="min-h-11 shrink-0">
        {t("task:retry")}
      </Button>
    </div>
  );
}

function repositorySourceStorageKey(scopeKey: string): string {
  return `kandev.task-repository-picker-source:${scopeKey}`;
}

function readStoredRepositorySource(scopeKey: string): RepositorySource | null {
  if (typeof window === "undefined") return null;
  const stored = window.sessionStorage.getItem(repositorySourceStorageKey(scopeKey));
  return stored ? (stored as RepositorySource) : null;
}

export function RepositorySourceTabs({
  activeSource,
  providerIds,
  onSelect,
}: {
  activeSource: RepositorySource;
  providerIds: RemoteRepositoryProvider[];
  onSelect: (source: RepositorySource) => void;
}) {
  const { t } = useTranslation();
  return (
    <div
      role="tablist"
      aria-label={t("task:repositorySources")}
      data-testid="task-repository-source-tabs"
      className="flex min-h-11 shrink-0 gap-0 overflow-x-auto border-b border-border/60 bg-muted/20 p-0 sm:min-h-9"
    >
      <SourceTab
        active={activeSource === "local"}
        label={t("task:repositorySourceLocal")}
        onClick={() => onSelect("local")}
        testId="task-repository-source-local"
      />
      {providerIds.map((provider) => (
        <RemoteSourceTab
          key={provider}
          provider={provider}
          active={activeSource === provider}
          onClick={() => onSelect(provider)}
        />
      ))}
    </div>
  );
}

export function SourceFilter({
  sheet,
  source,
  providers,
  onSelect,
}: {
  sheet?: boolean;
  source: RepositorySource;
  providers: RemoteRepositoryProvider[];
  onSelect: (source: RepositorySource) => void;
}) {
  const { t } = useTranslation();
  let label = useRemoteRepositoryProviderLabel(source);
  if (!source) label = t("task:allRepositorySources");
  if (source === "local") label = t("task:repositorySourceLocal");
  return (
    <div
      className={cn(
        "relative shrink-0",
        sheet
          ? "repository-source-filter inline-flex min-h-11 max-w-[45%] items-center rounded-md px-2 pe-7 text-[0.8125rem] hover:bg-muted focus-within:ring-2 focus-within:ring-ring"
          : "max-w-[40%] md:max-w-[32%]",
      )}
    >
      {/* Keep the native touch control at 16px to prevent focus zoom. */}
      {sheet && (
        <span aria-hidden className="truncate">
          {label}
        </span>
      )}
      <select
        value={source}
        onChange={(event) => onSelect(event.target.value)}
        aria-label={t("task:repositorySources")}
        data-testid="task-repository-source-filter"
        className={controlSizingClassName(
          "standard",
          sheet
            ? "absolute inset-0 w-full cursor-pointer opacity-0"
            : "block max-w-full cursor-pointer appearance-none truncate rounded-md border border-border/60 bg-muted/30 ps-2 pe-7 text-xs hover:bg-muted focus-visible:border-ring focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring/35",
        )}
      >
        <option value="">{t("task:allRepositorySources")}</option>
        <option value="local" data-testid="task-repository-source-local">
          {t("task:repositorySourceLocal")}
        </option>
        {providers.map((provider) => (
          <ProviderOption key={provider} provider={provider} />
        ))}
      </select>
      <IconChevronDown
        aria-hidden="true"
        className="pointer-events-none absolute end-2 top-1/2 size-3.5 -translate-y-1/2 text-muted-foreground"
      />
    </div>
  );
}

function ProviderOption({ provider }: { provider: RemoteRepositoryProvider }) {
  const label = useRemoteRepositoryProviderLabel(provider);
  return (
    <option value={provider} data-testid={`task-repository-source-${provider}`}>
      {label}
    </option>
  );
}

function RemoteSourceTab({
  provider,
  active,
  onClick,
}: {
  provider: RemoteRepositoryProvider;
  active: boolean;
  onClick: () => void;
}) {
  const label = useRemoteRepositoryProviderLabel(provider);
  return (
    <SourceTab
      active={active}
      label={label}
      icon={<RemoteRepositoryProviderIcon provider={provider} />}
      onClick={onClick}
      testId={`task-repository-source-${provider}`}
    />
  );
}

function SourceTab({
  active,
  label,
  icon,
  onClick,
  testId,
}: {
  active: boolean;
  label: string;
  icon?: React.ReactNode;
  onClick: () => void;
  testId: string;
}) {
  return (
    <button
      type="button"
      role="tab"
      aria-selected={active}
      onClick={onClick}
      data-testid={testId}
      className={cn(
        "inline-flex min-h-11 shrink-0 items-center justify-center gap-1.5 border-b-2 px-3 text-xs font-medium whitespace-nowrap cursor-pointer sm:min-h-9",
        active
          ? "border-primary text-foreground"
          : "border-transparent text-muted-foreground hover:bg-muted/60 hover:text-foreground",
      )}
    >
      {icon}
      {label}
    </button>
  );
}
