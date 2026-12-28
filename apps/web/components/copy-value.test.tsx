import { act, cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { CopyValue } from "./copy-value";

const VALUE = "curl -fsS 'http://10.0.0.5:3000/m/k7dm2x' | sh";
const COPY_COMMAND = { name: "Copy command" };
const originalClipboard = Object.getOwnPropertyDescriptor(navigator, "clipboard");
const originalExecCommand = Object.getOwnPropertyDescriptor(document, "execCommand");

let writeText: ReturnType<typeof vi.fn>;

beforeEach(() => {
  writeText = vi.fn().mockResolvedValue(undefined);
  Object.defineProperty(navigator, "clipboard", { configurable: true, value: { writeText } });
  Object.defineProperty(document, "execCommand", { configurable: true, value: () => false });
});

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
  if (originalClipboard) Object.defineProperty(navigator, "clipboard", originalClipboard);
  else Reflect.deleteProperty(navigator, "clipboard");
  if (originalExecCommand) Object.defineProperty(document, "execCommand", originalExecCommand);
  else Reflect.deleteProperty(document, "execCommand");
});

function status() {
  return screen.getByRole("status");
}

async function clickCopy() {
  await act(async () => {
    fireEvent.click(screen.getByRole("button", COPY_COMMAND));
  });
}

describe("CopyValue", () => {
  it("copies the exact value and announces success", async () => {
    render(<CopyValue value={VALUE} label={COPY_COMMAND.name} />);

    await clickCopy();

    expect(writeText).toHaveBeenCalledWith(VALUE);
    expect(status().textContent).toBe("Copied");
  });

  it("tells the user to copy by hand when the clipboard refuses, until a copy succeeds", async () => {
    vi.spyOn(console, "error").mockImplementation(() => {});
    writeText.mockRejectedValueOnce(new Error("permission denied"));
    render(<CopyValue value={VALUE} label={COPY_COMMAND.name} />);

    await clickCopy();
    expect(status().textContent).toBe("Copy failed. Select the text and copy it manually.");
    expect(status().classList.contains("sr-only")).toBe(false);

    await clickCopy();
    expect(status().textContent).toBe("Copied");
    expect(status().classList.contains("sr-only")).toBe(true);
  });
});
