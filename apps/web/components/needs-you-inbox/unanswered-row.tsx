"use client";

import { useCallback, useEffect, useMemo, useRef, useState, type RefObject } from "react";
import { IconChevronDown, IconChevronRight, IconMessageQuestion } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@kandev/ui/select";
import { useTranslation } from "react-i18next";
import { useAppStore } from "@/components/state-provider";
import { ClarificationPanelSection } from "@/components/task/chat/clarification-panel-section";
import { useLateClarificationMessage } from "@/hooks/use-late-clarification-message";
import { formatRelativeTime } from "@/lib/i18n/formats";
import { useUnansweredTarget } from "@/hooks/domains/inbox/use-unanswered-target";
import { rowPrimaryText, rowSecondaryText } from "@/lib/needs-you-inbox/row-presentation";
import type { ClarificationInboxBundle } from "@/lib/types/clarification-inbox";
import type { Message } from "@/lib/types/http";
import type { InboxItem } from "@/lib/types/inbox";
import type { InboxRowNavigation } from "./inbox-row";
import { ItemActions } from "./inbox-row-actions";

function itemMessages(item: InboxItem): Message[] {
  return Array.isArray(item.detail) ? (item.detail as Message[]) : [];
}

function clarificationBundle(item: InboxItem, messages: Message[]): ClarificationInboxBundle {
  return {
    pending_id: item.key,
    task_id: item.task_id,
    session_id: item.session_id,
    session_state: "COMPLETED",
    task_title: item.task_title,
    created_at: item.since,
    context: "",
    messages,
  };
}

function UnansweredTargetControls({
  target,
  selectedSessionId,
  disabled,
  onTargetChange,
}: {
  target: ReturnType<typeof useUnansweredTarget>;
  selectedSessionId: string | null;
  disabled: boolean;
  onTargetChange: (sessionId: string) => void;
}) {
  const { t } = useTranslation();
  if (target.status === "loading") {
    return (
      <p className="text-xs text-muted-foreground">{t("needsYouInbox:targetSessionLoading")}</p>
    );
  }
  if (target.status === "error") {
    return (
      <p className="text-xs text-destructive" role="alert">
        {t("needsYouInbox:targetSessionLoadFailed")}{" "}
        <button type="button" className="underline" onClick={() => void target.retry()}>
          {t("needsYouInbox:retry")}
        </button>
      </p>
    );
  }
  if (target.status !== "ready" || !target.info.originalSessionTerminal) return null;
  if (!target.info.sendToTaskSessionId) {
    return (
      <p className="text-xs text-destructive" role="alert">
        {t("needsYouInbox:targetSessionUnavailable")}
      </p>
    );
  }
  return (
    <label className="block max-w-sm space-y-1 text-xs text-muted-foreground">
      <span>{t("needsYouInbox:targetSessionPrompt")}</span>
      <Select value={selectedSessionId ?? ""} onValueChange={onTargetChange} disabled={disabled}>
        <SelectTrigger data-testid="inbox-unanswered-target">
          <SelectValue placeholder={t("needsYouInbox:targetSessionPrompt")} />
        </SelectTrigger>
        <SelectContent>
          <SelectItem value={target.info.sendToTaskSessionId}>
            {t("needsYouInbox:targetSessionCurrent")}
          </SelectItem>
        </SelectContent>
      </Select>
    </label>
  );
}

function UnansweredAnswerPanel({
  messages,
  target,
  selectedSessionId,
  lateAnswerState,
  onTargetChange,
  onLateAnswer,
  rowRef,
  allocationRef,
  reservedSiblingRefs,
}: {
  messages: Message[];
  target: ReturnType<typeof useUnansweredTarget>;
  selectedSessionId: string | null;
  lateAnswerState: ReturnType<typeof useLateClarificationMessage>["state"];
  onTargetChange: (sessionId: string) => void;
  onLateAnswer: Parameters<typeof ClarificationPanelSection>[0]["onLateAnswer"];
  rowRef: RefObject<HTMLElement | null>;
  allocationRef?: RefObject<HTMLElement | null>;
  reservedSiblingRefs: readonly RefObject<HTMLElement | null>[];
}) {
  const ready = target.status === "ready";
  return (
    <div className="space-y-2 px-3 pb-3 sm:px-4">
      <UnansweredTargetControls
        target={target}
        selectedSessionId={selectedSessionId}
        disabled={lateAnswerState.status !== "idle"}
        onTargetChange={onTargetChange}
      />
      {ready && (
        <ClarificationPanelSection
          pending
          mode="late"
          messages={messages}
          onResolved={() => undefined}
          onLateAnswer={onLateAnswer}
          lateAnswerState={lateAnswerState}
          shortcutScopeRef={rowRef}
          initialMaxHeightVh={50}
          allocationRef={allocationRef}
          anchorRef={rowRef}
          reservedSiblingRefs={reservedSiblingRefs}
        />
      )}
    </div>
  );
}

function UnansweredRowHeader({
  item,
  bundle,
  expanded,
  rowHeaderRef,
  onToggle,
  onAnswer,
  onChanged,
}: {
  item: InboxItem;
  bundle: ClarificationInboxBundle;
  expanded: boolean;
  rowHeaderRef: RefObject<HTMLDivElement | null>;
  onToggle: () => void;
  onAnswer: () => void;
  onChanged: () => void;
}) {
  const { t } = useTranslation();
  return (
    <div
      ref={rowHeaderRef}
      className="flex min-w-0 items-start gap-2 px-3 py-2.5 sm:items-center sm:gap-3 sm:px-4"
    >
      <span className="mt-1 flex h-8 w-8 shrink-0 items-center justify-center rounded-full bg-muted sm:mt-0">
        <IconMessageQuestion className="h-4 w-4 text-yellow-500" />
      </span>
      <button
        type="button"
        className="flex min-h-11 min-w-0 flex-1 items-center gap-3 text-left"
        onClick={onToggle}
        aria-expanded={expanded}
        data-testid="needs-you-inbox-row-toggle"
      >
        <span className="min-w-0 flex-1">
          <span className="block truncate text-sm font-medium">{item.task_title}</span>
          <span className="block truncate text-xs text-muted-foreground">
            {rowSecondaryText(bundle)} · {t("needsYouInbox:kind.unanswered")}
          </span>
        </span>
        {item.since && (
          <span
            className="hidden shrink-0 text-xs text-muted-foreground sm:inline"
            data-testid="inbox-row-age"
          >
            {formatRelativeTime(item.since)}
          </span>
        )}
        {expanded ? (
          <IconChevronDown className="h-4 w-4 shrink-0 text-muted-foreground" />
        ) : (
          <IconChevronRight className="h-4 w-4 shrink-0 text-muted-foreground" />
        )}
      </button>
      <Button
        type="button"
        variant="outline"
        className="min-h-11 cursor-pointer"
        onClick={onAnswer}
        data-testid="inbox-unanswered-answer"
        data-inbox-main-action=""
      >
        {t("needsYouInbox:answerQuestion")}
      </Button>
      <ItemActions item={item} hidden={false} onChanged={onChanged} />
    </div>
  );
}

export function UnansweredRow({
  item,
  onChanged,
  allocationRef,
  navigation,
}: {
  item: InboxItem;
  onChanged: () => void;
  allocationRef?: RefObject<HTMLElement | null>;
  navigation?: InboxRowNavigation;
}) {
  const { t } = useTranslation();
  const workspaceId = useAppStore((state) => state.workspaces.activeId);
  const messages = useMemo(() => itemMessages(item), [item]);
  const bundle = useMemo(() => clarificationBundle(item, messages), [item, messages]);
  const [expanded, setExpanded] = useState(false);
  const [selectedSessionId, setSelectedSessionId] = useState<string | null>(item.session_id);
  const target = useUnansweredTarget(workspaceId, item.key, expanded);
  const rowRef = useRef<HTMLDivElement>(null);
  const rowHeaderRef = useRef<HTMLDivElement>(null);
  const reservedSiblingRefs = useMemo(() => [rowHeaderRef], []);
  const lateAnswer = useLateClarificationMessage(messages[0], selectedSessionId ?? item.session_id);

  useEffect(() => {
    if (target.status !== "ready") return;
    setSelectedSessionId(target.info.originalSessionTerminal ? null : item.session_id);
  }, [item.session_id, target.info, target.status]);

  const sendLateAnswer = useCallback(
    async (snapshot: Parameters<typeof lateAnswer.send>[0]) => {
      if (target.status !== "ready") throw new Error(t("needsYouInbox:targetSessionLoadFailed"));
      if (
        target.info.originalSessionTerminal &&
        (!target.info.sendToTaskSessionId || selectedSessionId !== target.info.sendToTaskSessionId)
      ) {
        throw new Error(t("needsYouInbox:targetSessionUnavailable"));
      }
      const outcome = await lateAnswer.send(snapshot, { closeUnansweredPendingId: item.key });
      onChanged();
      return outcome;
    },
    [
      item.key,
      lateAnswer.send,
      onChanged,
      selectedSessionId,
      t,
      target.status,
      target.status === "ready" ? target.info : null,
    ],
  );

  const primaryText = rowPrimaryText(bundle, t("needsYouInbox:questionFromAgent"));

  return (
    <div
      ref={rowRef}
      {...(navigation
        ? {
            "data-inbox-row": "",
            "data-inbox-row-key": navigation.key,
            tabIndex: navigation.tabIndex,
          }
        : {})}
      className="focus-visible:outline focus-visible:outline-2 focus-visible:outline-ring focus-visible:outline-offset-[-2px]"
      data-testid="inbox-item-row"
      data-kind="unanswered"
      data-pending-id={item.key}
    >
      <UnansweredRowHeader
        item={item}
        bundle={bundle}
        expanded={expanded}
        rowHeaderRef={rowHeaderRef}
        onToggle={() => setExpanded((current) => !current)}
        onAnswer={() => setExpanded(true)}
        onChanged={onChanged}
      />
      <p className="px-3 pb-2 pl-14 text-xs text-muted-foreground sm:px-4 sm:pl-16">
        {primaryText}
      </p>
      {expanded && (
        <UnansweredAnswerPanel
          messages={messages}
          target={target}
          selectedSessionId={selectedSessionId}
          lateAnswerState={lateAnswer.state}
          onTargetChange={setSelectedSessionId}
          onLateAnswer={sendLateAnswer}
          rowRef={rowRef}
          allocationRef={allocationRef}
          reservedSiblingRefs={reservedSiblingRefs}
        />
      )}
    </div>
  );
}
