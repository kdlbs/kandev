"use client";

import { createContext, useContext, useMemo, type ComponentProps, type ReactNode } from "react";
import type { Components, ExtraProps } from "react-markdown";
import { Tooltip, TooltipContent, TooltipTrigger } from "@kandev/ui/tooltip";
import { Drawer, DrawerClose, DrawerContent, DrawerTitle, DrawerTrigger } from "@kandev/ui/drawer";
import { IconX, IconExternalLink, IconBrandGithub } from "@tabler/icons-react";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import { agentTaskReferenceLabel } from "@/lib/tasks/agent-task-reference";
import { parseChatGitHubPullRequestURL } from "@/components/task/task-github-pr-url";
import { markdownComponents } from "@/components/shared/markdown-components";
import {
  cacheableMarkdownComponents,
  MemoizedMarkdown,
} from "@/components/shared/memoized-markdown";
import { agentTaskReferenceComponents } from "./agent-task-reference-components";
import { useTranslation } from "react-i18next";
import { PRStatusGlyph } from "@/components/github/pr-status-glyph";
import { getDisplayChecksState, getPRCIState } from "@/components/github/pr-ci-state";
import { getPRStatusColor } from "@/components/github/pr-task-icon";
import { CHANGE_REQUEST_STATUS_COLORS } from "@/components/integrations/change-request-task-status-color";
import { useAppStore, useOptionalAppStoreApi } from "@/components/state-provider";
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

type ChatPRCardMetadata = ChatPRProviderMetadata & {
  checksState?: string;
  ciState?: PRCIState;
  statusColor?: string;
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
    statusColor: getPRStatusColor(pr),
  };
}

function mergeCardMetadata(
  taskPR: TaskPR | undefined,
  provider: ChatPRProviderMetadata | undefined,
): ChatPRCardMetadata | undefined {
  const fromTask = taskPR ? taskPRMetadata(taskPR) : undefined;
  if (!fromTask) {
    if (!provider) return undefined;
    return { title: provider.title, state: provider.state, draft: provider.draft };
  }
  return {
    title: fromTask.title || provider?.title,
    state: fromTask.state || provider?.state,
    draft: fromTask.draft ?? provider?.draft,
    checksState: fromTask.checksState,
    ciState: fromTask.ciState,
    statusColor: fromTask.statusColor,
  };
}

function terminalStateColor(state: string | undefined): string | null {
  switch (state?.toLowerCase()) {
    case "merged":
      return CHANGE_REQUEST_STATUS_COLORS.merged;
    case "closed":
      return CHANGE_REQUEST_STATUS_COLORS.danger;
    default:
      return null;
  }
}

function resolvedStatusColor(metadata: ChatPRCardMetadata | undefined): string {
  return (
    terminalStateColor(metadata?.state) ??
    metadata?.statusColor ??
    CHANGE_REQUEST_STATUS_COLORS.muted
  );
}

function stateBadgeClassName(state: string | undefined): string {
  const terminalColor = terminalStateColor(state);
  if (terminalColor === CHANGE_REQUEST_STATUS_COLORS.merged) {
    return "bg-purple-500/15 text-purple-700 dark:text-purple-300";
  }
  if (terminalColor === CHANGE_REQUEST_STATUS_COLORS.danger) {
    return "bg-red-500/15 text-red-700 dark:text-red-300";
  }
  return "bg-muted text-muted-foreground";
}

function checksAccentColorClassName(checksState: string | undefined): string | null {
  switch (checksState) {
    case "pending":
      return CHANGE_REQUEST_STATUS_COLORS.warning;
    case "success":
      return CHANGE_REQUEST_STATUS_COLORS.passing;
    case "failure":
      return CHANGE_REQUEST_STATUS_COLORS.danger;
    default:
      return null;
  }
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

type Mention = {
  reference: ChatPullRequestLink;
  metadata?: ChatPRCardMetadata;
  loading: boolean;
};

const EMPTY_MENTIONS: ReadonlyMap<string, Mention> = new Map();
const Mentions = createContext<ReadonlyMap<string, Mention>>(EMPTY_MENTIONS);

function ChatPrDetails({ loading, reference, metadata }: Mention) {
  const { t } = useTranslation();
  const stateKey = stateLabelKey(metadata);
  const checksKey = checksLabelKey(metadata?.checksState);
  const checksAccentColor = checksAccentColorClassName(metadata?.checksState);
  const stateLabel = stateKey ? t(stateKey) : null;
  const checksLabel = checksKey ? t(checksKey) : null;
  const title = metadata?.title;

  return (
    <div
      data-testid="chat-pr-details"
      className="grid min-w-0 gap-2 text-sm text-foreground [overflow-wrap:anywhere]"
    >
      <div className="flex items-start gap-1.5 font-medium">
        <IconBrandGithub className="mt-0.5 size-4 shrink-0" />
        <span data-testid="chat-pr-card-repository" className="min-w-0 break-words">
          {reference.owner}/{reference.repo}{" "}
          <span className="text-muted-foreground">#{reference.number}</span>
        </span>
      </div>
      {title ? (
        <div data-testid="chat-pr-card-title" className="font-semibold">
          {title}
        </div>
      ) : null}
      {loading && !title ? (
        <span className="text-muted-foreground">{t("github:taskPrDetailsLoading")}</span>
      ) : null}
      {stateLabel || checksLabel ? (
        <div className="flex flex-wrap items-center gap-2">
          {stateLabel ? (
            <span
              data-testid="chat-pr-card-state"
              className={cn(
                "inline-flex shrink-0 items-center rounded-full px-1.5 py-0.5 text-xs",
                stateBadgeClassName(metadata?.state),
              )}
            >
              {stateLabel}
            </span>
          ) : null}
          {checksLabel ? (
            <span
              data-testid="chat-pr-card-checks"
              className="inline-flex items-center gap-1 text-xs text-muted-foreground"
            >
              {checksAccentColor ? (
                <span
                  data-testid="chat-pr-card-checks-accent"
                  aria-hidden="true"
                  className={cn("size-1.5 shrink-0 rounded-full bg-current", checksAccentColor)}
                />
              ) : null}
              {checksLabel}
            </span>
          ) : null}
        </div>
      ) : null}
    </div>
  );
}

function ChatPrMention({
  mention,
  href,
  prefix,
}: {
  mention: Mention;
  href: string;
  prefix: ReactNode;
}) {
  const { t } = useTranslation();
  const { isMobile, isFinePointer } = useResponsiveBreakpoint();
  const touch = isMobile || !isFinePointer;
  const { reference, metadata } = mention;
  const name = `${reference.owner}/${reference.repo} #${reference.number}`;
  const content = (
    <>
      {prefix ? <>{prefix} </> : null}
      <span
        data-testid="chat-pr-chip"
        className="inline-flex h-6 items-center gap-1 whitespace-nowrap rounded-md border border-foreground/15 bg-foreground/5 px-1.5 align-middle text-[0.88em] font-semibold text-foreground group-hover/pr:bg-foreground/10"
      >
        <PRStatusGlyph
          colorClassName={resolvedStatusColor(metadata)}
          ciState={metadata?.ciState ?? "none"}
          className="w-4 shrink-0"
        />
        <span
          data-testid="chat-pr-card-number"
          className="tabular-nums leading-none [text-box:trim-both_cap_alphabetic]"
        >
          #{reference.number}
        </span>
      </span>
    </>
  );
  const trigger = {
    "data-testid": "chat-pr-card",
    "data-pr-identity": reference.identity,
    className: cn(
      "group/pr cursor-pointer rounded-md text-inherit! no-underline! focus-visible:outline-2 focus-visible:outline-ring",
      touch && "inline-flex min-h-11 items-center align-middle",
    ),
    "aria-label": name,
  };
  const link = { href, target: "_blank", rel: "noopener noreferrer" };
  if (touch) {
    return (
      <Drawer>
        <DrawerTrigger asChild>
          <button type="button" {...trigger}>
            {content}
          </button>
        </DrawerTrigger>
        <DrawerContent aria-describedby={undefined}>
          <DrawerTitle className="sr-only">{name}</DrawerTitle>
          <DrawerClose
            aria-label={t("common:close")}
            className="absolute right-2 top-2 grid size-11 cursor-pointer place-items-center"
          >
            <IconX className="size-4" />
          </DrawerClose>
          <div className="min-h-0 overflow-y-auto p-4 pr-12">
            <ChatPrDetails {...mention} />
          </div>
          <a
            {...link}
            className="m-3 flex min-h-11 items-center justify-center gap-2 rounded-md bg-primary px-3 text-sm font-medium text-primary-foreground"
          >
            {t("task:openPROnGitHub")}
            <IconExternalLink className="size-4" />
          </a>
        </DrawerContent>
      </Drawer>
    );
  }
  return (
    <Tooltip delayDuration={200}>
      <TooltipTrigger asChild>
        <a {...link} {...trigger}>
          {content}
        </a>
      </TooltipTrigger>
      <TooltipContent
        sideOffset={6}
        className="w-[22rem] max-w-[calc(100vw-2rem)] p-3 shadow-md motion-reduce:animate-none"
      >
        <ChatPrDetails {...mention} />
      </TooltipContent>
    </Tooltip>
  );
}

function withPrMentions(base: Components): Components {
  const Anchor = typeof base.a === "function" ? base.a : markdownComponents.a;
  function ChatAnchor(props: ComponentProps<"a"> & ExtraProps) {
    const mentions = useContext(Mentions);
    const { href, node, children } = props;
    const pr = href && parseChatGitHubPullRequestURL(href);
    const mention = pr && mentions.get(chatPullRequestIdentity(pr.owner, pr.repo, pr.number));
    if (!mention || !href) return <Anchor {...props} />;
    const label = node && agentTaskReferenceLabel(node.children)?.trim();
    const number = label?.match(/^(?:pr\s*)?#(\d+)$/i);
    const plain = label === href || Number(number?.[1]) === mention.reference.number;
    return <ChatPrMention mention={mention} href={href} prefix={plain ? null : children} />;
  }
  return { ...base, a: ChatAnchor };
}

const agentComponents = cacheableMarkdownComponents(withPrMentions(agentTaskReferenceComponents));
const userComponents = cacheableMarkdownComponents(withPrMentions(markdownComponents));

function ChatPrStoreProvider({
  taskId,
  references,
  children,
}: {
  taskId: string | null;
  references: readonly ChatPullRequestLink[];
  children: ReactNode;
}) {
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

  const mentions = new Map<string, Mention>();
  const pending = new Set(lookupTargets.map((target) => target.identity));
  for (const reference of references) {
    const { identity } = reference;
    const provider = pending.has(identity) ? providerMetadata[identity] : undefined;
    mentions.set(identity, {
      reference,
      metadata: mergeCardMetadata(taskPRByIdentity.get(identity), provider),
      loading: pending.has(identity) && !provider,
    });
  }
  return <Mentions.Provider value={mentions}>{children}</Mentions.Provider>;
}

function ChatPrProvider({
  taskId,
  references,
  children,
}: {
  taskId: string | null;
  references: readonly ChatPullRequestLink[];
  children: ReactNode;
}) {
  const store = useOptionalAppStoreApi();
  if (!store) {
    return <Mentions.Provider value={EMPTY_MENTIONS}>{children}</Mentions.Provider>;
  }
  return (
    <ChatPrStoreProvider taskId={taskId} references={references}>
      {children}
    </ChatPrStoreProvider>
  );
}

export function ChatPrMarkdown({ components, ...props }: ComponentProps<typeof MemoizedMarkdown>) {
  const references = useMemo(() => extractChatPullRequestLinks(props.content), [props.content]);
  const enhanced = useMemo(() => {
    if (!components) return userComponents;
    if (components === agentTaskReferenceComponents) return agentComponents;
    return withPrMentions(components);
  }, [components]);
  return (
    <ChatPrProvider taskId={props.taskId ?? null} references={references}>
      <MemoizedMarkdown {...props} components={enhanced} />
    </ChatPrProvider>
  );
}
