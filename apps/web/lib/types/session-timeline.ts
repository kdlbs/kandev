import type { Message, Turn } from "./http";

export type ActivitySummary = {
  count: number;
  /** Members that are tool calls; `count` also includes text. */
  tool_count: number;
  running: boolean;
  failed: boolean;
  cancelled: boolean;
  fold_eligible: boolean;
  latest_action: string;
  last_id: string;
  epoch: string;
  revision: string;
  duration_ms?: number;
  /** The persisted read cursor, when this group contains it. */
  read_cursor?: string;
};
export type GroupRow = ActivitySummary & { type: "activity_group"; id: string; turn_id: string };
export type TimelineRow =
  | GroupRow
  | {
      type: "message";
      id: string;
      turn_id: string;
      message: Message;
      children?: ActivitySummary;
      next_user_id?: string;
    };
export type TimelineWindow = {
  projection: "timeline_v1";
  rows: TimelineRow[];
  turns: Turn[];
  active_turn_id?: string;
  timeline_coverage?: Record<
    string,
    {
      first: string;
      last: string;
      start_complete: boolean;
      end_complete: boolean;
      contiguous: boolean;
    }
  >;
  pending_actions: Message[];
  context: Record<string, Message>;
  before?: string;
  after?: string;
  has_more: boolean;
  path?: string[];
  /** Advances when a member page on the target path has rendered. */
  reveals?: number;
  /** No view observes this cached window, so its pending list may be out of date. */
  inactive?: boolean;
  epoch?: string;
  revision?: string;
};

export type SessionTimelineState = TimelineWindow & {
  messages: Message[];
  readerMessages: Message[];
  loadingOlder: boolean;
  error?: unknown;
};
