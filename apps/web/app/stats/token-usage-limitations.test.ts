import { describe, expect, it } from "vitest";
import { retainedReport, retainedRow } from "./token-usage.test-helpers";
import { tokenUsageLimitations } from "./token-usage-limitations";

describe("tokenUsageLimitations", () => {
  it("returns no warning when usage is complete and reported in one currency", () => {
    const row = retainedRow({ cost_basis: "reported" });
    const report = retainedReport({ rows: [row], totals: row });
    expect(tokenUsageLimitations(report)).toEqual([]);
  });

  it("lists each distinct history, date, currency, price and amount limitation once", () => {
    const row = retainedRow({
      cost_basis: "estimated",
      cost_coverage: "partial",
      total_tokens: null,
      coverage: "partial",
    });
    const report = retainedReport({
      rows: [row],
      totals: { ...row, currency: "mixed" },
      history_gap: true,
      dated_coverage: true,
      undated_coverage: true,
    });

    expect(tokenUsageLimitations(report, [row])).toEqual([
      "historyGap",
      "mixedCoverage",
      "multipleCurrencies",
      "estimatedCost",
      "partialCost",
      "partialTokenAmounts",
    ]);
  });

  it.each(["output_tokens", "reasoning_tokens"] as const)(
    "warns when %s is missing even if total tokens are present",
    (metric) => {
      const row = retainedRow({ [metric]: null });
      const report = retainedReport({ rows: [row], totals: row });

      expect(tokenUsageLimitations(report)).toContain("partialTokenAmounts");
    },
  );
});
