"use client";

import { memo } from "react";
import type { Message } from "@/lib/types/http";
import { RichBlocks } from "@/components/task/chat/messages/rich-blocks";
import { MessageActions } from "@/components/task/chat/messages/message-actions";
import { useChatTextMotion } from "../chat-motion";
import { MemoizedMarkdown } from "@/components/shared/memoized-markdown";
import { agentTaskReferenceComponents } from "./agent-task-reference-components";
import { MessageCommentSurface } from "./message-comment-surface";
import { ChatPrCards } from "./chat-pr-cards";
import { useMessageFavorite } from "@/hooks/domains/session/use-message-favorite";
import { cn } from "@/lib/utils";
import { useTranslation } from "react-i18next";
import { AssistantMarkdownContext } from "@/components/shared/assistant-markdown-context";
import { useAssistantSandboxReferences } from "./use-assistant-sandbox-references";

function assistantSandboxContent(showRaw: boolean, content: string | undefined): string {
  return showRaw ? "" : (content ?? "");
}

type AgentMessageContentProps = {
  comment: Message;
  showRaw: boolean;
  onToggleRaw: () => void;
  showRichBlocks?: boolean;
  worktreePath?: string;
  onOpenFile?: (path: string) => void;
  sessionId?: string | null;
  isTurnActive: boolean;
};

export const AgentMessageContent = memo(function AgentMessageContent({
  comment,
  showRaw,
  onToggleRaw,
  showRichBlocks,
  worktreePath,
  onOpenFile,
  sessionId,
  isTurnActive,
}: AgentMessageContentProps) {
  const { t } = useTranslation();
  const animateText = useChatTextMotion();
  const { isFavorite, toggleFavorite } = useMessageFavorite(comment.session_id, comment.id);
  const isProseMessage = !comment.type || comment.type === "message" || comment.type === "content";
  const { contextValue: assistantMarkdownContext } = useAssistantSandboxReferences(
    comment,
    assistantSandboxContent(showRaw, comment.content),
  );
  return (
    <div className="flex items-start gap-2 sm:gap-3 w-full group">
      <div
        data-testid="agent-message-highlight"
        className={cn(
          "flex-1 min-w-0 -mx-2 -my-1 rounded-lg px-2 py-1 transition-colors",
          isFavorite ? "bg-yellow-200/50 dark:bg-yellow-500/10" : "bg-transparent",
        )}
      >
        {showRaw ? (
          <>
            <pre className="whitespace-pre-wrap font-mono text-xs bg-muted/20 p-3 rounded-md">
              {comment.raw_content || comment.content || t("task:empty")}
            </pre>
            {isProseMessage ? (
              <ChatPrCards
                taskId={comment.task_id}
                source={comment.raw_content || comment.content || ""}
              />
            ) : null}
          </>
        ) : (
          <>
            <MessageCommentSurface
              message={comment}
              sessionId={sessionId}
              isTurnActive={isTurnActive}
            >
              <AssistantMarkdownContext.Provider value={assistantMarkdownContext}>
                <div className="markdown-body max-w-none">
                  <MemoizedMarkdown
                    components={agentTaskReferenceComponents}
                    animateText={animateText}
                    content={comment.content || t("task:empty")}
                    taskId={comment.task_id}
                    worktreePath={worktreePath}
                    onOpenFile={onOpenFile}
                  />
                </div>
              </AssistantMarkdownContext.Provider>
            </MessageCommentSurface>
            {isProseMessage ? (
              <ChatPrCards taskId={comment.task_id} source={comment.content || ""} />
            ) : null}
          </>
        )}
        {!showRaw && showRichBlocks ? <RichBlocks comment={comment} /> : null}
        <MessageActions
          message={comment}
          showCopy={true}
          showTimestamp={true}
          showRawToggle={true}
          showModel={true}
          showNavigation={false}
          isRawView={showRaw}
          onToggleRaw={onToggleRaw}
          isFavorite={isFavorite}
          onToggleFavorite={toggleFavorite}
        />
      </div>
    </div>
  );
});
