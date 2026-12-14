import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { act, cleanup, renderHook } from "@testing-library/react";
import type { useAppStoreApi } from "@/components/state-provider";
import type { useTranslation } from "react-i18next";
import { createComment } from "@/lib/api/domains/office-api";
import { toast } from "@/lib/toast/sonner";
import { useOfficeAdvancedSend } from "./use-office-advanced-send";

vi.mock("@/lib/api/domains/office-api", () => ({ createComment: vi.fn() }));
vi.mock("@/lib/toast/sonner", () => ({ toast: { error: vi.fn() } }));

const createCommentMock = vi.mocked(createComment);
const t = ((key: string) => key) as ReturnType<typeof useTranslation>["t"];
const appStore = {
  getState: () => ({ taskSessions: { items: {} } }),
} as unknown as ReturnType<typeof useAppStoreApi>;

function renderSend() {
  return renderHook(() =>
    useOfficeAdvancedSend({
      taskId: "task-1",
      sessionId: null,
      assigneeAgentProfileId: "agent-1",
      appStore,
      t,
    }),
  );
}

beforeEach(() => {
  window.sessionStorage.clear();
  vi.clearAllMocks();
});

afterEach(() => cleanup());

describe("useOfficeAdvancedSend", () => {
  it("reuses the retained submission id after a remount", async () => {
    createCommentMock.mockRejectedValueOnce(new Error("response lost"));
    const first = renderSend();
    await act(async () => {
      await first.result.current({ message: "hello" });
    });
    const firstID = createCommentMock.mock.calls[0][1].client_submission_id;
    expect(firstID).toBeTruthy();
    first.unmount();

    createCommentMock.mockResolvedValueOnce({} as never);
    const second = renderSend();
    await act(async () => {
      await second.result.current({ message: "hello" });
    });
    expect(createCommentMock.mock.calls[1][1].client_submission_id).toBe(firstID);
  });

  it("falls back to generic delivery for attachments", async () => {
    const hook = renderSend();
    await act(async () => {
      const submitted = await hook.result.current({
        message: "hello",
        attachments: [{ name: "office-pasted.png" }],
      });
      expect(submitted).toBe("fallback");
    });
    expect(createCommentMock).not.toHaveBeenCalled();
  });

  it("rejects plan and preview references before sending", async () => {
    const hook = renderSend();
    await act(async () => {
      const submitted = await hook.result.current({
        message: "hello",
        planCommentRefs: [{ id: "plan-1" }],
        previewFeedbackRefs: [{ id: "preview-1" }],
      });
      expect(submitted).toBe(false);
    });
    expect(createCommentMock).not.toHaveBeenCalled();
    expect(toast.error).toHaveBeenCalledWith("office:advancedUnsupportedPayload");
  });
});
