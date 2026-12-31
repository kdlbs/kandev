import { describe, expect, it } from "vitest";
import {
  taskBehaviorTab,
  firstNewAttentionTab,
  TASK_BEHAVIOR_TARGET_TABS,
} from "./task-behavior-tabs";

describe("Task behavior tab ownership", () => {
  it("maps every existing discovery target to its owning tab", () => {
    expect(taskBehaviorTab("general-creation-auto-focus")).toBe("tasks");
    expect(taskBehaviorTab("general-repository-order")).toBe("tasks");
    expect(taskBehaviorTab("general-transcript-navigation")).toBe("conversation");
    expect(taskBehaviorTab("general-todo-list-panel")).toBe("conversation");
    expect(taskBehaviorTab("system-task-memory")).toBe("runtime");
    expect(taskBehaviorTab("system-message-queue")).toBe("runtime");
    expect(taskBehaviorTab("general-task-sleep-inhibition")).toBe("runtime");
    expect(taskBehaviorTab("general-agent-tab-close-behavior")).toBe("conversation");
    expect(taskBehaviorTab("general-message-time-display")).toBe("conversation");
    expect(taskBehaviorTab("general-prompt-suggestions")).toBe("conversation");
    expect(taskBehaviorTab("general-prompt-suggestion-profile")).toBe("conversation");
    expect(taskBehaviorTab("unrelated")).toBeUndefined();
  });
  it("reveals new attention once in tab order without trapping navigation", () => {
    expect(firstNewAttentionTab(["runtime", "tasks"], [])).toBe("tasks");
    expect(firstNewAttentionTab(["runtime"], ["runtime"])).toBeUndefined();
    expect(firstNewAttentionTab(["runtime", "conversation"], ["runtime"])).toBe("conversation");
    expect(firstNewAttentionTab([], ["tasks"])).toBeUndefined();
  });

  it("routes unread dot save attention to the conversation tab", () => {
    expect(taskBehaviorTab("general-unread-task-dot")).toBe("conversation");
    expect(taskBehaviorTab("general-unread-task-dot-hide-delay")).toBe("conversation");
  });

  it("routes medium priority icon save attention to the conversation tab", () => {
    expect(taskBehaviorTab("general-medium-priority-icon")).toBe("conversation");
  });
});

it("preserves all discovery fragments", () => {
  expect(TASK_BEHAVIOR_TARGET_TABS).toEqual({
    "setting-creation-auto-focus": "tasks",
    "setting-repository-order": "tasks",
    "setting-agent-generated-task-titles": "tasks",
    "setting-agent-task-profile": "tasks",
    "setting-prevent-auto-start-on-open": "tasks",
    "setting-archive-confirmation": "tasks",
    "setting-unread-messages": "conversation",
    "setting-unread-task-dot": "conversation",
    "setting-unread-task-dot-hide-delay": "conversation",
    "setting-medium-priority-icon": "conversation",
    "setting-agent-tab-close-behavior": "conversation",
    "setting-transcript-navigation": "conversation",
    "setting-session-capacity": "runtime",
    "setting-task-memory": "runtime",
    "setting-message-time-display": "conversation",
    "setting-message-queue": "runtime",
    "setting-prompt-suggestions": "conversation",
  });
});
