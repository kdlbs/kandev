"use client";

import { useCallback, useEffect, useMemo, useRef, useState, type RefObject } from "react";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@kandev/ui/select";
import { useTranslation } from "react-i18next";
import { useAppStore } from "@/components/state-provider";
import { ClarificationPanelSection } from "@/components/task/chat/clarification-panel-section";
import { useLateClarificationMessage } from "@/hooks/use-late-clarification-message";
import { useUnansweredTarget } from "@/hooks/domains/inbox/use-unanswered-target";
import { inboxMessages, itemContext, itemTitle } from "@/lib/needs-you-inbox/item-presentation";
import type { Message } from "@/lib/types/http";
import type { InboxItem } from "@/lib/types/inbox";
import { DisclosureAction, InboxItemFrame, ItemDetails } from "./inbox-item-frame";
import type { InboxItemRowProps } from "./inbox-item-frame";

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
          <SelectValue placeholder={t("needsYouInbox:targetSessionPlaceholder")} />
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
    <div className="mt-2 space-y-2 md:pl-6.5">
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

export function UnansweredRow({
  item,
  onChanged,
  allocationRef,
  navigation,
}: InboxItemRowProps<InboxItem> & { allocationRef?: RefObject<HTMLElement | null> }) {
  const { t } = useTranslation();
  const workspaceId = useAppStore((state) => state.workspaces.activeId);
  const messages = useMemo(() => inboxMessages(item), [item]);
  const [expanded, setExpanded] = useState(false);
  const [selectedSessionId, setSelectedSessionId] = useState<string | null>(item.session_id);
  const target = useUnansweredTarget(workspaceId, item.key, expanded);
  const rowRef = useRef<HTMLDivElement>(null);
  const headerRef = useRef<HTMLDivElement>(null);
  const reservedSiblingRefs = useMemo(() => [headerRef], []);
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

  const toggle = { expanded, onToggle: () => setExpanded((current) => !current) };

  return (
    <InboxItemFrame
      item={item}
      onChanged={onChanged}
      navigation={navigation}
      rootRef={rowRef}
      headerRef={headerRef}
      title={itemTitle(item, t)}
      details={<ItemDetails parts={itemContext(item, t)} since={item.since} />}
      toggle={toggle}
      mainAction={
        <DisclosureAction
          label={t("needsYouInbox:answerQuestion")}
          testId="inbox-unanswered-answer"
          {...toggle}
        />
      }
    >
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
    </InboxItemFrame>
  );
}
