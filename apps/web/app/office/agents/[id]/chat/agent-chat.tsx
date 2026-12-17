import { useLayoutEffect, useRef } from "react";
import { useTranslation } from "react-i18next";
import { IconArrowUp, IconMessageCircle } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import Link from "@/components/routing/app-link";
import { parseStrictRfc3339Timestamp } from "@/lib/utils/strict-timestamp";
import { hasScope, SCOPE } from "@/lib/types/team-access";
import { useAppStore } from "@/components/state-provider";
import { CommentRunActivityRow } from "@/components/task/simple/components/comment-run-activity-row";
import { MemoizedMarkdown } from "@/components/shared/memoized-markdown";
import { useAgentChat } from "@/hooks/domains/office/use-agent-chat";
import {
  agentChatPath,
  isOwnChatMessage,
  type ChatDelivery,
} from "@/lib/api/domains/office-agent-chat";
import {
  selectOfficeAgentProfile,
  selectOfficeProjects,
} from "@/lib/state/slices/office/selectors";
import { AgentAvatar } from "../../../components/agent-avatar";
import { useOfficeTopbar } from "../../../components/office-topbar-context";

export function AgentChatRoute({ agentId }: { agentId: string }) {
  const { t } = useTranslation();
  const agent = useAppStore((s) => selectOfficeAgentProfile(s, agentId));
  const canChat = useAppStore((s) =>
    hasScope(
      s.workspaces.items.find((w) => w.id === agent?.workspaceId)?.scopes,
      SCOPE.workspaceManage,
    ),
  );
  useOfficeTopbar(
    agent
      ? {
          title: agent.name,
          parents: [{ label: t("office:agents"), href: "/office/agents" }],
          icon: <AgentAvatar name={agent.name} role={agent.role} size="sm" />,
        }
      : null,
  );
  if (!agent) return <p className="p-4 text-muted-foreground">{t("office:agentNotFound")}</p>;
  if (!canChat) return <p className="p-4 text-muted-foreground">{t("office:chatAccessDenied")}</p>;
  return (
    <Conversation
      key={`${agent.workspaceId}/${agent.id}`}
      agentId={agent.id}
      path={agentChatPath(agent.workspaceId, agent.id)}
      name={agent.name}
      profileHref={`/office/agents/${agent.id}`}
    />
  );
}

const activityLabels = {
  thinking: "task:thinking",
  message: "plugins:managedChatMessageLabel",
  tool_call: "task:toolCall",
  tool_execute: "task:toolCall",
} as const;

function Delivery({
  agentId,
  state,
  onRetry,
  disabled,
}: {
  agentId: string;
  state?: ChatDelivery;
  onRetry: () => void;
  disabled: boolean;
}) {
  const { t } = useTranslation();
  if (!state)
    return (
      <Button
        type="button"
        size="sm"
        variant="outline"
        className="max-md:min-h-11 [@media(pointer:coarse)]:min-h-11"
        disabled={disabled}
        onClick={onRetry}
      >
        {t("office:retry")}
      </Button>
    );
  if (state.status === "paused" && state.outcome === "workspace_paused") {
    return (
      <div className="flex items-center gap-2 text-xs text-muted-foreground" role="status">
        {t("office:workspacePausedTitle")}
        <Button
          type="button"
          size="sm"
          variant="outline"
          className="max-md:min-h-11 [@media(pointer:coarse)]:min-h-11"
          disabled={disabled}
          onClick={onRetry}
        >
          {t("office:retry")}
        </Button>
      </div>
    );
  }
  if ((state.status === "claimed" || state.status === "running") && state.run_id) {
    return (
      <CommentRunActivityRow
        key={state.run_id}
        agentId={agentId}
        runId={state.run_id}
        status="claimed"
        turnActivity={
          state.activity && { at: state.activity.at, label: t(activityLabels[state.activity.kind]) }
        }
      />
    );
  }
  const labels: Record<string, string> = {
    queued: "chat:queued",
    claimed: "chat:queued",
    running: "task:working",
    failed: "office:failed",
    cancelled: "office:runStatusCancelled",
    finished: "task:completed",
  };
  const retryAt = state.status === "queued" ? parseStrictRfc3339Timestamp(state.retry_at) : null;
  return (
    <div className="text-xs text-muted-foreground" role="status">
      {retryAt !== null
        ? t("office:retryAtWhen", {
            when: new Date(Number(retryAt / BigInt(1_000_000))).toLocaleTimeString(),
          })
        : t(labels[state.status] ?? "office:runStatusReceived")}
      {state.error && (
        <details>
          <summary>{t("office:stepDetails")}</summary>
          {state.error}
        </details>
      )}
      {state.run_id && ["queued", "running", "failed"].includes(state.status) && (
        <Link
          href={`/office/agents/${agentId}/runs/${state.run_id}`}
          className="ml-2 underline underline-offset-2"
        >
          {t("office:agentRunActivity")}
        </Link>
      )}
    </div>
  );
}

function Conversation({
  agentId,
  path,
  name,
  profileHref,
}: {
  path: string;
  name: string;
  profileHref: string;
  agentId: string;
}) {
  const { t } = useTranslation();
  const projects = useAppStore(selectOfficeProjects).filter((p) => p.status !== "archived");
  const currentUserId = useAppStore((s) => s.auth.user?.id ?? "");
  const chat = useAgentChat(path, projects);
  const follow = useRef(true);
  const canReply = chat.history?.can_reply !== false;
  return (
    <section
      aria-label={`${name} · ${t("task:chat")}`}
      className="mx-auto flex h-[calc(100dvh-5rem)] w-full max-w-3xl flex-col px-4 pb-[max(.75rem,env(safe-area-inset-bottom))]"
    >
      <header className="flex items-center justify-between border-b py-2">
        <h1 className="flex items-center gap-2 text-sm font-medium">
          <IconMessageCircle size={16} />
          {t("task:chat")}
        </h1>
        {projects.length > 0 && (
          <select
            aria-label={t("office:project")}
            className="ml-auto mr-2 max-w-40 rounded-md border bg-background px-2 py-1 text-xs max-md:min-h-11 [@media(pointer:coarse)]:min-h-11"
            value={chat.projectId}
            onChange={(e) => chat.setProject(e.target.value)}
          >
            {projects.length > 1 && <option value="">{t("office:noProject")}</option>}
            {projects.map((p) => (
              <option key={p.id} value={p.id}>
                {p.name}
              </option>
            ))}
          </select>
        )}
        <Link
          href={profileHref}
          className="inline-flex items-center gap-2 rounded px-2 text-sm text-muted-foreground hover:text-foreground max-md:min-h-11 [@media(pointer:coarse)]:min-h-11"
        >
          {name}
        </Link>
      </header>
      <ConversationHistory
        chat={chat}
        name={name}
        agentId={agentId}
        currentUserId={currentUserId}
        follow={follow}
      />
      <ChatComposer chat={chat} canReply={canReply} follow={follow} />
    </section>
  );
}

function ChatComposer({
  chat,
  canReply,
  follow,
}: {
  chat: ReturnType<typeof useAgentChat>;
  canReply: boolean;
  follow: React.RefObject<boolean>;
}) {
  const { t } = useTranslation();
  return (
    <>
      {(chat.sendError || chat.tooLong) && (
        <p role="alert" className="mb-1 text-sm text-destructive">
          {t(chat.tooLong ? "office:chatMessageTooLong" : chat.sendError)}
        </p>
      )}
      {chat.history && !canReply && (
        <p role="status" className="mb-1 text-sm text-muted-foreground">
          {t("office:chatUnsupportedExecutor")}
        </p>
      )}
      <form
        className="flex items-end gap-2 rounded-lg border bg-background p-2 focus-within:ring-1 focus-within:ring-ring"
        onSubmit={(e) => {
          e.preventDefault();
          follow.current = true;
          void chat.send();
        }}
      >
        <textarea
          rows={2}
          value={chat.draft}
          disabled={!chat.history || !canReply || chat.sending}
          aria-label={t("office:sendAMessage")}
          placeholder={t("office:sendAMessage")}
          className="min-w-0 flex-1 resize-none bg-transparent p-1 text-sm outline-none"
          onChange={(e) => chat.setDraft(e.target.value)}
          onKeyDown={(e) => {
            if (e.key === "Enter" && !e.shiftKey && !e.nativeEvent.isComposing) {
              e.preventDefault();
              e.currentTarget.form?.requestSubmit();
            }
          }}
        />
        <Button
          type="submit"
          size="icon"
          aria-label={t("task:send")}
          disabled={
            !chat.history || !canReply || chat.sending || chat.tooLong || !chat.draft.trim()
          }
          className="max-md:min-h-11 [@media(pointer:coarse)]:min-h-11 max-md:min-w-11 [@media(pointer:coarse)]:min-w-11"
        >
          <IconArrowUp size={16} />
        </Button>
      </form>
    </>
  );
}

function ConversationHistory({
  chat,
  name,
  agentId,
  currentUserId,
  follow,
}: {
  chat: ReturnType<typeof useAgentChat>;
  name: string;
  agentId: string;
  currentUserId: string;
  follow: React.RefObject<boolean>;
}) {
  const { t } = useTranslation();
  const scroll = useRef<HTMLDivElement>(null);
  const lastId = chat.history?.messages.at(-1)?.id;
  useLayoutEffect(() => {
    if (follow.current && scroll.current) scroll.current.scrollTop = scroll.current.scrollHeight;
  }, [follow, lastId]);
  return (
    <>
      {chat.readError && (
        <p role="alert" className="text-sm text-destructive">
          {t("common:demoFailedToLoadMessages")}{" "}
          <Button
            size="sm"
            variant="ghost"
            className="max-md:min-h-11 [@media(pointer:coarse)]:min-h-11"
            onClick={() => void chat.refresh()}
          >
            {t("office:retry")}
          </Button>
        </p>
      )}
      <div
        ref={scroll}
        onScroll={(e) => {
          const el = e.currentTarget;
          follow.current = el.scrollHeight - el.scrollTop - el.clientHeight < 60;
        }}
        className="min-h-0 flex-1 overflow-y-auto py-4"
      >
        {!chat.history && !chat.readError && (
          <p className="text-sm text-muted-foreground">{t("common:loading")}</p>
        )}
        {chat.history?.before && (
          <Button
            size="sm"
            variant="ghost"
            className="max-md:min-h-11 [@media(pointer:coarse)]:min-h-11"
            disabled={chat.loadingOlder}
            onClick={() => void chat.older()}
          >
            {t("inboxHistory:loadMore")}
          </Button>
        )}
        {chat.history?.messages.length === 0 && (
          <p className="my-12 text-center text-sm text-muted-foreground">
            {t("plugins:managedChatEmptyConversation")}
          </p>
        )}
        <ol className="space-y-4">
          {chat.history?.messages.map((m) => {
            const isUserMessage = m.author_type === "user";
            const isOwnMessage = isOwnChatMessage(m, currentUserId);
            let authorLabel = name;
            if (isUserMessage) authorLabel = m.author_id || t("common:unknown");
            if (isOwnMessage) authorLabel = t("common:you");
            return (
              <li
                key={m.id}
                className={
                  isUserMessage
                    ? "ml-auto w-fit max-w-[90%] rounded-lg bg-muted px-3 py-2"
                    : "mr-auto max-w-full px-1"
                }
              >
                <span className="text-xs font-medium text-muted-foreground">{authorLabel}</span>
                <div className="markdown-body min-w-0 max-w-none break-words text-sm">
                  <MemoizedMarkdown content={m.body} />
                </div>
                {isUserMessage && isOwnMessage && (
                  <Delivery
                    agentId={agentId}
                    state={chat.history?.delivery[m.id]}
                    disabled={chat.sending}
                    onRetry={() => void chat.send(m.id)}
                  />
                )}
              </li>
            );
          })}
        </ol>
      </div>
    </>
  );
}
