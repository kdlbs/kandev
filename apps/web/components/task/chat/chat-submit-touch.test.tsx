import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { TooltipProvider } from "@kandev/ui/tooltip";
import { SHORTCUTS } from "@/lib/keyboard/constants";
import { SubmitButton } from "./chat-input-toolbar-primitives";

vi.mock("@/components/state-provider", () => ({
  useAppStore: () => false,
  useAppStoreApi: () => ({ getState: () => ({ chatInput: { cancellingBySessionId: {} } }) }),
}));
vi.mock("./composer-disclosure", () => ({ useComposerActivity: () => {} }));
vi.mock("./chat-submit-plugin-decoration", () => ({ ChatSubmitPluginDecoration: () => null }));
afterEach(cleanup);

const SUBMIT_MESSAGE_BUTTON = "submit-message-button";

function mobileSubmitButton(
  onSubmit: () => void,
  { isDisabled = false, isAgentBusy = false, planModeEnabled = false } = {},
) {
  return (
    <TooltipProvider>
      <SubmitButton
        isAgentBusy={isAgentBusy}
        sessionId={null}
        taskId={null}
        hasContent
        isDisabled={isDisabled}
        isSending={false}
        planModeEnabled={planModeEnabled}
        onCancel={() => {}}
        onSubmit={onSubmit}
        submitShortcut={SHORTCUTS.SUBMIT}
        presentation="mobile"
      />
    </TooltipProvider>
  );
}

it("keeps the mobile submit target mounted through readiness changes", () => {
  const onSubmit = vi.fn();
  const view = render(mobileSubmitButton(onSubmit));
  const target = screen.getByTestId(SUBMIT_MESSAGE_BUTTON);
  view.rerender(mobileSubmitButton(onSubmit, { isDisabled: true }));
  expect(screen.getByTestId(SUBMIT_MESSAGE_BUTTON)).toBe(target);
  expect((target as HTMLButtonElement).disabled).toBe(true);
  view.rerender(mobileSubmitButton(onSubmit));
  expect(screen.getByTestId(SUBMIT_MESSAGE_BUTTON)).toBe(target);
  fireEvent.click(target);
  expect(onSubmit).toHaveBeenCalledTimes(1);
});

// @covers AC-UI-COMPOSER-SEND-A11Y-001.1
it.each([
  { name: "Send", isAgentBusy: false, planModeEnabled: false },
  { name: "Queue message", isAgentBusy: true, planModeEnabled: false },
  { name: "Request plan changes", isAgentBusy: false, planModeEnabled: true },
  { name: "Queue message", isAgentBusy: true, planModeEnabled: true },
])("names the mobile submit button $name (busy=$isAgentBusy, plan=$planModeEnabled)", (action) => {
  render(mobileSubmitButton(vi.fn(), action));

  expect(screen.getByRole("button", { name: action.name })).toBe(
    screen.getByTestId(SUBMIT_MESSAGE_BUTTON),
  );
});
