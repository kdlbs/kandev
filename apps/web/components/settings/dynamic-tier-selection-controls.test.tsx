import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { DynamicAgentCandidate } from "@/lib/types/agent-profile";
import { DynamicTierSelectionControls } from "./dynamic-tier-selection-controls";

vi.mock("react-i18next", () => ({
  useTranslation: () => ({ t: (key: string) => key }),
}));

function candidate(selection: Record<string, unknown>): DynamicAgentCandidate {
  return {
    position: 0,
    executionProfileId: "profile-1" as DynamicAgentCandidate["executionProfileId"],
    enabled: true,
    policies: { selection } as unknown as DynamicAgentCandidate["policies"],
  };
}

describe("dynamic tier selection controls", () => {
  afterEach(cleanup);

  it("offers saved order, round-robin and pace", () => {
    render(
      <DynamicTierSelectionControls
        candidate={candidate({ tier: { mode: "pace" } })}
        head
        onChange={() => {}}
      />,
    );
    const mode = screen.getByLabelText("agents:tierSelectionMode") as HTMLSelectElement;
    expect(mode.value).toBe("pace");
    expect(Array.from(mode.options).map((option) => option.value)).toEqual([
      "order",
      "round_robin",
      "pace",
    ]);
    expect(screen.getByText("agents:tierUsageUnknownHint")).toBeTruthy();
  });

  it("keeps an unsupported saved mode visible and writes the chosen mode", () => {
    const onChange = vi.fn();
    render(
      <DynamicTierSelectionControls
        candidate={candidate({ tier: { mode: "cost", on_failure: "next_tier" } })}
        head
        onChange={onChange}
      />,
    );
    const mode = screen.getByLabelText("agents:tierSelectionMode") as HTMLSelectElement;
    expect(mode.value).toBe("cost");
    fireEvent.change(mode, { target: { value: "round_robin" } });
    expect(onChange.mock.calls[0][0].policies.selection.tier).toEqual({
      mode: "round_robin",
      on_failure: "next_tier",
    });
  });

  it("renders nothing for a joined row", () => {
    const { container } = render(
      <DynamicTierSelectionControls
        candidate={candidate({ join_previous: true })}
        head={false}
        onChange={() => {}}
      />,
    );
    expect(container.innerHTML).toBe("");
  });
});
