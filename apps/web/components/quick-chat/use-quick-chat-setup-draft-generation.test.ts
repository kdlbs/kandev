import { act, renderHook } from "@testing-library/react";
import { beforeEach, expect, it, vi } from "vitest";

const deleteAttachment = vi.hoisted(() => vi.fn());

vi.mock("@/lib/api/domains/attachment-api", () => ({
  deleteAttachment: (...args: unknown[]) => deleteAttachment(...args),
}));

import { useQuickChatSetupDraft } from "./use-quick-chat-setup-draft";

const WORKSPACE_ID = "workspace-1";
const USER_ID = "user-1";

beforeEach(() => {
  localStorage.clear();
  sessionStorage.clear();
  deleteAttachment.mockReset().mockResolvedValue(undefined);
});

it("rejects a delayed attachment update from a discarded setup generation", () => {
  const { result } = renderHook(() => useQuickChatSetupDraft(WORKSPACE_ID, USER_ID));
  const lateUpdate = result.current.update;
  const attachment = {
    id: "late-row",
    attachmentId: "late-upload",
    mimeType: "text/plain",
    fileName: "late.txt",
    size: 8,
    isImage: false,
    deliveryMode: "path" as const,
    uploadStatus: "ready" as const,
  };

  act(() => result.current.clear(true));
  let accepted: boolean | void = undefined;
  act(() => {
    accepted = lateUpdate({ attachments: [attachment] });
  });

  expect(accepted).toBe(false);
  expect(result.current.draft.attachments).toEqual([]);
});

it("send: restores Home drafts and receipts independently of the launcher, workspace and user", () => {
  const { result, rerender, unmount } = renderHook(
    ({
      workspaceId,
      userId,
      surface,
    }: {
      workspaceId: string;
      userId: string;
      surface: "home" | "modal";
    }) => useQuickChatSetupDraft(workspaceId, userId, surface),
    { initialProps: { workspaceId: WORKSPACE_ID, userId: USER_ID, surface: "home" } },
  );
  act(() => {
    result.current.update({ message: "Home draft" });
    result.current.beginPendingCreation({ message: "Home draft" }, "profile", []);
  });
  const creationId = result.current.pendingCreation?.creationId;
  expect(creationId).toBeTruthy();

  rerender({ workspaceId: WORKSPACE_ID, userId: USER_ID, surface: "modal" });
  expect(result.current.draft.message).toBe("");
  expect(result.current.pendingCreation).toBeNull();

  rerender({ workspaceId: "workspace-2", userId: USER_ID, surface: "home" });
  expect(result.current.draft.message).toBe("");
  expect(result.current.pendingCreation).toBeNull();

  rerender({ workspaceId: WORKSPACE_ID, userId: "user-2", surface: "home" });
  expect(result.current.draft.message).toBe("");
  expect(result.current.pendingCreation).toBeNull();
  unmount();

  const restored = renderHook(() => useQuickChatSetupDraft(WORKSPACE_ID, USER_ID, "home"));
  expect(restored.result.current.draft.message).toBe("Home draft");
  expect(restored.result.current.pendingCreation).toMatchObject({ creationId, state: "unknown" });
});
