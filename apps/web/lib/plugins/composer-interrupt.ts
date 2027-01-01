import { getWebSocketClient } from "@/lib/ws/connection";
import type { PluginComposerInterruptResult } from "./types";

export async function interruptComposerTurn(
  sessionId: string,
  turnId: string | null | undefined,
  signal: AbortSignal,
): Promise<PluginComposerInterruptResult> {
  if (signal.aborted || turnId === undefined) return { status: "unavailable" };
  if (turnId === null) return { status: "idle" };
  const client = getWebSocketClient();
  if (client?.getStatus() !== "connected") return { status: "unavailable" };

  try {
    const result = await client.request<{ success: boolean }>(
      "agent.cancel_turn",
      { session_id: sessionId, expected_turn_id: turnId },
      15000,
      signal,
    );
    return { status: !signal.aborted && result.success === true ? "cancelled" : "unavailable" };
  } catch {
    return { status: "unavailable" };
  }
}
