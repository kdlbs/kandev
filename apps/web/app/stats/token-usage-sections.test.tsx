import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { TokenUsagePartialData } from "./token-usage-summary";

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
        limitations={["historyGap", "partialCost", "partialTokenAmounts"]}
        onOpenDetails={onOpenDetails}
      />,
    );

    const control = screen.getByRole("button", { name: /partialData/ });
    fireEvent.click(control);
    expect(onOpenDetails).toHaveBeenCalledWith(control);
  });
});
