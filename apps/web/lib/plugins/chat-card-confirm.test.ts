import { afterEach, describe, expect, it, vi } from "vitest";
import { fetchJson } from "@/lib/api/client";
import { confirmTrialChange } from "./chat-card-confirm";

vi.mock("@/lib/api/client", async (importOriginal) => {
  const actual = await importOriginal<typeof import("@/lib/api/client")>();
  return { ...actual, fetchJson: vi.fn() };
});

afterEach(() => {
  vi.clearAllMocks();
});

describe("confirmTrialChange", () => {
  it("retries a lost reply when the operation is pending on another card", async () => {
    let confirmations = 0;
    vi.mocked(fetchJson).mockImplementation(async (url) => {
      const path = String(url).replace("/api/plugins/chat-card/v1/", "").split("?")[0];
      if (path === "confirm") {
        confirmations += 1;
        if (confirmations === 1) throw new Error("reply was lost");
        return {
          value: {
            revision: 3,
            canUndo: false,
            cards: [
              {
                id: "card-a",
                revision: 3,
                canUndo: true,
                card: { id: "card-a", draft: 2, title: "A", digest: "digest-a" },
                last: { operation: "op-a", kind: "apply", status: "applied" },
              },
            ],
          },
        };
      }
      if (path === "state") {
        return {
          value: {
            revision: 2,
            canUndo: false,
            cards: [
              {
                id: "card-a",
                revision: 2,
                canUndo: false,
                pending: {
                  operation: "op-a",
                  kind: "apply",
                  target: { id: "card-a", draft: 2, title: "A", digest: "digest-a" },
                  claimed: true,
                },
              },
            ],
          },
        };
      }
      throw new Error(`unexpected route ${path}`);
    });

    const state = await confirmTrialChange(
      "ws-1",
      "op-a",
      "handle-a",
      new AbortController().signal,
    );

    expect(confirmations).toBe(2);
    expect(state.cards?.[0]?.last?.operation).toBe("op-a");
  });
});
