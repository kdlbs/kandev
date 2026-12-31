import { createRef } from "react";
import type { Window as HappyDOMWindow } from "happy-dom";
import { act, cleanup, fireEvent, render, screen } from "@testing-library/react";
import { TooltipProvider } from "@kandev/ui/tooltip";
import { afterEach, describe, expect, it, vi } from "vitest";
import { ChatInputBody, type ChatInputBodyProps } from "./chat-input-body";
import { shouldShowCancelAgent } from "./types";
import { markEscapeClaimedByDialog } from "@/hooks/use-clarification-escape-guard";

const tipTapPropsMock = vi.hoisted(() => vi.fn());
const MOCK_TIPTAP_INPUT_TEST_ID = "mock-tiptap-input";
const initialWidth = window.innerWidth;
const viewport = (window as unknown as HappyDOMWindow).happyDOM;
const CHAT_INPUT_GLOW_TEST_ID = "chat-input-glow";

vi.mock("./tiptap-input", () => ({
  TipTapInput: (props: {
    onEscape?: (event: React.KeyboardEvent<HTMLTextAreaElement>) => void;
    shouldHandleEscape?: (event: KeyboardEvent) => boolean;
  }) => {
    tipTapPropsMock(props);
    return <textarea data-testid={MOCK_TIPTAP_INPUT_TEST_ID} onKeyDownCapture={props.onEscape} />;
  },
}));

vi.mock("./chat-input-toolbar", () => ({
  ChatInputToolbar: () => <div data-testid="mock-chat-input-toolbar" />,
}));

vi.mock("./context-items/context-zone", () => ({
  ContextZone: () => <div data-testid="mock-context-zone" />,
}));

afterEach(() => {
  cleanup();
  viewport.setWindowSize({ width: initialWidth });
  tipTapPropsMock.mockClear();
});

it("shows localized workspace recovery beside staged attachments", () => {
  const retry = vi.fn();
  render(
    <TooltipProvider>
      <ChatInputBody
        {...props({
          contextAreaProps: {
            hasContextZone: true,
            allItems: [],
            sessionId: "session-1",
            scopeError: true,
            onRetryScope: retry,
          },
        })}
      />
    </TooltipProvider>,
  );

  expect(screen.getByTestId("attachment-scope-error").textContent).toContain(
    "Could not find this task's workspace.",
  );
  fireEvent.click(screen.getByTestId("attachment-scope-retry"));
  expect(retry).toHaveBeenCalledOnce();
});

function props(overrides: Partial<ChatInputBodyProps> = {}): ChatInputBodyProps {
  return {
    containerRef: createRef<HTMLDivElement>(),
    height: 120,
    resizeHandleProps: { onMouseDown: vi.fn(), onDoubleClick: vi.fn() },
    isStarting: false,
    isAgentBusy: false,
    hasClarification: false,
    showRequestChangesTooltip: false,
    hasPendingComments: false,
    planModeEnabled: false,
    showFocusHint: false,
    needsRecovery: false,
    addFiles: vi.fn().mockResolvedValue(undefined),
    contextAreaProps: {
      hasContextZone: false,
      allItems: [],
      sessionId: "session-1",
    },
    editorAreaProps: {
      inputRef: createRef(),
      value: "",
      handleChange: vi.fn(),
      handleSubmitWithReset: vi.fn(),
      handleSendNowWithReset: vi.fn(),
      canSendNow: false,
      supportsSteering: false,
      inputPlaceholder: "Ask to make changes",
      isDisabled: false,
      submitDisabled: false,
      hasPendingAttachmentUploads: false,
      planModeEnabled: false,
      planModeAvailable: true,
      mcpServers: [],
      submitKey: "cmd_enter",
      setIsInputFocused: vi.fn(),
      sessionId: "session-1",
      detailActive: true,
      taskId: "task-1",
      planContextEnabled: false,
      addFiles: vi.fn().mockResolvedValue(undefined),
      fileInputRef: createRef(),
      showRequestChangesTooltip: false,
      isAgentBusy: false,
      onPlanModeChange: vi.fn(),
      taskDescription: "",
      isSending: false,
      onCancel: vi.fn(),
      contextCount: 0,
      contextPopoverOpen: false,
      setContextPopoverOpen: vi.fn(),
      contextFiles: [],
    },
    ...overrides,
  };
}

describe("ChatInputBody dialog Escape guard", () => {
  it("provides the active Escape eligibility to the dialog guard", () => {
    const initial = props();
    render(
      <TooltipProvider>
        <ChatInputBody
          {...initial}
          editorAreaProps={{
            ...initial.editorAreaProps,
            canCancelAgent: true,
            escapeCancelsAgent: true,
          }}
        />
      </TooltipProvider>,
    );

    const shouldHandleEscape = tipTapPropsMock.mock.lastCall?.[0]?.shouldHandleEscape;
    expect(shouldHandleEscape).toBeTypeOf("function");
    expect(shouldHandleEscape?.(new KeyboardEvent("keydown", { key: "Escape" }))).toBe(true);
    expect(shouldHandleEscape?.(new KeyboardEvent("keydown", { key: "Enter" }))).toBe(false);
  });

  it("handles Escape after its Quick Chat dialog claims the event", () => {
    const initial = props();
    const onCancel = vi.fn();
    render(
      <TooltipProvider>
        <ChatInputBody
          {...initial}
          editorAreaProps={{
            ...initial.editorAreaProps,
            canCancelAgent: true,
            escapeCancelsAgent: true,
            onCancel,
          }}
        />
      </TooltipProvider>,
    );

    const event = new KeyboardEvent("keydown", { key: "Escape", bubbles: true, cancelable: true });
    markEscapeClaimedByDialog(event);
    event.preventDefault();
    fireEvent(screen.getByTestId(MOCK_TIPTAP_INPUT_TEST_ID), event);

    expect(onCancel).toHaveBeenCalledOnce();
  });
});

describe("ChatInputBody Escape cancellation", () => {
  it("cancels a running turn on Escape from the composer", () => {
    const onCancel = vi.fn();
    render(
      <TooltipProvider>
        <ChatInputBody
          {...props({
            isAgentBusy: true,
            editorAreaProps: {
              ...props().editorAreaProps,
              isAgentBusy: true,
              canCancelAgent: true,
              escapeCancelsAgent: true,
              onCancel,
            },
          })}
        />
      </TooltipProvider>,
    );

    const editor = screen.getByTestId(MOCK_TIPTAP_INPUT_TEST_ID);
    editor.focus();
    const event = new KeyboardEvent("keydown", { key: "Escape", bubbles: true, cancelable: true });
    editor.dispatchEvent(event);

    expect(onCancel).toHaveBeenCalledOnce();
    expect(event.defaultPrevented).toBe(true);
  });

  it("prevents default only when cancelling a running turn", () => {
    const onCancel = vi.fn();
    render(
      <TooltipProvider>
        <ChatInputBody
          {...props({
            isAgentBusy: false,
            editorAreaProps: { ...props().editorAreaProps, isAgentBusy: false, onCancel },
          })}
        />
      </TooltipProvider>,
    );

    const editor = screen.getByTestId(MOCK_TIPTAP_INPUT_TEST_ID);
    editor.focus();
    const event = new KeyboardEvent("keydown", { key: "Escape", bubbles: true, cancelable: true });
    editor.dispatchEvent(event);
    expect(onCancel).not.toHaveBeenCalled();
    expect(event.defaultPrevented).toBe(false);
  });

  it("does not cancel by default when cancellation is available", () => {
    const onCancel = vi.fn();
    render(
      <TooltipProvider>
        <ChatInputBody
          {...props({
            editorAreaProps: {
              ...props().editorAreaProps,
              isAgentBusy: true,
              canCancelAgent: true,
              onCancel,
            },
          })}
        />
      </TooltipProvider>,
    );
    const event = new KeyboardEvent("keydown", { key: "Escape", bubbles: true, cancelable: true });
    screen.getByTestId(MOCK_TIPTAP_INPUT_TEST_ID).dispatchEvent(event);
    expect(onCancel).not.toHaveBeenCalled();
    expect(event.defaultPrevented).toBe(false);
  });
});

describe("ChatInputBody Escape cancellation eligibility", () => {
  it("uses cancel eligibility when the agent is running without queued-input busy state", () => {
    const onCancel = vi.fn();
    const base = props().editorAreaProps;
    render(
      <TooltipProvider>
        <ChatInputBody
          {...props({
            editorAreaProps: {
              ...base,
              isAgentBusy: false,
              canCancelAgent: true,
              escapeCancelsAgent: true,
              onCancel,
            },
          })}
        />
      </TooltipProvider>,
    );

    const editor = screen.getByTestId(MOCK_TIPTAP_INPUT_TEST_ID);
    editor.focus();
    const event = new KeyboardEvent("keydown", { key: "Escape", bubbles: true, cancelable: true });
    editor.dispatchEvent(event);
    expect(onCancel).toHaveBeenCalledOnce();
    expect(event.defaultPrevented).toBe(true);
  });

  it("lets Escape reach a pending clarification instead of cancelling", () => {
    const onCancel = vi.fn();
    const base = props().editorAreaProps;
    render(
      <TooltipProvider>
        <ChatInputBody
          {...props({
            editorAreaProps: {
              ...base,
              isAgentBusy: true,
              canCancelAgent: true,
              hasPendingClarification: true,
              escapeCancelsAgent: true,
              onCancel,
            },
          })}
        />
      </TooltipProvider>,
    );

    const editor = screen.getByTestId(MOCK_TIPTAP_INPUT_TEST_ID);
    editor.focus();
    const event = new KeyboardEvent("keydown", { key: "Escape", bubbles: true, cancelable: true });
    editor.dispatchEvent(event);
    expect(onCancel).not.toHaveBeenCalled();
    expect(event.defaultPrevented).toBe(false);
  });

  it("does not cancel on composing or repeated Escape keydowns", () => {
    const onCancel = vi.fn();
    render(
      <TooltipProvider>
        <ChatInputBody
          {...props({
            isAgentBusy: true,
            editorAreaProps: {
              ...props().editorAreaProps,
              isAgentBusy: true,
              canCancelAgent: true,
              escapeCancelsAgent: true,
              onCancel,
            },
          })}
        />
      </TooltipProvider>,
    );

    const editor = screen.getByTestId(MOCK_TIPTAP_INPUT_TEST_ID);
    editor.focus();
    const composingEvent = new KeyboardEvent("keydown", {
      key: "Escape",
      bubbles: true,
      cancelable: true,
    });
    Object.defineProperty(composingEvent, "keyCode", { value: 229 });
    editor.dispatchEvent(composingEvent);
    expect(onCancel).not.toHaveBeenCalled();
    fireEvent.keyDown(editor, { key: "Escape", repeat: true });
    expect(onCancel).not.toHaveBeenCalled();
  });
});

describe("ChatInputBody", () => {
  it("renders the running glow as a pointer-inert HTML pulse target", () => {
    render(
      <TooltipProvider>
        <ChatInputBody {...props({ isAgentBusy: true })} />
      </TooltipProvider>,
    );

    const glow = screen.getByTestId(CHAT_INPUT_GLOW_TEST_ID);
    expect(glow.tagName).toBe("SPAN");
    expect(glow.className).toContain("chat-input-glow-running");
    expect(glow.getAttribute("aria-hidden")).toBe("true");
    expect(glow.hasAttribute("data-compositor-pulse")).toBe(true);
  });

  it("uses the starting glow until the busy state takes precedence", () => {
    const { rerender } = render(
      <TooltipProvider>
        <ChatInputBody {...props({ isStarting: true })} />
      </TooltipProvider>,
    );

    expect(screen.getByTestId(CHAT_INPUT_GLOW_TEST_ID).className).toContain(
      "chat-input-glow-starting",
    );

    rerender(
      <TooltipProvider>
        <ChatInputBody {...props({ isStarting: true, isAgentBusy: true })} />
      </TooltipProvider>,
    );
    const busyGlow = screen.getByTestId(CHAT_INPUT_GLOW_TEST_ID);
    expect(busyGlow.className).toContain("chat-input-glow-running");
    expect(busyGlow.className).not.toContain("chat-input-glow-starting");
  });

  it("removes the glow target when the composer is settled", () => {
    render(
      <TooltipProvider>
        <ChatInputBody {...props()} />
      </TooltipProvider>,
    );

    expect(screen.queryByTestId(CHAT_INPUT_GLOW_TEST_ID)).toBeNull();
  });

  it("keeps the regular editor enabled while a structured clarification is pending", () => {
    render(
      <TooltipProvider>
        <ChatInputBody
          {...props({
            hasClarification: true,
          })}
        />
      </TooltipProvider>,
    );

    expect(tipTapPropsMock).toHaveBeenCalledWith(expect.objectContaining({ disabled: false }));
  });

  it("keeps entity references explicitly disabled unless the chat surface enables them", () => {
    render(
      <TooltipProvider>
        <ChatInputBody {...props()} />
      </TooltipProvider>,
    );

    expect(tipTapPropsMock).toHaveBeenCalledWith(
      expect.objectContaining({ entityReferencesEnabled: false }),
    );
  });
});

describe("ChatInputBody focus hint", () => {
  it("reserves right-side editable space while the focus hint is visible", () => {
    render(
      <TooltipProvider>
        <ChatInputBody {...props({ showFocusHint: true })} />
      </TooltipProvider>,
    );

    expect(screen.getByText("to focus")).toBeTruthy();
    expect(screen.getByTestId("chat-input-editor-shell").className).not.toContain("pr-28");
    expect(screen.getByTestId(MOCK_TIPTAP_INPUT_TEST_ID).parentElement?.className).toContain(
      "pr-28",
    );
  });

  it("leaves the corner to the startup recovery row", () => {
    render(
      <TooltipProvider>
        <ChatInputBody {...props({ showFocusHint: true, startupRecovery: <div /> })} />
      </TooltipProvider>,
    );

    expect(screen.queryByText("to focus")).toBeNull();
  });

  // @covers AC-UI-COMPOSER-FOCUS-HINT-001.1, AC-UI-COMPOSER-FOCUS-HINT-001.2
  it.each([393, 767, 768, 1024])("matches focus hint and padding to viewport width %i", (width) => {
    viewport.setWindowSize({ width });
    render(
      <TooltipProvider>
        <ChatInputBody {...props({ showFocusHint: true })} />
      </TooltipProvider>,
    );

    const hint = screen.queryByText("to focus");
    const editor = screen.getByTestId(MOCK_TIPTAP_INPUT_TEST_ID);
    expect(hint !== null).toBe(width >= 768);
    expect(editor.parentElement?.classList.contains("pr-28")).toBe(width >= 768);

    act(() => viewport.setWindowSize({ width: width < 768 ? 768 : 767 }));
    expect(screen.getByTestId(MOCK_TIPTAP_INPUT_TEST_ID)).toBe(editor);
    expect(screen.queryByText("to focus") !== null).toBe(width < 768);
    expect(editor.parentElement?.classList.contains("pr-28")).toBe(width < 768);
  });

  // @covers AC-UI-COMPOSER-FOCUS-HINT-001.3
  it("keeps the editor and draft when resizing across the phone boundary", () => {
    const inputProps = props({ isAgentBusy: true });
    inputProps.editorAreaProps.value = "Draft to preserve";
    const body = (
      <TooltipProvider>
        <ChatInputBody {...inputProps} />
      </TooltipProvider>
    );
    viewport.setWindowSize({ width: 768 });
    render(body);
    const editor = screen.getByTestId(MOCK_TIPTAP_INPUT_TEST_ID);

    // @covers AC-UI-PHONE-COMPOSER-001.11
    expect(screen.getByTestId(CHAT_INPUT_GLOW_TEST_ID)).toBeTruthy();
    act(() => viewport.setWindowSize({ width: 767 }));
    expect(screen.queryByTestId(CHAT_INPUT_GLOW_TEST_ID)).toBeNull();

    expect(screen.getByTestId(MOCK_TIPTAP_INPUT_TEST_ID)).toBe(editor);
    expect(tipTapPropsMock).toHaveBeenLastCalledWith(
      expect.objectContaining({ value: "Draft to preserve" }),
    );
  });

  it("does not reserve focus-hint space when the hint is hidden", () => {
    render(
      <TooltipProvider>
        <ChatInputBody {...props({ showFocusHint: false })} />
      </TooltipProvider>,
    );

    expect(screen.getByTestId("chat-input-editor-shell").className).not.toContain("pr-28");
    expect(screen.getByTestId(MOCK_TIPTAP_INPUT_TEST_ID).parentElement?.className).not.toContain(
      "pr-28",
    );
  });
});

describe("shouldShowCancelAgent", () => {
  const detachedClarification = { metadata: { agent_disconnected: true } } as never;
  const attachedClarification = {} as never;

  it.each([
    [
      "suppresses cancel for detached clarification while session is RUNNING",
      true,
      detachedClarification,
      false,
    ],
    [
      "suppresses cancel for detached clarification while session is WAITING",
      false,
      detachedClarification,
      false,
    ],
    [
      "keeps cancel for clarification without detached metadata",
      false,
      attachedClarification,
      true,
    ],
    ["shows cancel for a generating session with direct input", true, null, true],
    ["shows cancel for background work with direct input", true, null, true],
    ["shows cancel while the session is starting", true, null, true],
    ["shows cancel while the executor is preparing", true, null, true],
    ["hides cancel for an idle session", false, null, false],
  ])("%s", (_name, isWorking, pendingClarification, expected, sessionId = "session-1") => {
    expect(shouldShowCancelAgent(isWorking, pendingClarification, sessionId)).toBe(expected);
  });

  it("hides cancel when the session identity is missing", () => {
    expect(shouldShowCancelAgent(true, null, null)).toBe(false);
  });

  it("retains the connected clarification override while the session is settled", () => {
    expect(shouldShowCancelAgent(false, attachedClarification, "session-1")).toBe(true);
  });
});

// @covers AC-PLATFORM-REMOTE-CONTINUITY-005.12
describe("ChatInputBody refused send", () => {
  it.each([
    ["keep this draft", 1],
    ["", 0],
  ])("explains an Enter refusal only for a draft (%j)", (value, calls) => {
    const handleSubmitWithReset = vi.fn();
    const onRefusedSubmit = vi.fn();
    const base = props();
    render(
      <TooltipProvider>
        <ChatInputBody
          {...base}
          editorAreaProps={{
            ...base.editorAreaProps,
            value,
            submitDisabled: true,
            handleSubmitWithReset,
            onRefusedSubmit,
          }}
        />
      </TooltipProvider>,
    );

    const [editorProps] = tipTapPropsMock.mock.lastCall as [{ onSubmit: () => void }];
    act(() => editorProps.onSubmit());

    expect(onRefusedSubmit).toHaveBeenCalledTimes(calls);
    expect(handleSubmitWithReset).not.toHaveBeenCalled();
  });
});
