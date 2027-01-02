import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { TokenUsagePartialData } from "./token-usage-sections";

vi.mock("react-i18next", () => ({
  useTranslation: () => ({ t: (key: string) => key.replace("stats:", "") }),
}));

afterEach(cleanup);

describe("TokenUsagePartialData", () => {
  it("renders no disclosure when every amount is complete", () => {
    render(<TokenUsagePartialData limitations={[]} />);

    expect(screen.queryByTestId("token-usage-partial-data")).toBeNull();
  });

  it("opens the details surface from one partial data control", () => {
    const onOpenDetails = vi.fn();
    render(
      <TokenUsagePartialData
        limitations={[
          "stats:historyGapNotice",
          "stats:partialCostNotice",
          "stats:partialTokenAmountsNotice",
        ]}
        onOpenDetails={onOpenDetails}
      />,
    );

    const control = screen.getByRole("button", { name: /partialData/ });
    expect(within(screen.getByTestId("token-usage-partial-data")).getByText("3")).toBeTruthy();
    fireEvent.click(control);
    expect(onOpenDetails).toHaveBeenCalledWith(control);
  });
});
