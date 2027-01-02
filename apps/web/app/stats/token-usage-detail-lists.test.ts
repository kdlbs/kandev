import { describe, expect, it } from "vitest";
import { retainedRow } from "./token-usage.test-helpers";
import { buildTokenUsageDetailsQueries } from "./token-usage-detail-lists";
import type { TokenUsageAggregate } from "./token-usage-utils";
import { UNKNOWN_MODEL_FILTER, UNKNOWN_PROVIDER_FILTER } from "./token-usage-metadata";

function aggregate(overrides: Parameters<typeof retainedRow>[0] = {}): TokenUsageAggregate {
  return {
    ...retainedRow(overrides),
    label: "",
    secondary: "",
  } as TokenUsageAggregate;
}

describe("token usage detail requests", () => {
  it("keeps model and provider filters when the selected row has unknown dimensions", () => {
    const queries = buildTokenUsageDetailsQueries({
      row: aggregate({ model: "", provider: "" }),
      view: "models",
      provider: "all",
      agent: "all",
      timezone: "UTC",
    });

    expect(queries.tasks?.query).toMatchObject({
      model: UNKNOWN_MODEL_FILTER,
      provider: UNKNOWN_PROVIDER_FILTER,
    });
  });

  it("leaves a mixed provider unfiltered for a selected model", () => {
    const queries = buildTokenUsageDetailsQueries({
      row: aggregate({ model: "shared-model", provider: "mixed" }),
      view: "models",
      provider: "all",
      agent: "all",
      timezone: "UTC",
    });

    expect(queries.tasks?.query).toMatchObject({ model: "shared-model" });
    expect(queries.tasks?.query.provider).toBeUndefined();
  });

  it("intersects month details with the requested report range", () => {
    const queries = buildTokenUsageDetailsQueries({
      row: aggregate({ period: "2026-03" }),
      view: "monthly",
      provider: "all",
      agent: "all",
      timezone: "America/Los_Angeles",
      rangeStart: "2026-03-10T00:00:00Z",
      rangeEnd: "2026-03-20T00:00:00Z",
    });

    expect(queries.tasks?.query).toMatchObject({
      start: "2026-03-10T00:00:00Z",
      end: "2026-03-20T00:00:00Z",
    });
    expect(queries.models?.query).toMatchObject({
      start: "2026-03-10T00:00:00Z",
      end: "2026-03-20T00:00:00Z",
    });
  });
});
