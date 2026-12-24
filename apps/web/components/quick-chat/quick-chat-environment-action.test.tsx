import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { TooltipProvider } from "@kandev/ui/tooltip";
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

const ENVIRONMENT_LABEL = "Environment";
const CHOOSE_ENVIRONMENT = "Choose environment";
const SSH_LABEL = "SSH · build-box";
const DOCKER_VALUE = "docker";
const DOCKER_LABEL = "Docker · default";
const ENVIRONMENT_TEST_ID = "quick-chat-environment";
const sshDisabledReason = "Agent is not configured on SSH · build-box.";

const options: QuickChatEnvironmentOption[] = [
  { value: DOCKER_VALUE, label: DOCKER_LABEL },
  {
    value: "ssh",
    label: SSH_LABEL,
    disabled: true,
    disabledReason: sshDisabledReason,
    description: sshDisabledReason,
    disabledReasonInLabel: true,
    renderLabel: () => (
      <span>
        {SSH_LABEL}
        <span>{sshDisabledReason}</span>
      </span>
    ),
  },
];

function renderAction(
  onValueChange = vi.fn(),
  optionList: QuickChatEnvironmentOption[] = options,
  value = DOCKER_VALUE,
) {
  return {
    onValueChange,
    ...render(
      <TooltipProvider>
        <QuickChatEnvironmentAction
          options={optionList}
          value={value}
          disabled={false}
          placeholder={CHOOSE_ENVIRONMENT}
          onValueChange={onValueChange}
        />
      </TooltipProvider>,
    ),
  };
}

afterEach(() => {
  cleanup();
  mocks.touch = false;
  mocks.mobile = false;
});

describe("QuickChatEnvironmentAction", () => {
  it("uses one code-monitor icon and exposes the action name and current environment", async () => {
    renderAction();
    const trigger = screen.getByTestId(ENVIRONMENT_TEST_ID);

    expect(trigger.getAttribute("aria-label")).toBe(ENVIRONMENT_LABEL);
    expect(trigger.textContent).toBe("");
    expect(trigger.querySelector("svg")).not.toBeNull();
    expect(trigger.getAttribute("data-size")).toBe("icon");
    expect(trigger.className).toContain("size-7");
    expect(trigger.className).toContain("phone-action");
    const describedBy = trigger.getAttribute("aria-describedby");
    expect(describedBy).toBeTruthy();
    expect(document.getElementById(describedBy!)?.textContent).toBe(DOCKER_LABEL);

    fireEvent.focus(trigger);
    const tooltip = await screen.findByRole("tooltip");
    expect(tooltip.textContent).toContain(ENVIRONMENT_LABEL);
    expect(tooltip.textContent).toContain(DOCKER_LABEL);
  });

  it("uses the choose-environment hint in its description and tooltip while no profile is selected", async () => {
    renderAction(vi.fn(), options, "");
    const trigger = screen.getByTestId(ENVIRONMENT_TEST_ID);
    const describedBy = trigger.getAttribute("aria-describedby");
    expect(describedBy).toBeTruthy();
    expect(document.getElementById(describedBy!)?.textContent).toBe(CHOOSE_ENVIRONMENT);

    fireEvent.focus(trigger);
    const tooltip = await screen.findByRole("tooltip");
    expect(tooltip.textContent).toContain(ENVIRONMENT_LABEL);
    expect(tooltip.textContent).toContain(CHOOSE_ENVIRONMENT);
  });

  it("keeps incompatible profiles visible with their disabled reason on desktop", async () => {
    renderAction();
    fireEvent.click(screen.getByTestId(ENVIRONMENT_TEST_ID));

    const disabledOption = await screen.findByRole("option", { name: new RegExp(SSH_LABEL) });
    expect(disabledOption.getAttribute("aria-disabled")).toBe("true");
    expect(screen.getAllByText(sshDisabledReason)).toHaveLength(1);
  });

  it("opens a phone sheet with disabled reasons and selects an available profile", async () => {
    mocks.mobile = true;
    const { onValueChange } = renderAction();
    const trigger = screen.getByTestId(ENVIRONMENT_TEST_ID);
    expect(trigger.className).toContain("phone-action");
    fireEvent.click(trigger);

    expect(await screen.findByTestId("quick-chat-environment-sheet")).toBeTruthy();
    expect(await screen.findByText(sshDisabledReason)).toBeTruthy();
    const dockerOption = screen.getByRole("option", { name: DOCKER_LABEL });
    fireEvent.click(dockerOption);

    expect(onValueChange).toHaveBeenCalledWith(DOCKER_VALUE);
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
    fireEvent.click(screen.getByTestId(ENVIRONMENT_TEST_ID));

    const localOption = await screen.findByRole("option", { name: "Local" });
    expect(localOption.textContent?.trim()).toBe("Local");
    expect(screen.queryByTestId("executor-badge")).toBeNull();
  });
});
