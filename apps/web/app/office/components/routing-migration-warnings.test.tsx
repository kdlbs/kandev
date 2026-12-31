import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import type { DashboardData, RoutingMigrationWarning } from "@/lib/state/slices/office/types";
import { RoutingMigrationWarnings } from "./routing-migration-warnings";

function dashboard(warnings?: RoutingMigrationWarning[]): DashboardData {
  return {
    agent_count: 0,
    running_count: 0,
    paused_count: 0,
    error_count: 0,
    tasks_in_progress: 0,
    open_tasks: 0,
    blocked_tasks: 0,
    month_spend_subcents: 0,
    pending_approvals: 0,
    recent_activity: [],
    task_count: 0,
    skill_count: 0,
    routine_count: 0,
    run_activity: [],
    task_breakdown: { open: 0, in_progress: 0, blocked: 0, done: 0 },
    recent_tasks: [],
    agent_summaries: [],
    routing_migration_warnings: warnings,
  };
}

describe("RoutingMigrationWarnings", () => {
  afterEach(cleanup);

  it("renders nothing when there are no migration warnings", () => {
    const { container } = render(<RoutingMigrationWarnings dashboard={dashboard([])} />);
    expect(container.firstChild).toBeNull();
  });

  it("shows the warning message and its localized context", () => {
    render(
      <RoutingMigrationWarnings
        dashboard={dashboard([
          {
            code: "legacy_tier_per_reason_not_migrated",
            workspace_id: "ws-1",
            agent_id: "agent-1",
            agent_name: "CEO",
            provider_id: "claude-acp",
            tier: "balanced",
            message: "wake-reason tier policy was not migrated",
          },
        ])}
      />,
    );
    const alert = screen.getByTestId("office-routing-migration-warnings");
    expect(alert.textContent).toContain("Legacy Office routing needs review");
    expect(alert.textContent).toContain("wake-reason tier policy was not migrated");
    expect(alert.textContent).toContain("Agent: CEO");
    expect(alert.textContent).toContain("Provider: claude-acp");
    expect(alert.textContent).toContain("Tier: balanced");
  });
});
