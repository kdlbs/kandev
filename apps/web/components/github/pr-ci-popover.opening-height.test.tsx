import { describe, expect, it } from "vitest";
import { render, screen, waitFor } from "@testing-library/react";
import type { ReactNode } from "react";
import { Popover, PopoverAnchor } from "@kandev/ui/popover";
import { PRCIDesktopPopoverContent } from "./pr-ci-popover";

const OPENING_HEIGHT = 300;
const UPDATED_HEIGHT = 420;

function renderProbe(children: ReactNode) {
  return render(
    <Popover open>
      <PopoverAnchor asChild>
        <button type="button">anchor</button>
      </PopoverAnchor>
      <PRCIDesktopPopoverContent open data-testid="probe-content">
        {children}
      </PRCIDesktopPopoverContent>
    </Popover>,
  );
}

describe("PRCIDesktopPopoverContent", () => {
  it("pins the measured opening height across content updates", async () => {
    let measuredHeight = OPENING_HEIGHT;
    const original = Object.getOwnPropertyDescriptor(HTMLElement.prototype, "offsetHeight");
    Object.defineProperty(HTMLElement.prototype, "offsetHeight", {
      configurable: true,
      get: () => measuredHeight,
    });
    try {
      const view = renderProbe(<div>loading</div>);
      const content = await screen.findByTestId("probe-content");
      await waitFor(() => expect(content.style.height).toBe(`${OPENING_HEIGHT}px`));

      // An update must not remeasure the pinned opening. If it did, this new
      // natural height would replace the original one.
      measuredHeight = UPDATED_HEIGHT;
      view.rerender(
        <Popover open>
          <PopoverAnchor asChild>
            <button type="button">anchor</button>
          </PopoverAnchor>
          <PRCIDesktopPopoverContent open data-testid="probe-content">
            <div>late details</div>
          </PRCIDesktopPopoverContent>
        </Popover>,
      );
      expect(content.style.height).toBe(`${OPENING_HEIGHT}px`);
    } finally {
      if (original) Object.defineProperty(HTMLElement.prototype, "offsetHeight", original);
      else delete (HTMLElement.prototype as { offsetHeight?: number }).offsetHeight;
    }
  });
});
