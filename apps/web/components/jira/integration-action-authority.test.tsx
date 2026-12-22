import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { JiraActionBar } from "./jira-action-bar";
import { LinearActionBar } from "../linear/linear-action-bar";

let mobile = false;
vi.mock("@/hooks/use-responsive-breakpoint", () => ({
  useResponsiveBreakpoint: () => ({ isMobile: mobile, isFinePointer: !mobile }),
}));
afterEach(cleanup);
for (const Component of [JiraActionBar, LinearActionBar]) {
  for (const width of [390, 1024]) {
    it(`${Component.name} closes an open confirmation after revocation at ${width}px`, async () => {
      mobile = width === 390;
      Object.defineProperty(window, "innerWidth", { configurable: true, value: width });
      const onDelete = vi.fn();
      const props = {
        workspaceId: "a",
        testing: false,
        loading: false,
        mutationPending: false,
        hasConfig: true,
        disableTest: false,
        onTest: vi.fn(),
        onDelete,
      };
      const view = render(<Component {...props} canManage />);
      fireEvent.click(screen.getByRole("button", { name: "Remove configuration" }));
      expect(screen.getByTestId(/remove-confirm$/)).toBeTruthy();
      view.rerender(<Component {...props} canManage={false} />);
      await waitFor(() => expect(screen.queryByTestId(/remove-confirm$/)).toBeNull());
      expect(onDelete).not.toHaveBeenCalled();
      expect(screen.getByRole("button", { name: "Remove configuration" })).toHaveProperty(
        "disabled",
        true,
      );
    });
  }
}
