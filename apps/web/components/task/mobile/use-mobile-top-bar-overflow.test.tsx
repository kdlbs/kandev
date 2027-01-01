import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import {
  topBarIdentityCanExpand,
  topBarIdentityOverflows,
  useMobileTopBarOverflow,
} from "./use-mobile-top-bar-overflow";

const DATA_COMPACT = "data-compact";

function Probe({
  requiredWidth,
  allocatedWidth,
}: {
  requiredWidth: number;
  allocatedWidth: number;
}) {
  const { identityRef, compact } = useMobileTopBarOverflow();
  return (
    <div
      ref={(node) => {
        if (!node) return;
        Object.defineProperty(node, "clientWidth", {
          configurable: true,
          value: allocatedWidth,
        });
        identityRef.current = node;
      }}
      data-testid="identity"
      data-compact={compact ? "true" : "false"}
    >
      <span
        ref={(node) => {
          if (!node) return;
          Object.defineProperty(node, "getBoundingClientRect", {
            configurable: true,
            value: () => ({ width: requiredWidth }),
          });
        }}
        style={{ minWidth: requiredWidth, width: requiredWidth }}
      />
    </div>
  );
}

const identity = () => screen.getByTestId("identity");

afterEach(() => cleanup());

describe("mobile top bar overflow decisions", () => {
  it("compacts when the required identity width exceeds its allocation", () => {
    expect(topBarIdentityOverflows(150, 116)).toBe(true);
    expect(topBarIdentityOverflows(150, 150)).toBe(false);
    expect(topBarIdentityOverflows(150, 164)).toBe(false);
  });

  it("expands only with enough reserve for the hidden actions", () => {
    expect(topBarIdentityCanExpand(150, 246)).toBe(true);
    expect(topBarIdentityCanExpand(150, 250)).toBe(true);
    expect(topBarIdentityCanExpand(150, 200)).toBe(false);
  });

  it("compacts when squeezed and restores after the reserve frees up", () => {
    const view = render(<Probe requiredWidth={150} allocatedWidth={116} />);
    expect(identity().getAttribute(DATA_COMPACT)).toBe("true");

    view.rerender(<Probe requiredWidth={150} allocatedWidth={200} />);
    expect(identity().getAttribute(DATA_COMPACT)).toBe("true");

    view.rerender(<Probe requiredWidth={150} allocatedWidth={250} />);
    expect(identity().getAttribute(DATA_COMPACT)).toBe("false");

    view.rerender(<Probe requiredWidth={150} allocatedWidth={116} />);
    expect(identity().getAttribute(DATA_COMPACT)).toBe("true");
  });
});
