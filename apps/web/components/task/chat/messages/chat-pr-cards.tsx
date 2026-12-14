"use client";

import { useMemo } from "react";
import { useTranslation } from "react-i18next";
import { PRStatusGlyph } from "@/components/github/pr-status-glyph";
import { getDisplayChecksState, getPRCIState } from "@/components/github/pr-ci-state";
import { useAppStore } from "@/components/state-provider";
import { getTaskPRsForCurrentWorkspace } from "@/hooks/domains/github/use-task-pr-tooltip-hydration";
import { useScopedTaskPRResult } from "@/hooks/domains/github/scoped-task-pr-context";
import {
  useEmbeddedTaskWorkspace,
  useTaskWorkspaceId,
} from "@/components/task/task-workspace-context";
import { stateReadScopeIdentity } from "@/lib/state/shared-resource-reads";
import { normalizeGitHubHost, PUBLIC_GITHUB_HOST } from "@/lib/github/host";
import type { PRCIState, TaskPR } from "@/lib/types/github";
import { cn } from "@/lib/utils";
import {
  chatPullRequestIdentity,
  extractChatPullRequestLinks,
  type ChatPullRequestLink,
} from "./chat-pr-links";
import {
  isKnownPublicGitHubRepository,
  publicGitHubRepositoryAccessKey,
  useChatPRProviderMetadata,
  type ChatPRLookupTarget,
  type ChatPRProviderMetadata,
} from "./chat-pr-card-lookup";

type ChatPrCardsProps = {
  taskId: string | null | undefined;
  source: string;
  className?: string;
};

type ChatPRCardMetadata = ChatPRProviderMetadata & {
  checksState?: string;
  ciState?: PRCIState;
};

const EMPTY_TASK_PRS: TaskPR[] = [];
const EMPTY_LOOKUP_TARGETS: ChatPRLookupTarget[] = [];

function taskPRHasPublicHostIdentity(pr: TaskPR): boolean {
  let configuredHost: string | null = null;
  const rawConfiguredHost = pr.github_host?.trim();
  if (rawConfiguredHost) {
    configuredHost = normalizeGitHubHost(rawConfiguredHost);
    if (configuredHost !== PUBLIC_GITHUB_HOST) return false;
  }
  const rawURL = pr.pr_url?.trim();
  if (rawURL) {
    try {
      const url = new URL(rawURL);
      if (url.username || url.password) return false;
      const urlHost = normalizeGitHubHost(url.origin);
      if (urlHost !== PUBLIC_GITHUB_HOST) return false;
      if (configuredHost && configuredHost !== urlHost) return false;
      return true;
    } catch {
      return false;
    }
  }
  return configuredHost === PUBLIC_GITHUB_HOST;
}

function mapTaskPRsByIdentity(
  taskPRs: readonly TaskPR[],
  taskId: string | null,
  workspaceId: string | null,
): Map<string, TaskPR> {
  const byIdentity = new Map<string, TaskPR>();
  if (!taskId || !workspaceId) return byIdentity;
  for (const pr of taskPRs) {
    if (!pr || pr.task_id !== taskId || pr.workspace_id !== workspaceId) continue;
    if (!taskPRHasPublicHostIdentity(pr)) continue;
    const identity = chatPullRequestIdentity(pr.owner, pr.repo, pr.pr_number);
    if (!byIdentity.has(identity)) byIdentity.set(identity, pr);
  }
  return byIdentity;
}

function taskPRMetadata(pr: TaskPR): ChatPRCardMetadata {
  const checksState = getDisplayChecksState(pr) || pr.checks_state || undefined;
  return {
    title: pr.pr_title?.trim() || undefined,
    state: pr.state || undefined,
    draft: typeof pr.is_draft === "boolean" ? pr.is_draft : undefined,
    checksState,
    ciState: getPRCIState(pr),
  };
}

function mergeCardMetadata(
  taskPR: TaskPR | undefined,
  provider: ChatPRProviderMetadata | undefined,
): ChatPRCardMetadata | undefined {
  if (!taskPR && !provider) return undefined;
  const fromTask = taskPR ? taskPRMetadata(taskPR) : undefined;
  return {
    title: fromTask?.title || provider?.title,
    state: fromTask?.state || provider?.state,
    draft: fromTask?.draft ?? provider?.draft,
    checksState: fromTask?.checksState,
    ciState: fromTask?.ciState,
  };
}

function stateLabelKey(metadata: ChatPRCardMetadata | undefined): string | null {
  const state = metadata?.state?.toLowerCase();
  if ((metadata?.draft || state === "draft") && (!state || state === "open" || state === "draft")) {
    return "github:draft";
  }
  switch (state) {
    case "open":
      return "common:open";
    case "closed":
      return "github:closed";
    case "merged":
      return "github:merged";
    default:
      return null;
  }
}

function checksLabelKey(checksState: string | undefined): string | null {
  switch (checksState) {
    case "success":
      return "github:checksPassed";
    case "failure":
      return "github:checksFailed";
    case "pending":
      return "github:checksRunning";
    case "unstable":
      return "github:checksNotSuccessful";
    default:
      return null;
  }
}

function taskPRHasDisplayMetadata(pr: TaskPR): boolean {
  const metadata = taskPRMetadata(pr);
  if (!metadata.title || !stateLabelKey(metadata)) return false;
  const state = metadata.state?.toLowerCase();
  if ((!state || state === "open") && metadata.draft === undefined) return false;
  return true;
}

function ChatPrCard({
  reference,
  metadata,
}: {
  reference: ChatPullRequestLink;
  metadata: ChatPRCardMetadata | undefined;
}) {
  const { t } = useTranslation();
  const stateKey = stateLabelKey(metadata);
  const checksKey = checksLabelKey(metadata?.checksState);
  const stateLabel = stateKey ? t(stateKey) : null;
  const checksLabel = checksKey ? t(checksKey) : null;
  const title = metadata?.title?.trim();

  return (
    <a
      href={reference.url}
      target="_blank"
      rel="noopener noreferrer"
      data-testid="chat-pr-card"
      data-pr-identity={reference.identity}
      className="group flex min-h-11 w-full min-w-0 max-w-full cursor-pointer flex-col gap-1 rounded-md border border-border bg-background/60 px-3 py-2 text-left text-xs no-underline transition-colors hover:bg-muted/60 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-1"
    >
      <span className="flex min-w-0 items-start gap-2">
        <PRStatusGlyph
          ciState={metadata?.ciState ?? "none"}
          size="task"
          className="mt-0.5 shrink-0"
        />
        <span className="flex min-w-0 flex-1 flex-wrap items-center gap-x-2 gap-y-0.5">
          <span
            data-testid="chat-pr-card-repository"
            className="min-w-0 break-words font-medium text-foreground [overflow-wrap:anywhere]"
          >
            {reference.owner}/{reference.repo}
          </span>
          <span
            data-testid="chat-pr-card-number"
            className="shrink-0 font-semibold tabular-nums text-foreground"
          >
            #{reference.number}
          </span>
          {stateLabel ? (
            <span
              data-testid="chat-pr-card-state"
              className="inline-flex shrink-0 items-center rounded-full bg-muted px-1.5 py-0.5 text-[10px] text-muted-foreground"
            >
              {stateLabel}
            </span>
          ) : null}
          {checksLabel ? (
            <span data-testid="chat-pr-card-checks" className="text-[10px] text-muted-foreground">
              {checksLabel}
            </span>
          ) : null}
        </span>
      </span>
      {title ? (
        <span
          data-testid="chat-pr-card-title"
          className="min-w-0 break-words pl-[22px] text-[11px] leading-snug text-muted-foreground [overflow-wrap:anywhere]"
        >
          {title}
        </span>
      ) : null}
    </a>
  );
}

function ChatPrCardList({
  taskId,
  references,
  className,
}: {
  taskId: string | null;
  references: readonly ChatPullRequestLink[];
  className?: string;
}) {
  const { t } = useTranslation();
  const scoped = useScopedTaskPRResult(taskId);
  const taskWorkspaceId = useTaskWorkspaceId(taskId);
  const embedded = useEmbeddedTaskWorkspace();
  const workspaceId = taskId ? taskWorkspaceId : null;
  const requireActiveWorkspace = embedded?.taskId !== taskId;
  const scopeIdentity = useAppStore(stateReadScopeIdentity);
  const storeTaskPRs = useAppStore((state) =>
    !scoped && workspaceId && taskId ? getTaskPRsForCurrentWorkspace(state, taskId) : null,
  );
  const taskPRs = scoped ? scoped.prs : (storeTaskPRs ?? EMPTY_TASK_PRS);
  const repositories = useAppStore((state) =>
    workspaceId ? state.repositories.itemsByWorkspaceId[workspaceId] : undefined,
  );
  const taskPRByIdentity = useMemo(
    () => mapTaskPRsByIdentity(taskPRs, taskId, workspaceId),
    [taskId, taskPRs, workspaceId],
  );
  const repositoryAccessKey = useMemo(
    () => publicGitHubRepositoryAccessKey(repositories),
    [repositories],
  );
  const lookupTargets = useMemo(() => {
    if (!workspaceId) return EMPTY_LOOKUP_TARGETS;
    const targets: ChatPRLookupTarget[] = [];
    for (const reference of references) {
      const taskPR = taskPRByIdentity.get(reference.identity);
      if (taskPR && taskPRHasDisplayMetadata(taskPR)) continue;
      if (!isKnownPublicGitHubRepository(repositories, reference.owner, reference.repo)) {
        continue;
      }
      targets.push({
        identity: reference.identity,
        owner: reference.owner,
        repo: reference.repo,
        number: reference.number,
      });
    }
    return targets;
  }, [references, repositories, taskPRByIdentity, workspaceId]);
  const providerMetadata = useChatPRProviderMetadata({
    workspaceId,
    taskId,
    scopeIdentity,
    requireActiveWorkspace,
    accessKey: repositoryAccessKey,
    targets: lookupTargets,
  });

  return (
    <div
      data-testid="chat-pr-cards"
      role="group"
      aria-label={t("github:pullRequests")}
      className={cn("mt-2 flex min-w-0 max-w-full flex-col gap-1.5", className)}
    >
      {references.map((reference) => {
        const provider = isKnownPublicGitHubRepository(
          repositories,
          reference.owner,
          reference.repo,
        )
          ? providerMetadata[reference.identity]
          : undefined;
        return (
          <ChatPrCard
            key={reference.identity}
            reference={reference}
            metadata={mergeCardMetadata(taskPRByIdentity.get(reference.identity), provider)}
          />
        );
      })}
    </div>
  );
}

export function ChatPrCards({ taskId, source, className }: ChatPrCardsProps) {
  const references = useMemo(() => extractChatPullRequestLinks(source), [source]);
  if (references.length === 0) return null;
  return <ChatPrCardList taskId={taskId ?? null} references={references} className={className} />;
}
