import { ApiError } from "@/lib/api/client";
import { t } from "@/lib/i18n";
import { WebSocketRequestError } from "@/lib/ws/request-error";

const REPOSITORY_SELECTION_ERROR_KEYS: Record<string, string> = {
  repository_selection_invalid: "task:repositorySelectionInvalid",
  repository_selection_insecure_http: "task:repositorySelectionInsecureHTTP",
  repository_selection_not_found: "task:repositorySelectionNotFound",
  repository_selection_unavailable: "task:repositorySelectionUnavailable",
};

/** Stable server error code carried by an HTTP or WebSocket rejection. */
export function repositorySelectionErrorCode(error: unknown): string | undefined {
  if (error instanceof ApiError) return error.errorCode;
  if (error instanceof WebSocketRequestError) {
    return typeof error.details?.error_code === "string" ? error.details.error_code : undefined;
  }
  if (error && typeof error === "object" && "errorCode" in error) {
    const code = (error as { errorCode?: unknown }).errorCode;
    return typeof code === "string" ? code : undefined;
  }
  return undefined;
}

/** Localized repository-selection failure for a known server code. */
export function repositorySelectionMessageForCode(code: string | undefined): string | undefined {
  const key = code ? REPOSITORY_SELECTION_ERROR_KEYS[code] : undefined;
  return key ? t(key) : undefined;
}

/**
 * Localized repository-selection failure, or undefined when the error is not a
 * known selection code. Every rendered surface uses this one mapper so a new
 * server code cannot fall back to raw English backend copy.
 */
export function repositorySelectionErrorMessage(error: unknown): string | undefined {
  return repositorySelectionMessageForCode(repositorySelectionErrorCode(error));
}
