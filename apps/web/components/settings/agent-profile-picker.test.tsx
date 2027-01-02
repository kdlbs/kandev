import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { TooltipProvider } from "@kandev/ui/tooltip";
import { afterEach, describe, expect, it, vi } from "vitest";

import { AgentProfilePicker } from "./agent-profile-picker";
import type { AgentProfileOption } from "@/lib/state/slices/settings/types";

afterEach(() => cleanup());

const TEST_ID = "agent-profile-picker";
const PROFILE_ONE_ID = "p1";
const PASSTHROUGH_LABEL = "Passthrough profile";
const ARIA_ENABLED = "false";
const ARIA_DISABLED = "true";
const CONTEXT_PROFILE_LABEL = "Review profile";
const ARIA_DISABLED_ATTRIBUTE = "aria-disabled";

function profile(overrides: Partial<AgentProfileOption> = {}): AgentProfileOption {
  return {
    id: PROFILE_ONE_ID,
    label: "Profile One",
    agent_id: "agent-1",
    agent_name: "Agent One",
    cli_passthrough: false,
    ...overrides,
  };
}

describe("AgentProfilePicker disabledOptionReason", () => {
  it("leaves every option selectable when disabledOptionReason is not passed", () => {
    render(
      <TooltipProvider>
        <AgentProfilePicker
          profiles={[profile({ id: PROFILE_ONE_ID }), profile({ id: "p2", label: "Profile Two" })]}
          value=""
          onValueChange={vi.fn()}
          testId={TEST_ID}
        />
      </TooltipProvider>,
    );

    fireEvent.click(screen.getByTestId(TEST_ID));
    for (const option of screen.getAllByRole("option")) {
      expect(option.getAttribute(ARIA_DISABLED_ATTRIBUTE)).toBe(ARIA_ENABLED);
    }
  });

  it("marks a passthrough profile disabled with its reason while keeping it listed", () => {
    const onValueChange = vi.fn();
    render(
      <TooltipProvider>
        <AgentProfilePicker
          profiles={[
            profile({ id: PROFILE_ONE_ID, label: PASSTHROUGH_LABEL, cli_passthrough: true }),
            profile({ id: "p2", label: "Regular profile" }),
          ]}
          value=""
          onValueChange={onValueChange}
          testId={TEST_ID}
          disabledOptionReason={(p) => (p.cli_passthrough ? "Uses CLI passthrough" : undefined)}
        />
      </TooltipProvider>,
    );

    fireEvent.click(screen.getByTestId(TEST_ID));
    const options = screen.getAllByRole("option");
    expect(options.some((option) => option.textContent?.includes(PASSTHROUGH_LABEL))).toBe(true);
    expect(options.some((option) => option.textContent?.includes("Regular profile"))).toBe(true);

    const passthroughOption = options.find((o) => o.textContent?.includes(PASSTHROUGH_LABEL))!;
    const regularOption = options.find((o) => o.textContent?.includes("Regular profile"))!;
    expect(passthroughOption.getAttribute(ARIA_DISABLED_ATTRIBUTE)).toBe(ARIA_DISABLED);
    expect(passthroughOption.textContent).toContain("Uses CLI passthrough");
    expect(regularOption.getAttribute(ARIA_DISABLED_ATTRIBUTE)).toBe(ARIA_ENABLED);

    fireEvent.click(passthroughOption);
    expect(onValueChange).not.toHaveBeenCalled();
    fireEvent.click(regularOption);
    expect(onValueChange).toHaveBeenCalledWith("p2");
  });

  it("shows a stored disabled profile as the current selection instead of an unavailable entry", () => {
    render(
      <TooltipProvider>
        <AgentProfilePicker
          profiles={[
            profile({ id: PROFILE_ONE_ID, label: PASSTHROUGH_LABEL, cli_passthrough: true }),
          ]}
          value={PROFILE_ONE_ID}
          onValueChange={vi.fn()}
          testId={TEST_ID}
          disabledOptionReason={(p) => (p.cli_passthrough ? "Uses CLI passthrough" : undefined)}
        />
      </TooltipProvider>,
    );

    expect(screen.getByTestId(TEST_ID).textContent).toContain(PASSTHROUGH_LABEL);
    fireEvent.click(screen.getByTestId(TEST_ID));
    expect(screen.getAllByRole("option")).toHaveLength(1);
  });
});

describe("AgentProfilePicker disabled", () => {
  it("disables the trigger and blocks selection when disabled is true (AC-004.6)", () => {
    const onValueChange = vi.fn();
    render(
      <TooltipProvider>
        <AgentProfilePicker
          profiles={[profile({ id: PROFILE_ONE_ID })]}
          value={PROFILE_ONE_ID}
          onValueChange={onValueChange}
          testId={TEST_ID}
          disabled
        />
      </TooltipProvider>,
    );

    const trigger = screen.getByTestId(TEST_ID);
    expect(trigger.hasAttribute("disabled")).toBe(true);
    fireEvent.click(trigger);
    expect(screen.queryByRole("option")).toBeNull();
  });

  it("stays interactive when disabled is not passed", () => {
    render(
      <TooltipProvider>
        <AgentProfilePicker
          profiles={[profile({ id: PROFILE_ONE_ID })]}
          value=""
          onValueChange={vi.fn()}
          testId={TEST_ID}
        />
      </TooltipProvider>,
    );

    expect(screen.getByTestId(TEST_ID).hasAttribute("disabled")).toBe(false);
  });
});

describe("AgentProfilePicker profile context", () => {
  it("shows the agent in the trigger and the agent and model in searchable option lines", () => {
    render(
      <TooltipProvider>
        <AgentProfilePicker
          profiles={[
            profile({
              id: "profile-1",
              label: CONTEXT_PROFILE_LABEL,
              agent_name: "Codex",
              model: "6.3 Astra",
            }),
          ]}
          value="profile-1"
          onValueChange={vi.fn()}
          testId={TEST_ID}
          searchPlaceholder="Search profiles"
        />
      </TooltipProvider>,
    );

    const trigger = screen.getByTestId(TEST_ID);
    expect(trigger.textContent).toContain(CONTEXT_PROFILE_LABEL);
    expect(trigger.textContent).toContain("Codex");
    expect(trigger.textContent).not.toContain("6.3 Astra");

    fireEvent.click(trigger);
    const option = screen.getByRole("option");
    expect(option.textContent).toContain(CONTEXT_PROFILE_LABEL);
    expect(option.textContent).toContain("Codex");
    expect(option.textContent).toContain("6.3 Astra");

    fireEvent.change(screen.getByPlaceholderText("Search profiles"), {
      target: { value: "6.3 Astra" },
    });
    expect(screen.getByRole("option").textContent).toContain(CONTEXT_PROFILE_LABEL);
  });

  it("does not repeat agent and model values already present in the profile name", () => {
    render(
      <TooltipProvider>
        <AgentProfilePicker
          profiles={[
            profile({
              id: "profile-1",
              label: "Claude Opus profile",
              agent_name: "Claude",
              model: "Opus",
            }),
          ]}
          value=""
          onValueChange={vi.fn()}
          testId={TEST_ID}
        />
      </TooltipProvider>,
    );

    fireEvent.click(screen.getByTestId(TEST_ID));
    expect(screen.getByRole("option").textContent?.match(/Claude/g)).toHaveLength(1);
    expect(screen.getByRole("option").textContent?.match(/Opus/g)).toHaveLength(1);
  });

  it("keeps the empty choice first and a filtered saved value visible without changing it", () => {
    const onValueChange = vi.fn();
    render(
      <TooltipProvider>
        <AgentProfilePicker
          profiles={[profile({ id: "profile-1", label: "Unavailable profile" })]}
          value="profile-1"
          onValueChange={onValueChange}
          testId={TEST_ID}
          fallback={{ value: "none", label: "No default" }}
          profileFilter={() => false}
          unavailableLabel="Unavailable saved profile"
        />
      </TooltipProvider>,
    );

    fireEvent.click(screen.getByTestId(TEST_ID));
    const options = screen.getAllByRole("option");
    expect(options[0].textContent).toContain("No default");
    expect(options[1].textContent).toContain("Unavailable saved profile");
    expect(options[1].getAttribute(ARIA_DISABLED_ATTRIBUTE)).toBe(ARIA_DISABLED);
    expect(onValueChange).not.toHaveBeenCalled();
  });

  it("opens from the keyboard and selects the next profile", () => {
    const onValueChange = vi.fn();
    render(
      <TooltipProvider>
        <AgentProfilePicker
          profiles={[profile({ id: "profile-1", label: "Keyboard profile" })]}
          value=""
          onValueChange={onValueChange}
          testId={TEST_ID}
          fallback={{ value: "none", label: "No default" }}
          searchPlaceholder="Search profiles"
        />
      </TooltipProvider>,
    );

    fireEvent.keyDown(screen.getByTestId(TEST_ID), { key: "ArrowDown" });
    const search = screen.getByPlaceholderText("Search profiles");
    fireEvent.keyDown(search, { key: "ArrowDown" });
    fireEvent.keyDown(search, { key: "Enter" });

    expect(onValueChange).toHaveBeenCalledWith("profile-1");
  });
});
