import { act, cleanup, renderHook, waitFor } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { readAgentChat, type ChatHistory } from "@/lib/api/domains/office-agent-chat";
import { useAgentChatHistory } from "./use-agent-chat-history";

vi.mock("@/lib/api/domains/office-agent-chat", () => ({ readAgentChat: vi.fn() }));
const path = "/chat";
function page(id: string, status: string, before = ""): ChatHistory {
  return {
    messages: [{ id, author_type: "user", body: id, created_at: id }],
    delivery: { [id]: { status } },
    before,
  };
}
afterEach(() => {
  cleanup();
  vi.resetAllMocks();
});

it("updates outstanding delivery beyond page one without losing older history", async () => {
  const read = vi.mocked(readAgentChat);
  read.mockResolvedValue(page("2", "finished", "2"));
  const { result } = renderHook(() => useAgentChatHistory(path));
  await waitFor(() => expect(result.current.history?.before).toBe("2"));
  let status = "running";
  read.mockImplementation(async (_, before) =>
    before === "2" ? page("1", status) : page("2", "finished", "2"),
  );
  await act(() => result.current.older());
  await waitFor(() => expect(result.current.history?.delivery["1"].status).toBe("running"));
  status = "finished";
  await act(() => result.current.refresh());
  expect(result.current.history?.messages.map((m) => m.id)).toEqual(["1", "2"]);
  expect(result.current.history?.delivery["1"].status).toBe("finished");
  expect(result.current.history?.before).toBe("");
});

it("discards a late response from a superseded refresh", async () => {
  const read = vi.mocked(readAgentChat);
  const old = Promise.withResolvers<ChatHistory>();
  read.mockReturnValueOnce(old.promise).mockResolvedValue(page("1", "finished"));
  const { result } = renderHook(() => useAgentChatHistory(path));
  await act(() => result.current.refresh());
  await act(async () => old.resolve(page("1", "running")));
  expect(result.current.history?.delivery["1"].status).toBe("finished");
});

it.each(["", "1"])("fills a gap without losing the previous cursor %j", async (before) => {
  const read = vi.mocked(readAgentChat);
  read.mockResolvedValue(page("1", "finished", before));
  const { result } = renderHook(() => useAgentChatHistory(path));
  await waitFor(() => expect(result.current.history?.messages[0]?.id).toBe("1"));
  read.mockImplementation(async (_, cursor) => {
    if (cursor === "3") return page("2", "finished", "2");
    if (cursor === "2") return page("1", "finished", before);
    return page("3", "finished", "3");
  });
  await act(() => result.current.refresh());
  expect(result.current.history?.messages.map((m) => m.id)).toEqual(["1", "2", "3"]);
  expect(result.current.history?.before).toBe(before);
});
