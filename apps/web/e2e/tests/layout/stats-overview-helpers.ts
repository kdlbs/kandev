import type { Page } from "@playwright/test";
import { retainedReport, retainedRow } from "../../../app/stats/token-usage.test-helpers";
import type {
  CompletedTaskActivityDTO,
  DailyActivityDTO,
  GitStatsDTO,
  GlobalStatsDTO,
  RepositoryStatsDTO,
  TaskStatsDTO,
} from "../../../lib/types/http";

const globalStats: GlobalStatsDTO = {
  total_tasks: 10,
  completed_tasks: 6,
  in_progress_tasks: 2,
  total_sessions: 8,
  total_turns: 31,
  total_messages: 74,
  total_user_messages: 16,
  total_tool_calls: 27,
  total_duration_ms: 7_200_000,
  avg_turns_per_task: 3.1,
  avg_messages_per_task: 7.4,
  avg_duration_ms_per_task: 720_000,
  avg_turn_duration_ms: 231_000,
  avg_messages_per_turn: 2.4,
};

const gitStats: GitStatsDTO = {
  total_commits: 5,
  total_files_changed: 9,
  total_insertions: 280,
  total_deletions: 42,
};

const repositories: RepositoryStatsDTO[] = [
  {
    repository_id: "repo-alpha",
    repository_name: "alpha-core",
    total_tasks: 5,
    completed_tasks: 3,
    in_progress_tasks: 1,
    session_count: 4,
    turn_count: 16,
    message_count: 35,
    user_message_count: 8,
    tool_call_count: 11,
    total_duration_ms: 3_600_000,
    total_commits: 3,
    total_files_changed: 5,
    total_insertions: 80,
    total_deletions: 11,
  },
  {
    repository_id: "repo-zeta",
    repository_name: "zeta-api",
    total_tasks: 5,
    completed_tasks: 3,
    in_progress_tasks: 1,
    session_count: 4,
    turn_count: 15,
    message_count: 39,
    user_message_count: 8,
    tool_call_count: 16,
    total_duration_ms: 7_200_000,
    total_commits: 2,
    total_files_changed: 4,
    total_insertions: 200,
    total_deletions: 31,
  },
];

const tasks: TaskStatsDTO[] = [
  {
    task_id: "task-long",
    task_title: "Long agent task",
    workspace_id: "workspace",
    workflow_id: "workflow",
    state: "COMPLETED",
    session_count: 2,
    turn_count: 12,
    message_count: 30,
    user_message_count: 5,
    tool_call_count: 10,
    total_duration_ms: 2_400_000,
    active_duration_ms: 1_800_000,
    elapsed_span_ms: 2_400_000,
    created_at: "2026-01-01T00:00:00Z",
    completed_at: "2026-01-02T00:00:00Z",
  },
  {
    task_id: "task-middle",
    task_title: "Middle agent task",
    workspace_id: "workspace",
    workflow_id: "workflow",
    state: "COMPLETED",
    session_count: 1,
    turn_count: 4,
    message_count: 8,
    user_message_count: 2,
    tool_call_count: 2,
    total_duration_ms: 900_000,
    active_duration_ms: 600_000,
    elapsed_span_ms: 900_000,
    created_at: "2026-01-03T00:00:00Z",
    completed_at: "2026-01-03T01:00:00Z",
  },
  {
    task_id: "task-quick",
    task_title: "Quick agent task",
    workspace_id: "workspace",
    workflow_id: "workflow",
    state: "COMPLETED",
    session_count: 1,
    turn_count: 2,
    message_count: 4,
    user_message_count: 1,
    tool_call_count: 1,
    total_duration_ms: 180_000,
    active_duration_ms: 120_000,
    elapsed_span_ms: 180_000,
    created_at: "2026-01-04T00:00:00Z",
    completed_at: "2026-01-04T00:03:00Z",
  },
];

const daily: DailyActivityDTO[] = Array.from({ length: 112 }, (_, index) => {
  const date = new Date(Date.UTC(2026, 0, index + 1));
  return {
    date: date.toISOString().slice(0, 10),
    turn_count: index % 12 === 0 ? 2 : 0,
    message_count: index % 15 === 0 ? 3 : 0,
    task_count: index % 15 === 0 ? 1 : 0,
  };
});
const completedCounts = new Map([
  ["2026-01-01", 3],
  ["2026-01-05", 4],
]);
const completed: CompletedTaskActivityDTO[] = daily.map((day) => ({
  date: day.date,
  completed_tasks: completedCounts.get(day.date) ?? 0,
}));

const usageRow = retainedRow({
  cost_subcents: 12_345,
  amounts_decimal: { cost_subcents: "12345" },
  currency: "USD",
});
const usageReport = retainedReport({ summary: usageRow, totals: usageRow, rows: [usageRow] });

export type OverviewRouteState = {
  dailyRequests: number;
  costRequests: number;
  globalRequests: number;
  setCostAvailable: (available: boolean) => void;
  setGlobalAvailable: (available: boolean) => void;
};

export async function installOverviewRoutes(
  page: Page,
  workspaceId: string,
  options: {
    costInitiallyAvailable?: boolean;
    emptyCompletions?: boolean;
    globalInitiallyAvailable?: boolean;
  } = {},
): Promise<OverviewRouteState> {
  const state: OverviewRouteState = {
    dailyRequests: 0,
    costRequests: 0,
    globalRequests: 0,
    setCostAvailable: () => undefined,
    setGlobalAvailable: () => undefined,
  };
  let costAvailable = options.costInitiallyAvailable ?? true;
  let globalAvailable = options.globalInitiallyAvailable ?? true;
  state.setCostAvailable = (available) => {
    costAvailable = available;
  };
  state.setGlobalAvailable = (available) => {
    globalAvailable = available;
  };
  await page.route("**/api/v1/**", async (route) => {
    const url = new URL(route.request().url());
    const prefix = `/api/v1/workspaces/${workspaceId}/stats/`;
    if (!url.pathname.startsWith(prefix)) {
      await route.continue();
      return;
    }
    const section = url.pathname.slice(prefix.length);
    switch (section) {
      case "global":
        state.globalRequests += 1;
        if (!globalAvailable) {
          await route.fulfill({
            status: 503,
            contentType: "application/json",
            json: { error: "global statistics unavailable" },
          });
          return;
        }
        await route.fulfill({ json: globalStats });
        return;
      case "tasks":
        await route.fulfill({ json: { task_stats: tasks, task_stats_has_more: false } });
        return;
      case "daily-activity":
        state.dailyRequests += 1;
        await route.fulfill({ json: daily });
        return;
      case "completed-activity":
        await route.fulfill({
          json: options.emptyCompletions
            ? daily.map((day) => ({ date: day.date, completed_tasks: 0 }))
            : completed,
        });
        return;
      case "repositories":
        await route.fulfill({ json: repositories });
        return;
      case "git":
        await route.fulfill({ json: gitStats });
        return;
      case "token-usage":
        state.costRequests += 1;
        if (!costAvailable) {
          await route.fulfill({
            status: 503,
            contentType: "application/json",
            json: { error: "cost history unavailable" },
          });
          return;
        }
        await route.fulfill({ json: usageReport });
        return;
      default:
        await route.continue();
    }
  });
  return state;
}
