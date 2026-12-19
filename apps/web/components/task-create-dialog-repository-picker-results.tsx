import { remoteRepositorySelectionIdentity } from "./task-create-dialog-remote-repo-identity";
import { AlreadyAddedMarker } from "@/components/picker-controls";
import { Button } from "@kandev/ui/button";
import { Spinner } from "@kandev/ui/spinner";
import type {
  RemoteRepository,
  RemoteRepositorySourceError,
} from "@/hooks/domains/integrations/use-remote-repositories";
import type { LocalRepositoryChoice } from "@/components/task-create-dialog-repository-picker";
import type { RepositoryCloneSourceState } from "@/hooks/domains/repositories/use-repository-clone-source";
import type { RepositoryPickerChoice } from "@/components/task-create-dialog-repository-picker-ranking";
import { IconDeviceDesktop } from "@tabler/icons-react";
import {
  RemoteRepositoryProviderIcon,
  useRemoteRepositoryProviderLabel,
} from "@/components/task-create-dialog-remote-repo-provider-tabs";
import { cn } from "@/lib/utils";
import { useTranslation } from "react-i18next";

export type RepositoryPickerLocalChoice = {
  key: string;
  label: string;
  path: string;
  choice: LocalRepositoryChoice;
  alreadyAdded?: boolean;
};

export function LocalChoiceList({
  choices,
  cloneSourceStates,
  remoteOriginMode = false,
  onSelect,
}: {
  choices: RepositoryPickerLocalChoice[];
  cloneSourceStates: Record<string, RepositoryCloneSourceState>;
  remoteOriginMode?: boolean;
  onSelect: (choice: LocalRepositoryChoice) => void;
}) {
  const { t } = useTranslation();
  if (choices.length === 0) {
    return <EmptyPickerMessage message={t("task:noRepositoriesFound")} />;
  }
  return (
    <div>
      {choices.map((choice) => (
        <LocalChoiceButton
          key={choice.key}
          choice={choice}
          state={cloneSourceStates[choice.key]}
          remoteOriginMode={remoteOriginMode}
          onSelect={onSelect}
        />
      ))}
    </div>
  );
}

function LocalChoiceButton({
  choice,
  state,
  remoteOriginMode,
  onSelect,
}: {
  choice: RepositoryPickerLocalChoice;
  state?: RepositoryCloneSourceState;
  remoteOriginMode: boolean;
  onSelect: (choice: LocalRepositoryChoice) => void;
}) {
  const { t } = useTranslation();
  const disabled = remoteOriginMode && state?.status !== "ready";
  const cloneSource = state?.status === "ready" ? state.result : undefined;
  const selectedChoice = cloneSource
    ? {
        ...choice.choice,
        defaultBranch: cloneSource.default_branch || choice.choice.defaultBranch,
        checkoutSource: "remote_origin" as const,
        expectedOrigin: cloneSource.origin,
        remoteBranches: cloneSource.branches,
      }
    : choice.choice;
  return (
    <button
      type="button"
      disabled={disabled}
      onClick={() => onSelect(selectedChoice)}
      data-testid="task-repository-local-option"
      className={cn(
        "flex min-h-11 w-full items-center justify-between gap-2 rounded-sm px-2 py-1.5 text-left text-xs sm:min-h-8 [@media(pointer:coarse)]:!min-h-11",
        disabled ? "cursor-not-allowed opacity-50" : "cursor-pointer hover:bg-muted",
      )}
    >
      <IconDeviceDesktop className="size-4 shrink-0 text-muted-foreground" />
      <span className="flex min-w-0 flex-1 flex-col">
        <span className="truncate">{choice.label}</span>
        {localChoiceDescription(t, choice, state, remoteOriginMode)}
      </span>
      <span className="text-[11px] text-muted-foreground">{t("task:repositorySourceLocal")}</span>
      {choice.alreadyAdded ? <AlreadyAddedMarker /> : null}
    </button>
  );
}

function localChoiceDescription(
  t: (key: string) => string,
  choice: RepositoryPickerLocalChoice,
  state: RepositoryCloneSourceState | undefined,
  remoteOriginMode: boolean,
) {
  if (remoteOriginMode) {
    return (
      <span className="truncate text-[10px] text-muted-foreground">
        {cloneSourceStatusLabel(t, state)}
      </span>
    );
  }
  if (!choice.path) return null;
  return <span className="truncate text-[10px] text-muted-foreground">{choice.path}</span>;
}

function cloneSourceStatusLabel(
  t: (key: string) => string,
  state: RepositoryCloneSourceState | undefined,
): string {
  if (state?.status === "checking") return t("task:checkingRepositoryOrigin");
  if (state?.status === "ready") return t("task:cloneFromRemote");
  return t("task:noUsableRepositoryOrigin");
}

export function RemoteChoiceList({
  repositories,
  loading,
  error,
  onPick,
  onRetry,
}: {
  repositories: RemoteRepository[];
  loading: boolean;
  error?: Error;
  onPick: (repository: RemoteRepository) => void;
  onRetry: () => void;
}) {
  const { t } = useTranslation();
  if (loading && repositories.length === 0) {
    return (
      <div
        role="status"
        className="flex items-center gap-2 px-2 py-3 text-xs text-muted-foreground"
      >
        <Spinner className="size-3" aria-hidden="true" />
        <span>{t("task:loadingRepositories")}</span>
      </div>
    );
  }
  if (error) return <SourceError error={error} onRetry={onRetry} />;
  if (repositories.length === 0) {
    return <EmptyPickerMessage message={t("task:noRepositoriesFound")} />;
  }
  return (
    <div>
      {repositories.map((repository) => (
        <RemoteChoiceButton
          key={remoteRepositorySelectionIdentity(repository)}
          repository={repository}
          onPick={onPick}
        />
      ))}
    </div>
  );
}

export function UnifiedChoiceList({
  choices,
  cloneSourceStates,
  remoteOriginMode = false,
  loading,
  error,
  onSelectLocal,
  onSelectRemote,
  onRetry,
}: {
  choices: RepositoryPickerChoice[];
  cloneSourceStates: Record<string, RepositoryCloneSourceState>;
  remoteOriginMode?: boolean;
  loading: boolean;
  error?: Error;
  onSelectLocal: (choice: LocalRepositoryChoice) => void;
  onSelectRemote: (repository: RemoteRepository) => void;
  onRetry: () => void;
}) {
  const { t } = useTranslation();
  const hasRemoteChoices = choices.some((choice) => choice.kind === "remote");
  if (error) return <SourceError error={error} onRetry={onRetry} />;
  if (choices.length === 0 && loading) {
    return (
      <div
        role="status"
        className="flex items-center gap-2 px-2 py-3 text-xs text-muted-foreground"
      >
        <Spinner className="size-3" aria-hidden="true" />
        <span>{t("task:loadingRepositories")}</span>
      </div>
    );
  }
  if (choices.length === 0) return <EmptyPickerMessage message={t("task:noRepositoriesFound")} />;
  return (
    <div>
      {choices.map((choice) =>
        choice.kind === "local" ? (
          <LocalChoiceButton
            key={choice.key}
            choice={choice}
            state={cloneSourceStates[choice.key]}
            remoteOriginMode={remoteOriginMode}
            onSelect={onSelectLocal}
          />
        ) : (
          <RemoteChoiceButton
            key={remoteRepositorySelectionIdentity(choice.repository)}
            repository={choice.repository}
            onPick={onSelectRemote}
          />
        ),
      )}
      {loading && !hasRemoteChoices ? (
        <div
          role="status"
          className="flex items-center gap-2 px-2 py-3 text-xs text-muted-foreground"
        >
          <Spinner className="size-3" aria-hidden="true" />
          <span>{t("task:loadingRepositories")}</span>
        </div>
      ) : null}
    </div>
  );
}

function RemoteChoiceButton({
  repository,
  onPick,
}: {
  repository: RemoteRepository;
  onPick: (repository: RemoteRepository) => void;
}) {
  return (
    <button
      type="button"
      onClick={() => onPick(repository)}
      data-testid="task-repository-remote-option"
      className="flex min-h-11 w-full items-center gap-2 rounded-sm px-2 py-1.5 text-left text-xs hover:bg-muted cursor-pointer sm:min-h-8 [@media(pointer:coarse)]:!min-h-11"
    >
      <RemoteRepositoryProviderIcon provider={repository.provider} />
      <RemoteChoiceDetails repository={repository} />
    </button>
  );
}

function RemoteChoiceDetails({ repository }: { repository: RemoteRepository }) {
  const label = useRemoteRepositoryProviderLabel(repository.provider);
  const host = repository.providerHost || URL.parse(repository.url)?.host;
  return (
    <>
      <span className="flex min-w-0 flex-1 flex-col">
        <span className="truncate">{repository.fullName}</span>
        {host && <span className="truncate text-[10px] text-muted-foreground">{host}</span>}
      </span>
      <span className="max-w-[35%] truncate text-[11px] text-muted-foreground">{label}</span>
    </>
  );
}

function EmptyPickerMessage({ message }: { message: string }) {
  return <div className="px-2 py-3 text-xs text-muted-foreground">{message}</div>;
}

export function SourceErrors({
  errors,
  providers,
  onRetry,
}: {
  errors?: RemoteRepositorySourceError[];
  providers: string[];
  onRetry: () => void;
}) {
  return errors
    ?.filter((entry) => providers.includes(entry.provider))
    .map((entry) => <SourceError key={entry.provider} error={entry.error} onRetry={onRetry} />);
}

function SourceError({ error, onRetry }: { error: Error; onRetry: () => void }) {
  const { t } = useTranslation();
  return (
    <div
      className="flex items-center justify-between gap-2 px-2 py-3 text-xs text-destructive"
      role="alert"
    >
      <span className="min-w-0 break-words">
        {t("task:couldNotLoadRepositories", { message: error.message })}
      </span>
      <Button
        type="button"
        variant="outline"
        onClick={onRetry}
        className="min-h-11 shrink-0 cursor-pointer sm:min-h-8 [@media(pointer:coarse)]:!min-h-11"
      >
        {t("task:retry")}
      </Button>
    </div>
  );
}

export function resultOptions(container: HTMLElement | null): HTMLElement[] {
  return Array.from(container?.querySelectorAll<HTMLElement>("button:not(:disabled)") ?? []);
}

/** ArrowUp/ArrowDown rove focus between result options; ArrowUp from the first returns to search. */
export function moveResultFocus(
  event: React.KeyboardEvent,
  container: HTMLElement | null,
  input: HTMLElement | null,
) {
  if (event.key !== "ArrowDown" && event.key !== "ArrowUp") return;
  const options = resultOptions(container);
  const index = options.indexOf(document.activeElement as HTMLElement);
  if (index < 0) return;
  event.preventDefault();
  if (event.key === "ArrowDown") options[Math.min(index + 1, options.length - 1)]?.focus();
  else if (index === 0) input?.focus();
  else options[index - 1]?.focus();
}
