import type { TFunction } from "i18next";
import { ApiError } from "@/lib/api/client";

const QUICK_CHAT_SETUP_ERROR_KEYS: Record<string, string> = {
  quick_chat_executor_profile_missing: "chat:quickChatExecutorProfileMissing",
  quick_chat_executor_profile_ambiguous: "chat:quickChatExecutorProfileAmbiguous",
  quick_chat_executor_unavailable: "chat:quickChatExecutorUnavailable",
};

function quickChatErrorCode(error: unknown): string | undefined {
  if (!(error instanceof ApiError) || !error.body || typeof error.body !== "object") {
    return undefined;
  }
  const code = (error.body as { code?: unknown }).code;
  return typeof code === "string" ? code : undefined;
}

/** Resolve a localized setup error for definite Quick Chat request failures. */
export function quickChatSetupErrorMessage(error: unknown, t: TFunction): string | null {
  const code = quickChatErrorCode(error);
  const key = code ? QUICK_CHAT_SETUP_ERROR_KEYS[code] : undefined;
  if (key) return t(key);
  if (
    error instanceof ApiError &&
    error.errorCode === "quick_chat_creation_rejected" &&
    /^invalid workspace source:/i.test(error.message)
  ) {
    return t("chat:quickChatInvalidWorkspaceSource");
  }
  return error instanceof ApiError && error.status >= 400 && error.status < 500
    ? error.message
    : null;
}
