import { describe, expect, it } from "vitest";
import type { AgentSubscription } from "@/lib/api/domains/agent-subscriptions-api";
import {
  deliveryProblem,
  subscriptionDisplayLink,
  subscriptionTargetTitle,
  subscriptionWatcherTitle,
} from "./subscription-display";

const NOW = Date.parse("2026-12-30T12:00:00Z");
const base: AgentSubscription = {
  id: "watch",
  subscriber_task_id: "task",
  subscriber_session_id: "session",
  target_kind: "session",
  target_key: "session:target",
  target_task_id: "target-task",
  target_label: "Stored label",
  events: ["settled"],
  status: "active",
  revision: 1,
  wake_count: 0,
  created_at: "2026-12-30T11:00:00Z",
  updated_at: "2026-12-30T11:00:00Z",
};

type Pending = NonNullable<NonNullable<AgentSubscription["occurrences"]>[string]["pending"]>;
const withPending = (...pending: Partial<Pending>[]): AgentSubscription => ({
  ...base,
  occurrences: Object.fromEntries(
    pending.map((wake, index) => [
      `event_${index}`,
      { pending: { occurrence_id: `${index}`, state: "queued", ...wake } },
    ]),
  ),
});

describe("deliveryProblem", () => {
  it.each([
    ["no wake", base, null],
    ["a normally queued wake", withPending({}), null],
    ["a wake without a recipient", withPending({ state: "pending" }), "pending"],
    ["a first retry", withPending({ retry_attempt: 1 }), "retrying"],
    ["many retries", withPending({ retry_attempt: 5 }), "delayed"],
    [
      "retries for five minutes",
      withPending({ retry_attempt: 2, first_retry_at: "2026-12-30T11:55:00Z" }),
      "delayed",
    ],
    [
      "the most serious of several",
      withPending({ state: "pending" }, { retry_attempt: 1 }, { retry_attempt: 6 }),
      "delayed",
    ],
  ] as const)("reports %s", (_name, subscription, expected) => {
    expect(deliveryProblem(subscription, NOW)).toBe(expected);
  });
});

describe("subscriptionTargetTitle", () => {
  it.each([
    ["task title", { target_task_title: "Fix login" }, "Fix login"],
    [
      "named session",
      { target_task_title: "Fix login", target_session_name: "Reviewer" },
      "Fix login · Reviewer",
    ],
    [
      "change request label",
      {
        target_kind: "change_request" as const,
        target_label: "acme/app#42",
        target_task_title: "Fix login",
        target_session_name: "Reviewer",
      },
      "acme/app#42",
    ],
    ["stored label", {}, "Stored label"],
    [
      "URL",
      { target_label: "", target_url: "https://example.test/pull/1" },
      "https://example.test/pull/1",
    ],
  ])("uses the %s", (_name, fields, expected) => {
    expect(subscriptionTargetTitle({ ...base, ...fields })).toBe(expected);
  });
});

describe("subscriptionWatcherTitle", () => {
  it("uses the same-workspace task and session names returned by the panel read", () => {
    expect(
      subscriptionWatcherTitle({
        ...base,
        subscriber_task_title: "Release coordinator",
        subscriber_session_name: "Deployment session",
      }),
    ).toBe("Release coordinator · Deployment session");
  });

  it("falls back to known client names and then the task ID", () => {
    expect(subscriptionWatcherTitle(base, "Client task", "Client session")).toBe(
      "Client task · Client session",
    );
    expect(subscriptionWatcherTitle(base)).toBe("task");
  });
});

describe("subscriptionDisplayLink", () => {
  it("opens a target session in its task with that session selected", () => {
    expect(
      subscriptionDisplayLink({
        ...base,
        target_kind: "session",
        target_session_id: "target-session",
        target_task_title: "Worker task",
        target_session_name: "Worker",
      }),
    ).toEqual({ href: "/t/target-task?sessionId=target-session", external: false });
  });

  it("opens a task when the API resolved its title", () => {
    expect(
      subscriptionDisplayLink({ ...base, target_kind: "task", target_task_title: "Build" }),
    ).toEqual({ href: "/t/target-task", external: false });
  });

  it("leaves unresolved task names as text", () => {
    expect(subscriptionDisplayLink(base)).toBeNull();
  });

  it("opens the watcher session in its task", () => {
    expect(
      subscriptionDisplayLink(
        {
          ...base,
          subscriber_task_title: "Coordinator",
          subscriber_session_name: "Review session",
        },
        "subscriber",
      ),
    ).toEqual({ href: "/t/task?sessionId=session", external: false });
  });

  it("leaves unresolved watcher tasks as text", () => {
    expect(subscriptionDisplayLink(base, "subscriber")).toBeNull();
  });

  it("keeps pull request URLs external", () => {
    expect(
      subscriptionDisplayLink({
        ...base,
        target_kind: "change_request",
        target_url: "https://github.test/acme/app/pull/42",
      }),
    ).toEqual({ href: "https://github.test/acme/app/pull/42", external: true });
  });
});
