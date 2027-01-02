import { act, cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { CardUserGestureContext, type CardUserGestureGate } from "@/lib/plugins/card-user-gesture";
import { copyToClipboard } from "@/lib/utils/copy-to-clipboard";
import { COPIED_RESET_MS, CopyButton, MAX_COPY_BYTES } from "./recipe-copy-button";

const mockUseTouchTargets = vi.fn(() => false);

vi.mock("./use-touch-targets", () => ({
  useTouchTargets: () => mockUseTouchTargets(),
}));

vi.mock("@/lib/utils/copy-to-clipboard", () => ({
  copyToClipboard: vi.fn(),
}));

vi.mock("react-i18next", () => ({
  useTranslation: () => ({
    t: (key: string) =>
      ({
        "plugins:chatCardCopied": "Copied",
        "plugins:chatCardCopyTooLarge": "This text is too large to copy (max 128 KB).",
        "plugins:chatCardCopyFailed": "Could not copy text. Try again.",
        "plugins:chatCardTaskClickRequired": "Click or tap to run this action.",
      })[key] ?? key,
  }),
}));

function makeSingleUseGate(): CardUserGestureGate {
  let armed = true;
  return {
    consume() {
      if (!armed) return false;
      armed = false;
      return true;
    },
  };
}

const mockedCopy = vi.mocked(copyToClipboard);

function setupCopyTest() {
  mockedCopy.mockReset().mockResolvedValue(true);
  mockUseTouchTargets.mockReset().mockReturnValue(false);
  vi.useFakeTimers();
}

function teardownCopyTest() {
  cleanup();
  vi.useRealTimers();
}

describe("CopyButton", () => {
  beforeEach(setupCopyTest);
  afterEach(teardownCopyTest);

  it("copies text on a valid gesture, announces Copied, and resets after 2s", async () => {
    render(
      <CardUserGestureContext.Provider value={makeSingleUseGate()}>
        <CopyButton label="Copy summary" text="Standup ready" />
      </CardUserGestureContext.Provider>,
    );

    await act(async () => {
      fireEvent.click(screen.getByRole("button", { name: "Copy summary" }));
    });

    expect(mockedCopy).toHaveBeenCalledWith("Standup ready");
    expect(screen.getByRole("button", { name: "Copied" })).toBeTruthy();
    expect(screen.getByText("Copied", { selector: "[aria-live='polite']" })).toBeTruthy();

    await act(async () => {
      vi.advanceTimersByTime(COPIED_RESET_MS);
    });

    expect(screen.getByRole("button", { name: "Copy summary" })).toBeTruthy();
  });

  it("uses custom copiedLabel when provided", async () => {
    render(
      <CardUserGestureContext.Provider value={makeSingleUseGate()}>
        <CopyButton label="Copy total" text="$42.00" copiedLabel="Total copied" />
      </CardUserGestureContext.Provider>,
    );

    await act(async () => {
      fireEvent.click(screen.getByRole("button", { name: "Copy total" }));
    });

    expect(mockedCopy).toHaveBeenCalledWith("$42.00");
    expect(screen.getByRole("button", { name: "Total copied" })).toBeTruthy();
  });

  it("applies 44px touch target classes when touchTargets is enabled", () => {
    mockUseTouchTargets.mockReturnValue(true);
    render(<CopyButton label="Copy" text="hello" />);

    const className = screen.getByRole("button", { name: "Copy" }).className;
    expect(className).toContain("min-h-11");
    expect(className).toContain("control-face");
  });

  it("clears the reset timer cleanly on unmount", async () => {
    const { unmount } = render(
      <CardUserGestureContext.Provider value={makeSingleUseGate()}>
        <CopyButton label="Copy" text="hello" />
      </CardUserGestureContext.Provider>,
    );

    await act(async () => {
      fireEvent.click(screen.getByRole("button", { name: "Copy" }));
    });

    unmount();
    expect(() => vi.advanceTimersByTime(COPIED_RESET_MS)).not.toThrow();
  });
});

describe("CopyButton guards", () => {
  beforeEach(setupCopyTest);
  afterEach(teardownCopyTest);

  it("refuses to copy without a trusted card user gesture", async () => {
    render(<CopyButton label="Copy summary" text="Daily update" />);

    await act(async () => {
      fireEvent.click(screen.getByRole("button", { name: "Copy summary" }));
    });

    expect(mockedCopy).not.toHaveBeenCalled();
    expect(screen.getByRole("alert").textContent).toContain("Click or tap to run this action.");
  });

  it("rejects text larger than 128 KiB UTF-8", async () => {
    const tooLarge = "a".repeat(MAX_COPY_BYTES + 1);
    render(
      <CardUserGestureContext.Provider value={makeSingleUseGate()}>
        <CopyButton label="Copy big text" text={tooLarge} />
      </CardUserGestureContext.Provider>,
    );

    await act(async () => {
      fireEvent.click(screen.getByRole("button", { name: "Copy big text" }));
    });

    expect(mockedCopy).not.toHaveBeenCalled();
    expect(screen.getByRole("alert").textContent).toContain(
      "This text is too large to copy (max 128 KB).",
    );
  });

  it("counts multi-byte UTF-8 characters against the 128 KiB cap", async () => {
    const tooLargeUtf8 = "é".repeat(MAX_COPY_BYTES / 2 + 1);
    render(
      <CardUserGestureContext.Provider value={makeSingleUseGate()}>
        <CopyButton label="Copy utf8" text={tooLargeUtf8} />
      </CardUserGestureContext.Provider>,
    );

    await act(async () => {
      fireEvent.click(screen.getByRole("button", { name: "Copy utf8" }));
    });

    expect(mockedCopy).not.toHaveBeenCalled();
    expect(screen.getByRole("alert").textContent).toContain(
      "This text is too large to copy (max 128 KB).",
    );
  });

  it("shows an inline alert when clipboard copy fails", async () => {
    mockedCopy.mockResolvedValue(false);
    render(
      <CardUserGestureContext.Provider value={makeSingleUseGate()}>
        <CopyButton label="Copy notes" text="Notes" />
      </CardUserGestureContext.Provider>,
    );

    await act(async () => {
      fireEvent.click(screen.getByRole("button", { name: "Copy notes" }));
    });

    expect(mockedCopy).toHaveBeenCalledWith("Notes");
    expect(screen.getByRole("alert").textContent).toContain("Could not copy text. Try again.");
    expect(screen.getByRole("button", { name: "Copy notes" })).toBeTruthy();
  });
});
