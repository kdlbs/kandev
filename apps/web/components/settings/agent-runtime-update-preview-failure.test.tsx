import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";

import type { AgentUpdateStatus } from "@/lib/api";
import {
  buildRuntimeUpdateManagerModel,
  runtimePolicyKey,
  type RuntimeUpdateManagerRow,
} from "@/lib/agents/runtime-update-manager";
import {
  createRuntimeBatchReview,
  type RuntimeBatchTarget,
  type RuntimePreviewFailure,
} from "@/lib/agents/runtime-update-batch";
import { RuntimeUpdateOverviewSurface } from "./agent-runtime-update-overview";
import { RuntimeRowList, type RuntimeUpdateBulkProps } from "./agent-runtime-update-rows";

vi.mock("@kandev/ui/dialog", () => ({
  Dialog: ({ children, open }: { children?: ReactNode; open?: boolean }) =>
    open ? <>{children}</> : null,
  DialogClose: ({ children }: { children?: ReactNode }) => <>{children}</>,
  DialogContent: ({ children, ...props }: { children?: ReactNode } & Record<string, unknown>) => (
    <div {...props}>{children}</div>
  ),
  DialogDescription: ({ children }: { children?: ReactNode }) => <p>{children}</p>,
  DialogHeader: ({ children }: { children?: ReactNode }) => <header>{children}</header>,
  DialogTitle: ({ children }: { children?: ReactNode }) => <h2>{children}</h2>,
}));
vi.mock("@kandev/ui/drawer", () => ({
  Drawer: ({ children, open }: { children?: ReactNode; open?: boolean }) =>
    open ? <>{children}</> : null,
  DrawerClose: ({ children }: { children?: ReactNode }) => <>{children}</>,
  DrawerContent: ({ children }: { children?: ReactNode }) => <div>{children}</div>,
  DrawerDescription: ({ children }: { children?: ReactNode }) => <p>{children}</p>,
  DrawerHeader: ({ children }: { children?: ReactNode }) => <header>{children}</header>,
  DrawerTitle: ({ children }: { children?: ReactNode }) => <h2>{children}</h2>,
}));

afterEach(cleanup);

function status(overrides: Partial<AgentUpdateStatus> = {}): AgentUpdateStatus {
  return {
    agent_name: "claude-acp",
    display_name: "Claude",
    runtime_id: "npm:@example/claude",
    owner: "kandev",
    mechanism: "npm_candidate",
    management: "managed",
    source: "@example/claude",
    package: "@example/claude",
    update_mode: "pinned",
    available: true,
    enabled: true,
    auto_update: false,
    auto_update_supported: true,
    default_version: "1.1.0",
    effective_version: "1.0.0",
    current_version: "1.0.0",
    latest_version: "1.1.0",
    check_state: "update_available",
    ...overrides,
  };
}

function target(row: RuntimeUpdateManagerRow): RuntimeBatchTarget {
  return {
    key: row.key,
    agentName: row.status.agent_name,
    displayName: row.status.display_name,
    runtimeId: row.status.runtime_id,
    package: row.status.package,
    currentVersion: "1.0.0",
    effectiveVersion: "1.0.0",
    targetVersion: "1.1.0",
    reviewedRuntime: {
      runtime_id: row.status.runtime_id,
      package: row.status.package,
      current_version: "1.0.0",
      effective_version: "1.0.0",
      active_version: "1.0.0",
    },
  };
}

function bulkProps(
  model: ReturnType<typeof buildRuntimeUpdateManagerModel>,
  previewFailures: Record<string, RuntimePreviewFailure>,
): RuntimeUpdateBulkProps {
  const targets = model.bulkCandidates.map(target);
  return {
    batch: createRuntimeBatchReview(targets),
    reviewRows: targets,
    reviewKeys: new Set(targets.map((item) => item.key)),
    previewFailures,
    reviewLoading: false,
    selection: new Set(targets.map((item) => item.key)),
    allSelected: true,
    onToggleSelected: vi.fn(),
    onSelectAll: vi.fn(),
    onStart: vi.fn(),
    onRetryFailed: vi.fn(),
    onRefreshStatus: vi.fn(),
    onRetryPreviews: vi.fn(),
  };
}

function modelFor(statuses: AgentUpdateStatus[]) {
  return buildRuntimeUpdateManagerModel(statuses, {
    hasRuntimeControl: () => true,
  });
}

type OverviewState = {
  statusLoading?: boolean;
  refreshing?: boolean;
  reviewLoading?: boolean;
  individualErrors?: Record<string, string | undefined>;
};

function overviewElement(
  model: ReturnType<typeof buildRuntimeUpdateManagerModel>,
  bulk: RuntimeUpdateBulkProps,
  state: OverviewState = {},
) {
  return (
    <RuntimeUpdateOverviewSurface
      model={model}
      isMobile={false}
      canManage
      statusLoading={state.statusLoading ?? false}
      refreshFailed={false}
      refreshing={state.refreshing ?? false}
      onRefresh={() => undefined}
      onOpenRuntime={() => undefined}
      individualErrors={state.individualErrors ?? {}}
      bulk={bulk}
      onClose={() => undefined}
      onReviewAgain={() => undefined}
      initialScrollTop={0}
      onScrollTopChange={() => undefined}
      openGroups={new Set()}
      onGroupOpenChange={() => undefined}
    />
  );
}

function renderOverview(
  statuses: AgentUpdateStatus[],
  previewFailures: Record<string, RuntimePreviewFailure>,
  state: OverviewState = {},
) {
  const model = modelFor(statuses);
  const bulk = {
    ...bulkProps(model, previewFailures),
    reviewLoading: state.reviewLoading ?? false,
  };
  const view = render(overviewElement(model, bulk, state));
  return { ...view, bulk, model };
}

const CLAUDE = status();
const CLAUDE_FAILURE_ROW = "runtime-preview-failure-claude-acp";
const CLAUDE_RETRY = "runtime-preview-retry-claude-acp";
const CODEX = status({
  agent_name: "codex-app-server",
  display_name: "Codex app server",
  runtime_id: "npm:@openai/codex",
  source: "@openai/codex",
  package: "@openai/codex",
});

// @covers AC-AGENTS-CODEX-SETTINGS-001.3
describe("single bulk preview failure", () => {
  it("moves the warning into its row with check and management actions only", () => {
    const key = runtimePolicyKey(CLAUDE);
    renderOverview([CLAUDE], {
      [key]: { code: "request_failed", message: "offline" },
    });

    const warning = screen.getByTestId(CLAUDE_FAILURE_ROW);
    expect(warning.textContent).toContain("Couldn't check this update: offline");
    expect(warning.textContent).toContain("Retry check");
    expect(warning.textContent).toContain("Manage versions");
    expect(screen.queryByTestId("runtime-bulk-preview-warning")).toBeNull();
    expect(screen.queryByTestId("runtime-update-claude-acp")).toBeNull();
    expect(screen.queryByTestId("runtime-preview-retry-codex-app-server")).toBeNull();
  });

  it("retries the check and restores the normal row when the failure clears", () => {
    const key = runtimePolicyKey(CLAUDE);
    const first = renderOverview([CLAUDE], {
      [key]: { code: "request_failed", message: "offline" },
    });
    fireEvent.click(screen.getByTestId(CLAUDE_RETRY));
    expect(first.bulk.onRetryPreviews).toHaveBeenCalledOnce();

    first.rerender(overviewElement(first.model, { ...first.bulk, previewFailures: {} }));
    expect(screen.queryByTestId(CLAUDE_FAILURE_ROW)).toBeNull();
    expect(screen.getByTestId("runtime-update-claude-acp")).toBeTruthy();
  });

  it("disables retry while a refresh or repeated check is pending, then re-enables on failure", () => {
    const key = runtimePolicyKey(CLAUDE);
    const failure = { code: "request_failed" as const, message: "offline" };
    const first = renderOverview([CLAUDE], { [key]: failure });
    const retry = () => screen.getByTestId(CLAUDE_RETRY) as HTMLButtonElement;

    expect(retry().disabled).toBe(false);

    first.rerender(overviewElement(first.model, first.bulk, { refreshing: true }));
    expect(retry().disabled).toBe(true);

    first.rerender(overviewElement(first.model, first.bulk));
    expect(retry().disabled).toBe(false);

    first.rerender(overviewElement(first.model, { ...first.bulk, reviewLoading: true }));
    expect(retry().disabled).toBe(true);

    first.rerender(
      overviewElement(first.model, {
        ...first.bulk,
        reviewLoading: false,
        previewFailures: { [key]: { code: "request_failed", message: "still offline" } },
      }),
    );
    expect(retry().disabled).toBe(false);
    expect(screen.getByTestId(CLAUDE_FAILURE_ROW).textContent).toContain("still offline");
  });

  it("keeps an individual start error visible beside the row warning", () => {
    const key = runtimePolicyKey(CLAUDE);
    renderOverview(
      [CLAUDE],
      { [key]: { code: "request_failed", message: "offline" } },
      { individualErrors: { [key]: "registry timeout" } },
    );
    expect(screen.getByText("Unable to start update: registry timeout")).toBeTruthy();
  });
});

describe("preview failures without a row-level surface", () => {
  it("keeps a group warning and retry when the affected runtime leaves available", () => {
    const unknown = status({ check_state: "unknown", latest_version: undefined });
    const key = runtimePolicyKey(unknown);
    const view = renderOverview([unknown], { [key]: { code: "runtime_changed" } });

    const warning = screen.getByTestId("runtime-bulk-preview-warning");
    expect(warning.textContent).toContain("Couldn't prepare 1 update for bulk updating.");
    expect(warning.textContent).toContain("Retry checks");
    expect(screen.queryByTestId(CLAUDE_FAILURE_ROW)).toBeNull();
    fireEvent.click(screen.getByTestId("runtime-bulk-retry-preview"));
    expect(view.bulk.onRetryPreviews).toHaveBeenCalledOnce();
  });
});

describe("multiple bulk preview failures", () => {
  it("keeps one group warning and per-row reasons with a group retry", () => {
    const claudeKey = runtimePolicyKey(CLAUDE);
    const codexKey = runtimePolicyKey(CODEX);
    const view = renderOverview([CLAUDE, CODEX], {
      [claudeKey]: { code: "request_failed", message: "offline" },
      [codexKey]: { code: "review_unavailable" },
    });

    const warning = screen.getByTestId("runtime-bulk-preview-warning");
    expect(warning.textContent).toContain("Couldn't prepare 2 updates for bulk updating.");
    expect(warning.textContent).toContain("Retry checks");
    expect(screen.queryByTestId(CLAUDE_FAILURE_ROW)).toBeNull();
    expect(screen.queryByTestId("runtime-preview-failure-codex-app-server")).toBeNull();
    expect(screen.queryByTestId(CLAUDE_RETRY)).toBeNull();
    expect(screen.getByTestId("runtime-manager-row-claude-acp").textContent).toContain(
      "Couldn't check this update: offline",
    );
    expect(screen.getByTestId("runtime-manager-row-codex-app-server").textContent).toContain(
      "This update couldn't be verified for bulk updating. Use Manage versions.",
    );
    expect(screen.queryByTestId("runtime-update-claude-acp")).toBeNull();
    expect(screen.queryByTestId("runtime-update-codex-app-server")).toBeNull();

    fireEvent.click(screen.getByTestId("runtime-bulk-retry-preview"));
    expect(view.bulk.onRetryPreviews).toHaveBeenCalledOnce();
  });
});

// @covers AC-AGENTS-CODEX-SETTINGS-001.1
describe("managed Codex app-server ownership", () => {
  it("marks a confirmed managed app-server row as owned by Kandev", () => {
    const model = modelFor([CODEX]);
    render(
      <RuntimeRowList
        rows={model.rows}
        isMobile={false}
        onOpenRuntime={() => undefined}
        individualErrors={{}}
      />,
    );
    expect(screen.getByTestId("runtime-owner-codex-app-server").textContent).toBe(
      "Managed by Kandev",
    );
  });

  it("does not claim ownership for an external app-server installation", () => {
    const external = status({
      agent_name: "codex-app-server",
      display_name: "Codex app server",
      runtime_id: "native:codex",
      owner: "external",
      mechanism: "native",
      management: "manual",
      source: "native",
      managed_fallback: true,
    });
    const model = modelFor([external]);
    render(
      <RuntimeRowList
        rows={model.rows}
        isMobile={false}
        onOpenRuntime={() => undefined}
        individualErrors={{}}
      />,
    );
    expect(screen.queryByTestId("runtime-owner-codex-app-server")).toBeNull();
  });
});
