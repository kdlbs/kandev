import { ApiError } from "@/lib/api/client";
import { postCardValue } from "./chat-card-api";
import type { ChatCardState } from "./chat-card-types";

export type ApprovalResult = { state: ChatCardState | null; forbidden: boolean };

export async function requestCardApproval(
  decision: "allow" | "decline",
  workspaceId: string,
  operation: string,
): Promise<ApprovalResult> {
  try {
    const state = await postCardValue<ChatCardState>(decision, { workspaceId, operation });
    return { state, forbidden: false };
  } catch (error) {
    if (error instanceof ApiError && error.status === 403) {
      return { state: null, forbidden: true };
    }
    return { state: null, forbidden: false };
  }
}
