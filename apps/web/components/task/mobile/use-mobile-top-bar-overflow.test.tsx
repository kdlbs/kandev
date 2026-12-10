import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import {
  topBarIdentityCanExpand,
  topBarIdentityOverflows,
  useMobileTopBarOverflow,
} from "./use-mobile-top-bar-overflow";

const DATA_COMPACT = "data-compact";

function widths(clientWidth: number, scrollWidth: number) {
  return { clientWidth, scrollWidth } satisfies Pick<HTMLElement, "clientWidth" | "scrollWidth">;
}

function setWidths(node: HTMLDivElement, clientWidth: number, scrollWidth: number) {
  Object.defineProperty(node, "clientWidth", { configurable: true, value: clientWidth });
  Object.defineProperty(node, "scrollWidth", { configurable: true, value: scrollWidth });
}

function Probe({ clientWidth, scrollWidth }: { clientWidth: number; scrollWidth: number }) {
  const { identityRef, compact } = useMobileTopBarOverflow();
  return (
    <div
      ref={(node) => {
        if (!node) return;
        setWidths(node, clientWidth, scrollWidth);
        identityRef.current = node;
      }}
      data-testid="identity"
      data-compact={compact ? "true" : "false"}
    />
  );
}

const identity = () => screen.getByTestId("identity");

afterEach(() => cleanup());

describe("mobile top bar overflow decisions", () => {
  it("treats a squeezed identity row as overflowing", () => {
    expect(topBarIdentityOverflows(widths(116, 150))).toBe(true);
    expect(topBarIdentityOverflows(widths(150, 150))).toBe(false);
    expect(topBarIdentityOverflows(widths(164, 150))).toBe(false);
  });

  it("expands only with enough reserve for the hidden actions", () => {
    expect(topBarIdentityCanExpand(widths(246, 150))).toBe(true);
    expect(topBarIdentityCanExpand(widths(250, 150))).toBe(true);
    expect(topBarIdentityCanExpand(widths(200, 150))).toBe(false);
  });

  it("compacts when squeezed and restores only after the reserve frees up", () => {
    const view = render(<Probe clientWidth={116} scrollWidth={150} />);
    expect(identity().getAttribute(DATA_COMPACT)).toBe("true");

    view.rerender(<Probe clientWidth={200} scrollWidth={150} />);
    expect(identity().getAttribute(DATA_COMPACT)).toBe("true");

    view.rerender(<Probe clientWidth={250} scrollWidth={150} />);
    expect(identity().getAttribute(DATA_COMPACT)).toBe("false");

    view.rerender(<Probe clientWidth={116} scrollWidth={150} />);
    expect(identity().getAttribute(DATA_COMPACT)).toBe("true");
  });
});
