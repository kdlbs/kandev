import { useEffect } from "react";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { useCommandPanelShortcuts } from "@/hooks/use-command-panel-shortcuts";
import { ShortcutTargetProvider, useShortcutTargets } from "@/lib/keyboard/shortcut-targets";
import { CanvasPage } from "./canvas-page";
import { WEB_APP_STARTUP_RESULT_TYPE, WEB_APP_STARTUP_VERSION } from "./web-app-startup";

const responsive = { isMobile: false };

vi.mock("@/hooks/use-responsive-breakpoint", () => ({
  useResponsiveBreakpoint: () => responsive,
}));

const setMode = vi.fn();
const setOpen = vi.fn();
const setSearch = vi.fn();
let keyboardShortcuts: Record<string, { key: string; modifiers?: { ctrl: boolean } }> = {};

function ShortcutTestHost() {
  useCommandPanelShortcuts({
    open: false,
    mode: "commands",
    workspaceSearchAvailable: false,
    setMode,
    setOpen,
    setSearch,
  });
  return null;
}

function ReleaseListener({ onKeyUp }: { onKeyUp: (event: KeyboardEvent) => void }) {
  const targets = useShortcutTargets();
  useEffect(() => targets.listen("keyup", onKeyUp), [targets, onKeyUp]);
  return null;
}

vi.mock("@/components/state-provider", () => ({
  useAppStore: (
    select: (state: { userSettings: { keyboardShortcuts: typeof keyboardShortcuts } }) => unknown,
  ) => select({ userSettings: { keyboardShortcuts } }),
}));

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
  keyboardShortcuts = {};
  responsive.isMobile = false;
});

describe("CanvasPage", () => {
  it("renders a full-height host and forwards runtime and load lifecycle props", async () => {
    const onLoad = vi.fn();
    render(
      <CanvasPage
        runtimeUrl="/api/v1/plugins/web-apps/runtime/capability/"
        title="Task board"
        onLoad={onLoad}
      />,
    );

    const page = screen.getByTestId("canvas-page");
    expect(page.className).toContain("h-full");
    expect(page.className).toContain("min-h-0");
    expect(page.className).toContain("min-w-0");
    expect(page.className).toContain("overflow-hidden");

    const frame = screen.getByTitle("Task board") as HTMLIFrameElement;
    expect(frame.getAttribute("src")).toContain("/api/v1/plugins/web-apps/runtime/");
    expect(screen.getByRole("status").closest("iframe")).toBeNull();

    const postMessage = vi.fn();
    Object.defineProperty(frame, "contentWindow", {
      configurable: true,
      value: { postMessage },
    });
    fireEvent.load(frame);
    const probe = postMessage.mock.calls.find(
      ([value]) => value?.type === "kandev.web_app.startup_probe",
    )?.[0];
    expect(probe).toBeDefined();
    window.dispatchEvent(
      new MessageEvent("message", {
        data: {
          type: WEB_APP_STARTUP_RESULT_TYPE,
          version: WEB_APP_STARTUP_VERSION,
          nonce: probe.nonce,
          result: "ready",
        },
        source: frame.contentWindow,
      }),
    );
    await waitFor(() => expect(onLoad).toHaveBeenCalledOnce());
    await waitFor(() => expect(screen.queryByRole("status")).toBeNull());
  });

  it("keeps the unavailable host state outside the iframe", () => {
    render(<CanvasPage title="Canvas" />);

    expect(screen.queryByTitle("Canvas")).toBeNull();
    expect(screen.getByRole("alert").closest("iframe")).toBeNull();
  });

  it("delegates phone safe-area behavior to WebAppFrame", () => {
    responsive.isMobile = true;
    render(<CanvasPage runtimeUrl="/runtime/phone/" title="Canvas" />);

    const frame = screen.getByTestId("web-app-frame");
    expect(frame.dataset.mobile).toBe("true");
    expect(frame.className).toContain("pb-[env(safe-area-inset-bottom)]");
  });
});

describe("Canvas shortcuts", () => {
  // @covers AC-CANVASES-KEYBOARD-002.1, AC-CANVASES-KEYBOARD-002.2, AC-CANVASES-KEYBOARD-002.3
  it("applies host Command Panel bindings to both canvases and preserves guest input", () => {
    const makeUI = () => (
      <ShortcutTargetProvider>
        <CanvasPage title="First" runtimeUrl="about:blank" />
        <CanvasPage title="Second" runtimeUrl="about:blank" />
        <ShortcutTestHost />
      </ShortcutTargetProvider>
    );
    const view = render(makeUI());
    const first = screen.getByTitle("First") as HTMLIFrameElement;
    const second = screen.getByTitle("Second") as HTMLIFrameElement;
    fireEvent.load(first);
    fireEvent.load(second);
    const input = first.contentDocument!.createElement("input");
    first.contentDocument!.body.append(input);

    fireEvent.keyDown(input, { key: "p", ctrlKey: true });
    expect(setOpen).toHaveBeenCalledExactlyOnceWith(true);
    fireEvent.keyDown(second.contentDocument!, { key: "k", metaKey: true });
    expect(setOpen).toHaveBeenCalledTimes(2);
    fireEvent.keyDown(input, { key: "k", ctrlKey: true, shiftKey: true });
    fireEvent.keyDown(input, { key: "k", metaKey: true, isComposing: true });
    input.addEventListener("keydown", (event) => event.preventDefault(), { once: true });
    fireEvent.keyDown(input, { key: "p", ctrlKey: true });
    expect(setOpen).toHaveBeenCalledTimes(2);

    keyboardShortcuts = {
      SEARCH: { key: "" },
      COMMAND_PANEL: { key: "j", modifiers: { ctrl: true } },
    };
    view.rerender(makeUI());
    fireEvent.keyDown(input, { key: "p", ctrlKey: true });
    fireEvent.keyDown(input, { key: "k", metaKey: true });
    expect(setOpen).toHaveBeenCalledTimes(2);
    fireEvent.keyDown(input, { key: "j", ctrlKey: true });
    expect(setOpen).toHaveBeenCalledTimes(3);

    keyboardShortcuts = { SEARCH: { key: "x" } };
    view.rerender(makeUI());
    const textarea = first.contentDocument!.createElement("textarea");
    const editor = first.contentDocument!.createElement("div");
    Object.defineProperty(editor, "isContentEditable", { value: true });
    first.contentDocument!.body.append(textarea, editor);
    for (const editable of [input, textarea, editor]) {
      expect(fireEvent.keyDown(editable, { key: "x", shiftKey: true })).toBe(true);
      expect(fireEvent.keyDown(editable, { key: "x" })).toBe(true);
    }
    expect(setOpen).toHaveBeenCalledTimes(3);
  });

  it("preserves editing keys bound to host shortcuts", () => {
    keyboardShortcuts = { SEARCH: { key: "Backspace" } };
    render(
      <ShortcutTargetProvider>
        <CanvasPage title="Canvas" runtimeUrl="about:blank" />
        <ShortcutTestHost />
      </ShortcutTargetProvider>,
    );
    const frame = screen.getByTitle("Canvas") as HTMLIFrameElement;
    fireEvent.load(frame);
    const guest = frame.contentDocument!;
    const input = guest.createElement("input");
    guest.body.append(input);

    const shadowHost = guest.body.appendChild(guest.createElement("div"));
    const shadowInput = shadowHost
      .attachShadow({ mode: "open" })
      .appendChild(guest.createElement("input"));
    expect(fireEvent.keyDown(shadowInput, { key: "Backspace", composed: true })).toBe(true);
    expect(fireEvent.keyDown(input, { key: "Backspace" })).toBe(true);
    expect(setOpen).not.toHaveBeenCalled();
    fireEvent.keyDown(guest.body, { key: "Backspace" });
    expect(setOpen).toHaveBeenCalledExactlyOnceWith(true);
  });

  // @covers AC-CANVASES-KEYBOARD-002.4
  it("delivers native release events and cleans up replaced documents and subscriptions", () => {
    const onKeyUp = vi.fn();
    const makeUI = (listening: boolean) => (
      <ShortcutTargetProvider>
        <CanvasPage title="Canvas" runtimeUrl="about:blank" />
        {listening && <ReleaseListener onKeyUp={onKeyUp} />}
      </ShortcutTargetProvider>
    );
    const view = render(makeUI(true));
    const frame = screen.getByTitle("Canvas") as HTMLIFrameElement;
    const oldDocument = frame.contentDocument!;
    fireEvent.load(frame);
    const nextDocument = document.implementation.createHTMLDocument();
    Object.defineProperty(frame, "contentDocument", { value: nextDocument });
    fireEvent.load(frame);

    const release = new KeyboardEvent("keyup", { key: "Control" });
    oldDocument.dispatchEvent(release);
    expect(onKeyUp).not.toHaveBeenCalled();
    nextDocument.dispatchEvent(release);
    expect(onKeyUp).toHaveBeenCalledExactlyOnceWith(release);
    view.rerender(makeUI(false));
    nextDocument.dispatchEvent(release);
    window.dispatchEvent(release);
    expect(onKeyUp).toHaveBeenCalledTimes(1);
    view.rerender(makeUI(true));
    view.unmount();
    window.dispatchEvent(release);
    expect(onKeyUp).toHaveBeenCalledTimes(1);
  });
});
