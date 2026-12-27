import { cleanup, fireEvent, render, renderHook, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { setNavigationBlocker } from "@/lib/routing/navigation-guard";
import type { AgentProfile } from "@/lib/types/agent-profile";
import { GrokMigrationPanel, useGrokMigrationDraft } from "./grok-migration-panel";

const resolveConfig = vi.fn();
const push = vi.fn();

vi.mock("@/lib/api/domains/settings-api", () => ({
  resolveAgentModelConfig: (...args: unknown[]) => resolveConfig(...args),
}));
vi.mock("@/lib/routing/client-router", () => ({
  useRouter: () => ({ push }),
}));

const source = {
  id: "cursor-1",
  name: "Cursor fast",
  model: "grok-4.5[effort=high,fast=true]",
  cliFlags: [],
} as unknown as AgentProfile;

const models = [{ id: "grok-4.5", name: "Grok 4.5" }];
const effortOnly = {
  status: "ok",
  config_options: [
    {
      type: "select",
      id: "reasoning_effort",
      name: "Reasoning",
      current_value: "low",
      options: [{ value: "high", name: "High" }],
    },
  ],
};

beforeEach(() => {
  resolveConfig.mockReset();
  resolveConfig.mockResolvedValue(effortOnly);
  push.mockReset();
});
afterEach(cleanup);

describe("GrokMigrationPanel", () => {
  it("forces fresh discovery only when a migration source is available", () => {
    const { result, rerender } = renderHook(
      ({ migrationSource }) => useGrokMigrationDraft(migrationSource, "", vi.fn()),
      { initialProps: { migrationSource: source as AgentProfile | null } },
    );

    expect(result.current.formProps.forceInitialProbe).toBe(true);
    rerender({ migrationSource: null });
    expect(result.current.formProps.forceInitialProbe).toBe(false);
  });

  // @covers AC-AGENTS-GROK-002.2
  it("waits for the model list, then applies the matching model once", async () => {
    const onApply = vi.fn();
    const props = { source, currentModel: "", onApply };
    const view = render(<GrokMigrationPanel {...props} models={null} />);
    expect(resolveConfig).not.toHaveBeenCalled();

    view.rerender(<GrokMigrationPanel {...props} models={models} />);
    await waitFor(() => expect(onApply).toHaveBeenCalledTimes(1));
    view.rerender(<GrokMigrationPanel {...props} models={[...models]} />);

    expect(onApply).toHaveBeenCalledWith({
      model: "grok-4.5",
      configOptions: { reasoning_effort: "high" },
    });
    expect(onApply).toHaveBeenCalledTimes(1);
    expect(screen.getByTestId("grok-migration-omitted").textContent).toContain("fast");
  });

  it("keeps a model chosen while the options were still loading", async () => {
    let finish: (value: unknown) => void = () => undefined;
    resolveConfig.mockReturnValue(new Promise((resolve) => (finish = resolve)));
    const onApply = vi.fn();
    const view = render(
      <GrokMigrationPanel source={source} currentModel="" models={models} onApply={onApply} />,
    );

    view.rerender(
      <GrokMigrationPanel
        source={source}
        currentModel="grok-4.7"
        models={models}
        onApply={onApply}
      />,
    );
    finish(effortOnly);
    await new Promise((resolve) => setTimeout(resolve, 0));

    expect(onApply).not.toHaveBeenCalled();
  });

  it("asks for a replacement when Grok does not offer the model", () => {
    const onApply = vi.fn();
    render(
      <GrokMigrationPanel
        source={source}
        currentModel=""
        models={[{ id: "grok-4.7", name: "Grok 4.7" }]}
        onApply={onApply}
      />,
    );

    expect(screen.getByRole("alert").textContent).toContain("grok-4.5");
    expect(onApply).not.toHaveBeenCalled();
    expect(resolveConfig).not.toHaveBeenCalled();
  });

  it("offers a blank draft when the source is unavailable", () => {
    render(<GrokMigrationPanel source={null} currentModel="m" models={models} onApply={vi.fn()} />);

    expect(screen.getByRole("status").textContent).toContain("blank Grok profile");
  });

  // @covers AC-AGENTS-GROK-002.1
  it("cancels straight back to Agents without triggering the unsaved-changes guard", () => {
    const blocker = vi.fn();
    const clear = setNavigationBlocker(blocker);
    try {
      render(
        <GrokMigrationPanel source={source} currentModel="" models={models} onApply={vi.fn()} />,
      );
      fireEvent.click(screen.getByTestId("grok-migration-cancel"));
      expect(push).toHaveBeenCalledWith("/settings/agents");
      expect(blocker).not.toHaveBeenCalled();
    } finally {
      clear();
    }
  });

  // @covers AC-AGENTS-GROK-002.2
  it("discards options requested for a catalog that has since changed, then matches again", async () => {
    const pending: Array<(value: unknown) => void> = [];
    resolveConfig.mockImplementation(() => new Promise((resolve) => pending.push(resolve)));
    const onApply = vi.fn();
    const props = { source, currentModel: "", onApply };
    const view = render(<GrokMigrationPanel {...props} models={models} />);

    view.rerender(
      <GrokMigrationPanel {...props} models={[{ id: "grok-4.7", name: "Grok 4.7" }]} />,
    );
    pending[0](effortOnly);
    await new Promise((resolve) => setTimeout(resolve, 0));
    expect(onApply).not.toHaveBeenCalled();

    view.rerender(<GrokMigrationPanel {...props} models={[...models]} />);
    pending[1](effortOnly);
    await waitFor(() => expect(onApply).toHaveBeenCalledTimes(1));
  });
});
