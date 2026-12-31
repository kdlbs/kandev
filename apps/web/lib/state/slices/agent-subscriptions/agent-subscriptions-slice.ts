import type { SliceCreator } from "@/lib/state/slice-creator";
import type {
  AgentSubscription,
  TaskAgentSubscriptions,
} from "@/lib/api/domains/agent-subscriptions-api";
import type { AgentSubscriptionChangedPayload } from "@/lib/types/agent-subscription-events";

export type AgentSubscriptionsLoadStatus = "idle" | "loading" | "ready" | "error";

export type AgentSubscriptionReadToken = {
  requestId: number;
  changeVersion: number;
};

export type AgentSubscriptionsSliceState = {
  agentSubscriptions: {
    byTaskId: Record<string, TaskAgentSubscriptions>;
    statusByTaskId: Record<string, AgentSubscriptionsLoadStatus>;
    errorByTaskId: Record<string, boolean>;
    requestIdByTaskId: Record<string, number>;
    changeVersionByTaskId: Record<string, number>;
    revisionByTaskId: Record<string, Record<string, number>>;
  };
};

export type AgentSubscriptionsSliceActions = {
  beginAgentSubscriptionsRead: (taskId: string) => AgentSubscriptionReadToken;
  applyAgentSubscriptionsSnapshot: (
    taskId: string,
    token: AgentSubscriptionReadToken,
    snapshot: TaskAgentSubscriptions,
  ) => boolean;
  failAgentSubscriptionsRead: (taskId: string, token: AgentSubscriptionReadToken) => boolean;
  markAgentSubscriptionChanged: (event: AgentSubscriptionChangedPayload) => void;
};

export type AgentSubscriptionsSlice = AgentSubscriptionsSliceState & AgentSubscriptionsSliceActions;

export const defaultAgentSubscriptionsState: AgentSubscriptionsSliceState = {
  agentSubscriptions: {
    byTaskId: {},
    statusByTaskId: {},
    errorByTaskId: {},
    requestIdByTaskId: {},
    changeVersionByTaskId: {},
    revisionByTaskId: {},
  },
};

type ImmerSet = Parameters<SliceCreator<AgentSubscriptionsSlice>>[0];
type ImmerGet = Parameters<SliceCreator<AgentSubscriptionsSlice>>[1];

function snapshotRows(snapshot: TaskAgentSubscriptions): AgentSubscription[] {
  return [...snapshot.watching, ...snapshot.watched_by, ...snapshot.history];
}

export function selectAgentSubscriptionWatching(
  snapshot: TaskAgentSubscriptions | undefined,
  sessionId: string,
): AgentSubscription[] {
  return (
    snapshot?.watching.filter(
      (subscription) =>
        subscription.status === "active" && subscription.subscriber_session_id === sessionId,
    ) ?? []
  );
}

export const createAgentSubscriptionsSlice = (
  set: ImmerSet,
  get: ImmerGet,
): AgentSubscriptionsSlice => ({
  ...defaultAgentSubscriptionsState,

  beginAgentSubscriptionsRead: (taskId) => {
    let token: AgentSubscriptionReadToken = { requestId: 0, changeVersion: 0 };
    set((draft) => {
      const state = draft.agentSubscriptions;
      token = {
        requestId: (state.requestIdByTaskId[taskId] ?? 0) + 1,
        changeVersion: state.changeVersionByTaskId[taskId] ?? 0,
      };
      state.requestIdByTaskId[taskId] = token.requestId;
      state.statusByTaskId[taskId] = "loading";
      delete state.errorByTaskId[taskId];
    });
    return token;
  },

  applyAgentSubscriptionsSnapshot: (taskId, token, snapshot) => {
    const state = get().agentSubscriptions;
    if (
      state.requestIdByTaskId[taskId] !== token.requestId ||
      (state.changeVersionByTaskId[taskId] ?? 0) !== token.changeVersion
    ) {
      return false;
    }
    const knownRevisions = state.revisionByTaskId[taskId] ?? {};
    if (snapshotRows(snapshot).some((row) => row.revision < (knownRevisions[row.id] ?? 0))) {
      set((draft) => {
        const current = draft.agentSubscriptions;
        if (current.byTaskId[taskId]) {
          current.statusByTaskId[taskId] = "ready";
          delete current.errorByTaskId[taskId];
        } else {
          current.statusByTaskId[taskId] = "error";
          current.errorByTaskId[taskId] = true;
        }
      });
      return false;
    }
    set((draft) => {
      const current = draft.agentSubscriptions;
      current.byTaskId[taskId] = {
        watching: [...snapshot.watching],
        watched_by: [...snapshot.watched_by],
        history: [...snapshot.history],
        pr_automation: [...snapshot.pr_automation],
      };
      const revisions = (current.revisionByTaskId[taskId] ??= {});
      for (const row of snapshotRows(snapshot)) {
        revisions[row.id] = Math.max(revisions[row.id] ?? 0, row.revision);
      }
      current.statusByTaskId[taskId] = "ready";
      delete current.errorByTaskId[taskId];
    });
    return true;
  },

  failAgentSubscriptionsRead: (taskId, token) => {
    const state = get().agentSubscriptions;
    if (
      state.requestIdByTaskId[taskId] !== token.requestId ||
      (state.changeVersionByTaskId[taskId] ?? 0) !== token.changeVersion
    ) {
      return false;
    }
    set((draft) => {
      draft.agentSubscriptions.statusByTaskId[taskId] = "error";
      draft.agentSubscriptions.errorByTaskId[taskId] = true;
    });
    return true;
  },

  markAgentSubscriptionChanged: (event) =>
    set((draft) => {
      const state = draft.agentSubscriptions;
      const taskIds = new Set([event.subscriber_task_id, event.target_task_id]);
      for (const taskId of taskIds) {
        if (!taskId) continue;
        state.changeVersionByTaskId[taskId] = (state.changeVersionByTaskId[taskId] ?? 0) + 1;
        const revisions = (state.revisionByTaskId[taskId] ??= {});
        revisions[event.subscription_id] = Math.max(
          revisions[event.subscription_id] ?? 0,
          event.revision,
        );
      }
    }),
});
