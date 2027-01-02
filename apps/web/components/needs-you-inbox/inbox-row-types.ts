import type { InboxItem } from "@/lib/types/inbox";
import type { PRAttentionTask } from "@/lib/types/pr-attention";

export type InboxPRTask = PRAttentionTask & {
  kind: "pull_request";
  key: string;
  revision: string;
  group: "waiting";
  session_id: string;
  since: string;
  hidden: InboxItem["hidden"];
};

export type InboxDisplayItem = InboxItem | InboxPRTask;
export type InboxRowNavigation = { key: string; tabIndex: number };
