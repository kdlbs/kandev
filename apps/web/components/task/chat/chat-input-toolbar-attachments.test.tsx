import { describe, it, expect, vi, afterEach, beforeEach } from "vitest";
import { render, screen, fireEvent, cleanup } from "@testing-library/react";
import { StateProvider } from "@/components/state-provider";
import type { ChatInputToolbarProps } from "./chat-input-toolbar";

const ATTACHMENTS_BUTTON_TEST_ID = "chat-attachments-button";
const SUBMIT_MESSAGE_BUTTON_TEST_ID = "submit-message-button";

const responsiveMock = vi.hoisted(() => ({
  breakpoint: "desktop" as "mobile" | "tablet" | "compactDesktop" | "desktop",
}));

afterEach(() => {
  cleanup();
});

beforeEach(() => {
  responsiveMock.breakpoint = "desktop";
});

vi.mock("@/hooks/use-responsive-breakpoint", () => ({
  useResponsiveBreakpoint: () => ({
    breakpoint: responsiveMock.breakpoint,
    isMobile: responsiveMock.breakpoint === "mobile",
    isTablet: responsiveMock.breakpoint === "tablet",
    isDesktop:
      responsiveMock.breakpoint === "compactDesktop" || responsiveMock.breakpoint === "desktop",
    isCompactDesktop: responsiveMock.breakpoint === "compactDesktop",
    isFullDesktop: responsiveMock.breakpoint === "desktop",
    isFinePointer: true,
    usesDesktopWorkbench:
      responsiveMock.breakpoint === "compactDesktop" || responsiveMock.breakpoint === "desktop",
  }),
}));

vi.mock("@kandev/ui/tooltip", () => ({
  Tooltip: ({ children }: { children: React.ReactNode }) => <>{children}</>,
  TooltipTrigger: ({ children }: { children: React.ReactNode }) => <>{children}</>,
  TooltipContent: ({ children }: { children: React.ReactNode }) => <>{children}</>,
  TooltipProvider: ({ children }: { children: React.ReactNode }) => <>{children}</>,
}));

vi.mock("@/components/keyboard-shortcut-tooltip", () => ({
  KeyboardShortcutTooltip: ({ children }: { children: React.ReactNode }) => <>{children}</>,
}));

vi.mock("@/components/task/model-selector", () => ({
  ModelSelector: ({
    renderPhoneControls,
  }: {
    renderPhoneControls?: (model: React.ReactNode) => React.ReactNode;
  }) => {
    const model = (
      <button type="button" data-testid="mock-model-selector">
        model
      </button>
    );
    return renderPhoneControls ? renderPhoneControls(model) : model;
  },
}));

vi.mock("@/components/task/mode-selector", () => ({
  ModeSelector: () => (
    <button type="button" data-testid="mock-mode-selector">
      mode
    </button>
  ),
}));

vi.mock("@/components/task/sessions-dropdown", () => ({
  SessionsDropdown: () => (
    <button type="button" data-testid="mock-sessions-dropdown">
      sessions
    </button>
  ),
}));

vi.mock("@/components/task/chat/token-usage-display", () => ({
  TokenUsageDisplay: () => <span data-testid="mock-token-usage" />,
}));

vi.mock("@/components/enhance-prompt-button", () => ({
  EnhancePromptButton: () => <button type="button">Enhance</button>,
}));

vi.mock("./context-popover", () => ({
  ContextPopover: ({ trigger }: { trigger: React.ReactNode }) => <>{trigger}</>,
}));

vi.mock("./implement-plan-button", () => ({
  ImplementPlanButton: () => (
    <button type="button" data-testid="mock-implement-plan-button">
      Implement plan
    </button>
  ),
}));

vi.mock("./reset-context-button", () => ({
  ResetContextButton: () => (
    <button type="button" data-testid="reset-context-button">
      Reset context
    </button>
  ),
}));

vi.mock("./chat-input-plugin-actions", () => ({
  ChatInputPluginActions: () => null,
}));

import { ChatInputToolbar } from "./chat-input-toolbar";

function renderAttachmentsToolbar(overrides: Partial<ChatInputToolbarProps> = {}) {
  return render(
    <StateProvider>
      <ChatInputToolbar
        planModeEnabled={false}
        onPlanModeChange={() => {}}
        sessionId="s1"
        taskId="t1"
        taskDescription=""
        isAgentBusy
        hasContent
        isDisabled={false}
        isSending={false}
        onCancel={() => {}}
        onSubmit={() => {}}
        toolbarVariant="attachments"
        onAttachFiles={() => {}}
        {...overrides}
      />
    </StateProvider>,
  );
}

function renderStandardToolbar(overrides: Partial<ChatInputToolbarProps> = {}) {
  return render(
    <StateProvider>
      <ChatInputToolbar
        planModeEnabled={false}
        onPlanModeChange={() => {}}
        sessionId="s1"
        taskId="t1"
        taskDescription=""
        isAgentBusy={false}
        hasContent
        isDisabled={false}
        isSending={false}
        onCancel={() => {}}
        onSubmit={() => {}}
        hidePlanMode={false}
        mcpServers={["filesystem"]}
        contextCount={2}
        onAttachFiles={() => {}}
        onEnhancePrompt={() => {}}
        isUtilityConfigured
        {...overrides}
      />
    </StateProvider>,
  );
}

function expectStandardControls({ includeSessions = true } = {}) {
  const testIds = [
    ATTACHMENTS_BUTTON_TEST_ID,
    "chat-context-button",
    "plan-mode-toggle-button",
    "mock-model-selector",
  ];
  if (includeSessions) testIds.push("mock-sessions-dropdown");
  for (const testId of testIds) {
    expect(screen.getByTestId(testId)).toBeTruthy();
  }
}

function expectTouchSized(control: HTMLElement) {
  const classes = control.className.split(/\s+/);
  const hasSquareTarget = classes.includes("size-11");
  const hasMinimumTarget = classes.includes("min-h-11") && classes.includes("min-w-11");
  expect(hasSquareTarget || hasMinimumTarget).toBe(true);
}

describe("ChatInputToolbar attachment variant", () => {
  it("leads with the attach control and keeps submit trailing", () => {
    const onAttachFiles = vi.fn();
    renderAttachmentsToolbar({ onAttachFiles });

    const attach = screen.getByTestId(ATTACHMENTS_BUTTON_TEST_ID);
    const submit = screen.getByTestId(SUBMIT_MESSAGE_BUTTON_TEST_ID);
    expect(attach.compareDocumentPosition(submit) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    expect(screen.queryByTestId("plan-mode-toggle-button")).toBeNull();
    expect(screen.queryByTestId("chat-context-button")).toBeNull();
    expect(screen.queryByTestId("chat-input-toolbar")).toBeNull();
    expect(screen.queryByTestId("mobile-chat-input-toolbar")).toBeNull();

    fireEvent.click(attach);
    expect(onAttachFiles).toHaveBeenCalledTimes(1);
  });

  it("hides the attach control for the minimal variant", () => {
    renderAttachmentsToolbar({ toolbarVariant: "minimal", onAttachFiles: vi.fn() });

    expect(screen.queryByTestId(ATTACHMENTS_BUTTON_TEST_ID)).toBeNull();
    expect(screen.getByTestId(SUBMIT_MESSAGE_BUTTON_TEST_ID)).toBeTruthy();
  });

  it("gives phone attachment and submit controls 44px touch targets", () => {
    responsiveMock.breakpoint = "mobile";
    renderAttachmentsToolbar();

    expectTouchSized(screen.getByTestId(ATTACHMENTS_BUTTON_TEST_ID));
    expectTouchSized(screen.getByTestId(SUBMIT_MESSAGE_BUTTON_TEST_ID));
  });
});

describe("ChatInputToolbar standard fallback", () => {
  it("keeps desktop standard controls when a forwarded toolbarVariant is undefined", () => {
    renderStandardToolbar({ toolbarVariant: undefined });

    expect(screen.getByTestId("chat-input-toolbar")).toBeTruthy();
    expectStandardControls();
  });

  it("keeps mobile standard controls when a forwarded toolbarVariant is undefined", () => {
    responsiveMock.breakpoint = "mobile";
    renderStandardToolbar({ toolbarVariant: undefined });

    expect(screen.getByTestId("mobile-chat-input-toolbar")).toBeTruthy();
    expect(screen.getByTestId(ATTACHMENTS_BUTTON_TEST_ID)).toBeTruthy();
    expect(screen.getByTestId("phone-composer-more")).toBeTruthy();
    expect(screen.getByTestId("mock-model-selector")).toBeTruthy();
    expect(screen.queryByTestId("mock-sessions-dropdown")).toBeNull();
  });
});
