import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import type { EnvironmentSetupRevision } from "@/lib/api/domains/environment-setup-api";
import { ProposalReview } from "./proposal-review";

const revision: EnvironmentSetupRevision = {
  id: "revision-1",
  executor_profile_id: "profile-1",
  source_task_id: "task-1",
  source: "agent",
  status: "failed",
  shared_script: "echo shared",
  prepare_script: "echo next",
  base_prepare_script: "echo previous",
  prepare_script_changed: true,
  repositories: [],
  required_secrets: [],
  secret_bindings: [],
  summary: "Update prepare script",
  digest: "digest-1",
  created_at: "2026-12-30T00:00:00Z",
  updated_at: "2026-12-30T00:00:00Z",
};

afterEach(cleanup);

describe("ProposalReview prepare script", () => {
  it("shows a prepare diff and explains failed stale proposals", () => {
    render(<ProposalReview revision={revision} secrets={[]} readOnly />);

    fireEvent.click(screen.getByTestId("environment-setup-proposal-tab-prepare"));
    const diff = screen.getByTestId("environment-setup-script-preview");
    expect(diff.textContent).toContain("- echo previous");
    expect(diff.textContent).toContain("+ echo next");
    expect(screen.getByTestId("environment-setup-prepare-script-changed")).toBeTruthy();
    expect(screen.getByTestId("environment-setup-proposal-failed")).toBeTruthy();
  });

  it("omits the prepare tab when the proposal has no prepare script", () => {
    const { prepare_script: _prepare, base_prepare_script: _base, ...withoutPrepare } = revision;
    render(<ProposalReview revision={withoutPrepare} secrets={[]} readOnly />);
    expect(screen.queryByTestId("environment-setup-proposal-tab-prepare")).toBeNull();
  });

  it("shows a prepare-only proposal without tabs and diffs from the saved base", () => {
    render(
      <ProposalReview
        revision={{
          ...revision,
          shared_script: "",
          repositories: [],
          prepare_script: "echo proposed",
          base_prepare_script: "echo saved base",
        }}
        secrets={[]}
        readOnly
      />,
    );

    expect(screen.getByText("Update the prepare script?")).toBeTruthy();
    expect(screen.queryByTestId("environment-setup-proposal-tab-prepare")).toBeNull();
    expect(screen.queryByTestId("environment-setup-proposal-tab-shared")).toBeNull();
    const diff = screen.getByTestId("environment-setup-script-preview");
    expect(diff.textContent).toContain("- echo saved base");
    expect(diff.textContent).toContain("+ echo proposed");
  });
});
