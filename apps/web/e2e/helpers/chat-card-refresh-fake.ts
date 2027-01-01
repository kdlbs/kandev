import { expect, type BrowserContext } from "@playwright/test";
import type { ChatCardRefresh, ChatCardState } from "../../lib/plugins/chat-card-types";

export type FakeRefreshRef = { value: ChatCardRefresh | undefined };

export function formatRefreshFakeTime(value: string, now: Date = new Date()): string {
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return "";
  const isToday =
    date.getFullYear() === now.getFullYear() &&
    date.getMonth() === now.getMonth() &&
    date.getDate() === now.getDate();
  const options: Intl.DateTimeFormatOptions = isToday
    ? { timeStyle: "short" }
    : { month: "short", day: "numeric", hour: "numeric", minute: "2-digit" };
  return new Intl.DateTimeFormat("en", options).format(date);
}

export function formatRefreshFakeDailyTime(value: string): string {
  return new Intl.DateTimeFormat("en", { timeStyle: "short" }).format(new Date(value));
}

export async function installFakeRefreshApi(
  context: BrowserContext,
  workspaceId: string,
  cardId: string,
  refresh: FakeRefreshRef,
): Promise<void> {
  let latest: ChatCardState | undefined;
  const setRefresh = (state: ChatCardState, value: ChatCardRefresh | undefined): void => {
    const entry = state.cards?.find((candidate) => candidate.id === cardId);
    if (!entry) throw new Error(`card ${cardId} missing from fake API response`);
    if (value) entry.refresh = value;
    else delete entry.refresh;
  };

  await context.route("**/api/plugins/chat-card/v1/state**", async (route) => {
    const response = await route.fetch();
    if (!response.ok()) {
      await route.fulfill({ response });
      return;
    }
    const body = (await response.json()) as { value: ChatCardState };
    setRefresh(body.value, refresh.value);
    latest = structuredClone(body.value);
    await route.fulfill({ response, json: body });
  });

  await context.route("**/api/plugins/chat-card/v1/refresh", async (route) => {
    const request = route.request().postDataJSON() as {
      workspaceId: string;
      id: string;
      action: "pause" | "resume" | "stop";
    };
    expect(request).toMatchObject({ workspaceId, id: cardId });
    if (!latest) throw new Error("refresh request arrived before card state was read");

    if (request.action === "pause" && refresh.value) {
      refresh.value = { ...refresh.value, paused: true, pauseReason: "user" };
    } else if (request.action === "resume" && refresh.value) {
      const { pauseReason: _pauseReason, ...resumed } = refresh.value;
      refresh.value = { ...resumed, paused: false };
    } else if (request.action === "stop") {
      refresh.value = undefined;
    }

    const state = structuredClone(latest);
    setRefresh(state, refresh.value);
    latest = structuredClone(state);
    await route.fulfill({ status: 200, json: { value: state } });
  });
}
