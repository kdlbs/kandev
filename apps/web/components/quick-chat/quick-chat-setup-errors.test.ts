import { describe, expect, it } from "vitest";
import type { TFunction } from "i18next";
import { ApiError } from "@/lib/api/client";
import { quickChatSetupErrorMessage } from "./quick-chat-setup-errors";

const t = ((key: string) => key) as TFunction;

function apiError(status: number, body: unknown, message = "request failed") {
  return new ApiError(message, status, body);
}

describe("quickChatSetupErrorMessage", () => {
  it("localizes the missing plugin executor profile rejection", () => {
    const error = apiError(400, {
      code: "quick_chat_executor_profile_missing",
      error_code: "quick_chat_creation_rejected",
    });
    expect(quickChatSetupErrorMessage(error, t)).toBe("chat:quickChatExecutorProfileMissing");
  });

  it("localizes the ambiguous plugin executor profile rejection", () => {
    const error = apiError(400, {
      code: "quick_chat_executor_profile_ambiguous",
      error_code: "quick_chat_creation_rejected",
    });
    expect(quickChatSetupErrorMessage(error, t)).toBe("chat:quickChatExecutorProfileAmbiguous");
  });

  it("localizes an unavailable executor rejection", () => {
    const error = apiError(400, {
      code: "quick_chat_executor_unavailable",
      error_code: "quick_chat_creation_rejected",
    });
    expect(quickChatSetupErrorMessage(error, t)).toBe("chat:quickChatExecutorUnavailable");
  });

  it("uses the server message for other client failures", () => {
    const error = apiError(
      400,
      { error_code: "quick_chat_creation_rejected" },
      "repository missing",
    );
    expect(quickChatSetupErrorMessage(error, t)).toBe("repository missing");
  });

  it("localizes invalid workspace source rejections without exposing the host path", () => {
    const hostPath = "/tmp/qcqa/remembered-folder";
    const error = apiError(
      400,
      { error_code: "quick_chat_creation_rejected" },
      `invalid workspace source: lstat ${hostPath}: no such file or directory`,
    );

    expect(quickChatSetupErrorMessage(error, t)).toBe("chat:quickChatInvalidWorkspaceSource");
    expect(quickChatSetupErrorMessage(error, t)).not.toContain(hostPath);
  });

  it("leaves retryable server failures without setup copy", () => {
    const error = apiError(503, { code: "quick_chat_executor_profile_lookup_failed" });
    expect(quickChatSetupErrorMessage(error, t)).toBeNull();
  });
});
