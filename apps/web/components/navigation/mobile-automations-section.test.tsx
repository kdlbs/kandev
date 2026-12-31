import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import type { ReactNode } from "react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import type { Automation, AutomationSummary } from "@/lib/types/automation";
import { MobileAutomationsSection } from "./mobile-automations-section";

const api = vi.hoisted(() => ({ listAutomations: vi.fn(), listAutomationSummaries: vi.fn() }));
vi.mock("@/lib/api/domains/automation-api", () => api);
vi.mock("@/lib/routing/client-router", () => ({ useRouter: () => ({ push: vi.fn() }) }));

const OPEN_AUTOMATIONS = "Open automations";
const PRIVATE_DETAIL = "private detail";
const automation: Automation = {
  id: "a",
  workspace_id: "one",
  name: "Daily check",
  enabled: true,
  max_concurrent_runs: 1,
  triggers: [],
  description: "",
  workflow_id: "",
  workflow_step_id: "",
  agent_profile_id: "",
  executor_profile_id: "",
  repository_ids: [],
  prompt: "",
  task_title_template: "",
  last_triggered_at: null,
  created_at: "2026-01-01T00:00:00Z",
  updated_at: "2026-01-01T00:00:00Z",
};

type SectionData = {
  automations: Automation[];
  definitionsLoading: boolean;
  definitionsError: string | null;
  summaries: AutomationSummary[];
  summariesLoading: boolean;
  summariesError: string | null;
  refresh: () => void;
};

function data(overrides: Partial<SectionData> = {}): SectionData {
  return {
    automations: [automation],
    definitionsLoading: false,
    definitionsError: null,
    summaries: [],
    summariesLoading: false,
    summariesError: null,
    refresh: vi.fn(),
    ...overrides,
  };
}

function renderSection(
  props: Partial<SectionData> & { workspaceId?: string; onNavigate?: () => void } = {},
  children?: ReactNode,
) {
  const { workspaceId = "one", onNavigate = vi.fn(), ...rest } = props;
  return render(
    <MobileAutomationsSection workspaceId={workspaceId} onNavigate={onNavigate} {...data(rest)}>
      {children}
    </MobileAutomationsSection>,
  );
}

beforeEach(() => {
  api.listAutomations.mockReset().mockResolvedValue([automation]);
  api.listAutomationSummaries.mockReset().mockResolvedValue([]);
});
afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

function open() {
  fireEvent.click(screen.getByRole("button", { name: "Automations" }));
}

it("renders supplied automation data only when opened and exposes the existing detail route", async () => {
  const onNavigate = vi.fn();
  renderSection({ onNavigate });
  expect(screen.queryByRole("link", { name: OPEN_AUTOMATIONS })).toBeNull();
  open();
  expect((await screen.findByRole("link", { name: /Daily check/ })).getAttribute("href")).toBe(
    "/automations/a",
  );
  const all = screen.getByRole("link", { name: OPEN_AUTOMATIONS });
  expect(all.textContent).toBe(OPEN_AUTOMATIONS);
  expect(all.getAttribute("href")).toBe("/automations");
  expect(all.closest("#mobile-automations-body")).not.toBeNull();
  expect(screen.getByRole("link", { name: "Set up an automation" }).getAttribute("href")).toBe(
    "/settings/workspaces/one/automations/new",
  );
  fireEvent.click(all);
  expect(onNavigate).toHaveBeenCalledOnce();
  expect(api.listAutomations).not.toHaveBeenCalled();
  expect(api.listAutomationSummaries).not.toHaveBeenCalled();
});

it("keeps the list destination inside the disclosure with saved-layout children", () => {
  renderSection({}, <a href="/automations/saved">Saved automation</a>);
  expect(screen.queryByRole("link", { name: OPEN_AUTOMATIONS })).toBeNull();
  open();
  const saved = screen.getByRole("link", { name: "Saved automation" });
  const all = screen.getByRole("link", { name: OPEN_AUTOMATIONS });
  expect(all.closest("#mobile-automations-body")).not.toBeNull();
  expect(saved.compareDocumentPosition(all) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
});

it("reports a supplied list failure without leaking details and clears it on recovery", async () => {
  const view = renderSection({ definitionsError: PRIVATE_DETAIL, automations: [] });
  open();
  expect((await screen.findByRole("alert")).textContent).not.toContain(PRIVATE_DETAIL);
  view.rerender(<MobileAutomationsSection workspaceId="one" onNavigate={() => {}} {...data()} />);
  await screen.findByRole("link", { name: /Daily check/ });
  expect(screen.queryByRole("alert")).toBeNull();
});

it("calls the owner refresh from Try again", () => {
  const refresh = vi.fn();
  renderSection({ definitionsError: "offline", automations: [], refresh });
  open();
  fireEvent.click(screen.getByRole("button", { name: "Try again" }));
  expect(refresh).toHaveBeenCalledOnce();
});

it("keeps retained automation rows visible when a definitions refresh fails", async () => {
  renderSection({
    definitionsError: PRIVATE_DETAIL,
    summaries: [{ automation_id: "a", open_runs: 0 }],
  });
  open();
  const alert = await screen.findByRole("alert");
  expect(alert.textContent).not.toContain(PRIVATE_DETAIL);
  const row = screen.getByRole("link", { name: /Daily check/ });
  expect(row).toBeTruthy();
  expect(row.textContent).not.toContain("Idle");
});

it("hides old workspace names while the replacement read is pending", async () => {
  const view = renderSection();
  open();
  await screen.findByRole("link", { name: /Daily check/ });
  view.rerender(
    <MobileAutomationsSection
      workspaceId="two"
      onNavigate={() => {}}
      {...data({ automations: [], definitionsLoading: true })}
    />,
  );
  expect(screen.queryByRole("link", { name: /Daily check/ })).toBeNull();
  await waitFor(() => expect(screen.getByRole("status").textContent).toContain("Loading"));
});

it("does not report a healthy status when activity failed", async () => {
  renderSection({ summariesError: "private activity" });
  open();
  const row = await screen.findByRole("link", { name: /Daily check/ });
  await screen.findByRole("alert");
  expect(row.textContent).not.toContain("Idle");
  expect(row.textContent).not.toContain("private activity");
});
