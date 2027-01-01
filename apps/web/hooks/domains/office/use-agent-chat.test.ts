import { act, cleanup, renderHook, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { ApiError } from "@/lib/api/client";
import {
  readAgentChat,
  sendAgentChat,
  type ChatHistory,
} from "@/lib/api/domains/office-agent-chat";
import { useAgentChat } from "./use-agent-chat";

vi.mock("@/components/state-provider", () => ({ useAppStore: () => "manager" }));
vi.mock("@/lib/api/domains/office-agent-chat", () => ({
  readAgentChat: vi.fn(),
  sendAgentChat: vi.fn(),
}));

const empty: ChatHistory = { messages: [], delivery: {}, before: "" };
const projects = [{ id: "p1" }, { id: "p2" }];
const renderChat = () => renderHook(() => useAgentChat("/chat", projects));

beforeEach(() => {
  vi.resetAllMocks();
  sessionStorage.clear();
  vi.mocked(readAgentChat).mockResolvedValue(empty);
});
afterEach(cleanup);

it("replays the same submission and selected project after a lost response and reload", async () => {
  const first = renderChat();
  act(() => first.result.current.setProject("p2"));
  act(() => first.result.current.setDraft("Hello"));
  vi.mocked(sendAgentChat).mockRejectedValueOnce(new Error("network"));
  await act(() => first.result.current.send());
  const sent = vi.mocked(sendAgentChat).mock.calls[0][1];
  expect(sent).toMatchObject({
    body: "Hello",
    project_id: "p2",
    submission_id: expect.any(String),
  });
  first.unmount();
  const next = renderChat();
  expect(next.result.current.draft).toBe("Hello");
  expect(next.result.current.projectId).toBe("p2");
  await act(() => next.result.current.send());
  expect(sendAgentChat).toHaveBeenLastCalledWith("/chat", sent);
  expect(next.result.current.draft).toBe("");
});

it("clears an acknowledged draft and retries its saved message by ID", async () => {
  const { result } = renderChat();
  act(() => result.current.setDraft("Saved"));
  vi.mocked(sendAgentChat).mockRejectedValueOnce(
    new ApiError("queue unavailable", 503, { message_id: "m" }),
  );
  await act(() => result.current.send());
  expect(result.current.draft).toBe("");
  expect(result.current.sendError).toBe("office:chatMessageSaved");
  await act(() => result.current.send("m"));
  expect(sendAgentChat).toHaveBeenLastCalledWith("/chat", { retry_id: "m" });
});

it("enforces the UTF-8 byte limit before sending", async () => {
  const { result } = renderChat();
  await waitFor(() => expect(result.current.history).toEqual(empty));
  act(() => result.current.setDraft("猫".repeat(10_667)));
  expect(result.current.tooLong).toBe(true);
  await act(() => result.current.send());
  expect(sendAgentChat).not.toHaveBeenCalled();
});
