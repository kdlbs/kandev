import { act, cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

const mocks = vi.hoisted(() => ({ scriptEditor: vi.fn() }));

vi.mock("react-i18next", () => ({
  useTranslation: () => ({ t: (key: string) => key }),
}));

vi.mock("@/hooks/domains/settings/use-custom-prompts", () => ({
  useCustomPrompts: () => ({ prompts: [], loaded: true, loading: false }),
}));

vi.mock("./profile-edit/script-editor", () => ({
  ScriptEditor: (props: unknown) => {
    mocks.scriptEditor(props);
    return null;
  },
  computeEditorHeight: () => "80px",
}));

import { SettingsPromptEditor } from "./settings-prompt-editor";

type EditorProps = {
  height: number;
  onContentHeightChange: (height: number) => void;
};

const editorProps = () => mocks.scriptEditor.mock.calls.at(-1)?.[0] as EditorProps;
const reportContentHeight = (height: number) =>
  act(() => editorProps().onContentHeightChange(height));
const handle = () => screen.getByRole("separator", { name: "settings:promptEditorResize" });

function drag(fromY: number, toY: number) {
  fireEvent.pointerDown(handle(), { button: 0, isPrimary: true, pointerId: 1, clientY: fromY });
  fireEvent.pointerMove(handle(), { pointerId: 1, clientY: toY });
  fireEvent.pointerUp(handle(), { pointerId: 1, clientY: toY });
}

const onChange = vi.fn();

beforeEach(() => {
  vi.stubGlobal("innerHeight", 1000);
});

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  mocks.scriptEditor.mockReset();
  onChange.mockReset();
});

describe("resizable prompt editor", () => {
  // @covers AC-UI-PROMPT-EDITOR-RESIZE-001.1, AC-UI-PROMPT-EDITOR-RESIZE-001.2
  it("fits the content height between 100 and 400 pixels", () => {
    render(<SettingsPromptEditor value="text" onChange={onChange} resizable />);
    expect(editorProps().height).toBe(100);
    reportContentHeight(232);
    expect(editorProps().height).toBe(232);
    reportContentHeight(900);
    expect(editorProps().height).toBe(400);
    reportContentHeight(20);
    expect(editorProps().height).toBe(100);
  });

  // @covers AC-UI-PROMPT-EDITOR-RESIZE-001.3, AC-UI-PROMPT-EDITOR-RESIZE-001.4, AC-UI-PROMPT-EDITOR-RESIZE-001.7
  it("keeps a dragged height until auto fit is restored", () => {
    render(<SettingsPromptEditor value="text" onChange={onChange} resizable />);
    reportContentHeight(200);
    drag(500, 800);
    expect(editorProps().height).toBe(500);
    reportContentHeight(250);
    expect(editorProps().height).toBe(500);
    drag(500, 5000);
    expect(editorProps().height).toBe(800);
    drag(500, -5000);
    expect(editorProps().height).toBe(100);
    fireEvent.doubleClick(handle());
    expect(editorProps().height).toBe(250);
    expect(onChange).not.toHaveBeenCalled();
  });

  it("stays in auto fit after a press that does not move", () => {
    render(<SettingsPromptEditor value="text" onChange={onChange} resizable />);
    reportContentHeight(200);
    drag(500, 500);
    reportContentHeight(300);
    expect(editorProps().height).toBe(300);
  });

  // @covers AC-UI-PROMPT-EDITOR-RESIZE-001.4, AC-UI-PROMPT-EDITOR-RESIZE-001.5
  it("resizes with the arrow keys and resets with Enter", () => {
    render(<SettingsPromptEditor value="text" onChange={onChange} resizable />);
    reportContentHeight(200);
    fireEvent.keyDown(handle(), { key: "ArrowDown" });
    expect(editorProps().height).toBe(216);
    fireEvent.keyDown(handle(), { key: "ArrowUp" });
    fireEvent.keyDown(handle(), { key: "ArrowUp" });
    expect(editorProps().height).toBe(184);
    expect(handle().getAttribute("aria-valuenow")).toBe("184");
    fireEvent.keyDown(handle(), { key: "Enter" });
    expect(editorProps().height).toBe(200);
  });

  // @covers AC-UI-PROMPT-EDITOR-RESIZE-001.6
  it("fits and resizes a read-only editor and omits the handle unless opted in", () => {
    render(<SettingsPromptEditor value="text" onChange={onChange} resizable readOnly />);
    reportContentHeight(232);
    expect(editorProps().height).toBe(232);
    drag(500, 600);
    expect(editorProps().height).toBe(332);
    cleanup();
    render(<SettingsPromptEditor value="text" onChange={onChange} />);
    expect(screen.queryByRole("separator")).toBeNull();
  });
});

describe("resizable prompt editor gestures and viewport", () => {
  // @covers AC-UI-PROMPT-EDITOR-RESIZE-001.3
  it("follows a drag back to the height it started from", () => {
    render(<SettingsPromptEditor value="text" onChange={onChange} resizable />);
    reportContentHeight(200);
    fireEvent.pointerDown(handle(), { button: 0, isPrimary: true, pointerId: 1, clientY: 500 });
    fireEvent.pointerMove(handle(), { pointerId: 1, clientY: 650 });
    fireEvent.pointerMove(handle(), { pointerId: 1, clientY: 500 });
    fireEvent.pointerUp(handle(), { pointerId: 1, clientY: 500 });
    expect(editorProps().height).toBe(200);
  });

  // @covers AC-UI-PROMPT-EDITOR-RESIZE-001.5
  it("ignores a second pointer during a drag", () => {
    render(<SettingsPromptEditor value="text" onChange={onChange} resizable />);
    reportContentHeight(200);
    fireEvent.pointerDown(handle(), { button: 0, isPrimary: true, pointerId: 1, clientY: 500 });
    fireEvent.pointerDown(handle(), { button: 0, isPrimary: false, pointerId: 2, clientY: 500 });
    fireEvent.pointerMove(handle(), { pointerId: 2, clientY: 900 });
    expect(editorProps().height).toBe(200);
    fireEvent.pointerUp(handle(), { pointerId: 2, clientY: 900 });
    fireEvent.pointerMove(handle(), { pointerId: 1, clientY: 550 });
    expect(editorProps().height).toBe(250);
  });

  // @covers AC-UI-PROMPT-EDITOR-RESIZE-001.3
  it("lowers a manual height when the viewport gets shorter", () => {
    render(<SettingsPromptEditor value="text" onChange={onChange} resizable />);
    reportContentHeight(200);
    drag(100, 600);
    expect(editorProps().height).toBe(700);
    vi.stubGlobal("innerHeight", 600);
    act(() => void window.dispatchEvent(new Event("resize")));
    expect(editorProps().height).toBe(480);
    expect(handle().getAttribute("aria-valuemax")).toBe("480");
  });

  // @covers AC-UI-PROMPT-EDITOR-RESIZE-001.3
  it("does not shrink a fitted editor on ArrowDown in a short viewport", () => {
    vi.stubGlobal("innerHeight", 360);
    render(<SettingsPromptEditor value="text" onChange={onChange} resizable />);
    reportContentHeight(900);
    fireEvent.keyDown(handle(), { key: "ArrowDown" });
    expect(editorProps().height).toBe(400);
    expect(handle().getAttribute("aria-valuemax")).toBe("400");
  });
});
