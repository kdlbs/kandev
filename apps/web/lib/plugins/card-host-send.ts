import { useCallback, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { useCardUserGestureGate } from "./card-user-gesture";
import { CardSendError, type CardSendResult } from "./chat-card-api";

export type CardSendHost = {
  isLive(): boolean;
  canSendToChat(): boolean;
  sendToChat(input: { text: string }): Promise<CardSendResult>;
};

export type CardSendAction = {
  run: (input: { text: string }) => Promise<boolean>;
  readonly pending: boolean;
  readonly error: string;
  readonly done: boolean;
};

const MAX_SEND_LENGTH = 2000;

function hasUserActivation(): boolean {
  if (typeof navigator === "undefined" || !("userActivation" in navigator)) return true;
  const activation = (navigator as Navigator & { userActivation?: { isActive: boolean } })
    .userActivation;
  return activation?.isActive ?? true;
}

function sendErrorMessage(reason: unknown, t: (key: string) => string): string {
  if (!(reason instanceof CardSendError)) {
    return t("chatCardSendError");
  }
  switch (reason.code) {
    case "sendNotAllowed":
      return t("chatCardSendPermissionRequired");
    case "chatGone":
      return t("chatCardSendChatGone");
    case "chatBusy":
      return t("chatCardSendChatBusy");
    case "rateLimited":
      return t("chatCardSendRateLimited");
    case "invalidMessage":
      return t("chatCardSendTextTooLong");
    default:
      return t("chatCardSendError");
  }
}

export function useCardSendToChat(context: CardSendHost): CardSendAction {
  const { t } = useTranslation("plugins");
  const gestureGate = useCardUserGestureGate();
  const [pending, setPending] = useState(false);
  const [error, setError] = useState("");
  const [done, setDone] = useState(false);
  const inFlight = useRef(false);

  const run = useCallback(
    async (input: { text: string }): Promise<boolean> => {
      if (inFlight.current) return false;
      if (!gestureGate?.consume() || !hasUserActivation()) {
        setError(t("chatCardTaskClickRequired"));
        setDone(false);
        return false;
      }
      if (!context.isLive()) {
        setError(t("chatCardSendRequiresLive"));
        setDone(false);
        return false;
      }
      if (!context.canSendToChat()) {
        setError(t("chatCardSendPermissionRequired"));
        setDone(false);
        return false;
      }
      const trimmed = input.text.trim();
      if (!trimmed) {
        setError(t("chatCardSendTextRequired"));
        setDone(false);
        return false;
      }
      if ([...trimmed].length > MAX_SEND_LENGTH) {
        setError(t("chatCardSendTextTooLong"));
        setDone(false);
        return false;
      }
      inFlight.current = true;
      setPending(true);
      setError("");
      setDone(false);
      try {
        await context.sendToChat({ text: trimmed });
        setDone(true);
        return true;
      } catch (reason) {
        setError(sendErrorMessage(reason, t));
        return false;
      } finally {
        inFlight.current = false;
        setPending(false);
      }
    },
    [context, gestureGate, t],
  );

  return { run, pending, error, done };
}
