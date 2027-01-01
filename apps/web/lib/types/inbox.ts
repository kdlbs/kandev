export type InboxItemKind = "question" | "permission" | "recovery" | "unanswered" | "failed";
export type InboxItemGroup = "blocking" | "waiting";

export type InboxHiddenState = {
  state: "snoozed" | "dismissed";
  snooze_until: string | null;
};

export type InboxItem = {
  kind: InboxItemKind;
  key: string;
  revision: string;
  group: InboxItemGroup;
  task_id: string;
  task_title: string;
  session_id: string;
  since: string;
  hidden: InboxHiddenState | null;
  detail: unknown;
};

export type InboxSourceStatus = {
  status: "ok" | "unavailable";
  has_more: boolean;
};

export type InboxPage = {
  view: "needs-you" | "hidden";
  items: InboxItem[];
  sources: Record<string, InboxSourceStatus>;
  hidden_total: number;
  next_wake_at: string | null;
};

export type InboxUpdateItem = {
  task_id: string;
  task_title: string;
  session_id: string;
  message_id: string;
  agent_name?: string;
  since: string;
};

export type InboxUpdatesPage = {
  view: "updates";
  items: InboxUpdateItem[];
  count: number;
  has_more: boolean;
};

export type InboxBootSeed = {
  workspaceId: string;
  count: number;
  hasMore: boolean;
};

export type InboxHiddenRequest = {
  workspace_id: string;
  kind: InboxItemKind | "pull_request";
  key: string;
  revision: string;
  state: "snoozed" | "dismissed";
  duration: "1h" | "4h" | "24h";
};
