import { describe, expect, it } from "vitest";
import type { ClarificationRequestMetadata } from "@/lib/types/http";
import { canAnswerAsNewMessage } from "./pending-clarification";

const QUESTION = { id: "q1", title: "Branch", prompt: "Which branch?", options: [] };

describe("canAnswerAsNewMessage", () => {
  it("treats a missing status as pending", () => {
    const metadata: ClarificationRequestMetadata = {
      pending_id: "p1",
      session_id: "s1",
      question: QUESTION,
    };
    expect(canAnswerAsNewMessage(metadata, false)).toBe(true);
    expect(canAnswerAsNewMessage(metadata, true)).toBe(false);
  });
});
