import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";

const mocks = vi.hoisted(() => ({ touch: false, mobile: false }));

vi.mock("@/hooks/use-compact-task-chrome", () => ({
  useTouchDrawer: () => mocks.touch,
}));

vi.mock("@/hooks/use-responsive-breakpoint", () => ({
  useResponsiveBreakpoint: () => ({ isMobile: mocks.mobile }),
}));

import {
  QuickChatEnvironmentAction,
  type QuickChatEnvironmentOption,
} from "./quick-chat-environment-action";

const sshDisabledReason = "Agent is not configured on SSH · build-box.";

const options: QuickChatEnvironmentOption[] = [
  { value: "docker", label: "Docker · default" },
  {
    value: "ssh",
    label: "SSH · build-box",
    disabled: true,
    disabledReason: sshDisabledReason,
    description: sshDisabledReason,
    disabledReasonInLabel: true,
    renderLabel: () => (
      <span>
        SSH · build-box
        <span>{sshDisabledReason}</span>
      </span>
    ),
  },
];

function renderAction(onValueChange = vi.fn(), optionList: QuickChatEnvironmentOption[] = options) {
  return {
    onValueChange,
    ...render(
      <QuickChatEnvironmentAction
        options={optionList}
        value="docker"
        disabled={false}
        placeholder="Choose environment"
        onValueChange={onValueChange}
      />,
    ),
  };
}

afterEach(() => {
  cleanup();
  mocks.touch = false;
  mocks.mobile = false;
});

describe("QuickChatEnvironmentAction", () => {
  it("keeps incompatible profiles visible with their disabled reason on desktop", async () => {
    renderAction();
    fireEvent.click(screen.getByTestId("quick-chat-environment"));

    const disabledOption = await screen.findByRole("option", { name: /SSH · build-box/ });
    expect(disabledOption.getAttribute("aria-disabled")).toBe("true");
    expect(screen.getAllByText(sshDisabledReason)).toHaveLength(1);
  });

  it("opens a phone sheet with disabled reasons and selects an available profile", async () => {
    mocks.mobile = true;
    const { onValueChange } = renderAction();
    const trigger = screen.getByTestId("quick-chat-environment");
    expect(trigger.className).toContain("[@media(pointer:coarse)]:min-h-11");
    fireEvent.click(trigger);

    expect(await screen.findByTestId("quick-chat-environment-sheet")).toBeTruthy();
    expect(await screen.findByText(sshDisabledReason)).toBeTruthy();
    const dockerOption = screen.getByRole("option", { name: "Docker · default" });
    fireEvent.click(dockerOption);

    expect(onValueChange).toHaveBeenCalledWith("docker");
  });

  it("hides an executor badge when it repeats the environment label in the phone sheet", async () => {
    mocks.mobile = true;
    renderAction(vi.fn(), [
      {
        value: "local",
        label: "Local",
        executorLabel: "Local",
        renderLabel: () => (
          <span>
            Local <span data-testid="executor-badge">Local</span>
          </span>
        ),
      },
    ]);
    fireEvent.click(screen.getByTestId("quick-chat-environment"));

    const localOption = await screen.findByRole("option", { name: "Local" });
    expect(localOption.textContent?.trim()).toBe("Local");
    expect(screen.queryByTestId("executor-badge")).toBeNull();
  });
});
