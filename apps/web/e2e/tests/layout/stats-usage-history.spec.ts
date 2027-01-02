import { expect, test } from "../../fixtures/test-base";
import { waitForHttp } from "../../helpers/causal-waits";
import { retainedReport, retainedRow } from "../../../app/stats/token-usage.test-helpers";
import {
  exerciseCollectorRetention,
  exerciseProjectionRecovery,
} from "../../helpers/usage-history-browser";
import { exerciseNativeRetention } from "../../helpers/usage-history-native";

test.describe("Retained usage HTTP presentation", () => {
  test.describe.configure({ retries: 0 });

  // @covers AC-COSTS-TOKEN-USAGE-004.13
  test("reconciles chart amounts across pages, metrics, and table views", async ({
    testPage,
    seedData,
  }, testInfo) => {
    const datedRows = [
      retainedRow({
        key: "chart-model-a-dec-15",
        period: "2026-12-15",
        model: "model-a",
        calendar: "UTC",
        cost_subcents: 9_945,
        total_tokens: 89_436_836,
        amounts_decimal: { cost_subcents: "9945", total_tokens: "89436836" },
      }),
      retainedRow({
        key: "chart-model-b-dec-15",
        period: "2026-12-15",
        model: "model-a",
        calendar: "Asia/Tokyo",
        cost_subcents: 306_467,
        total_tokens: 56_050_930,
        amounts_decimal: { cost_subcents: "306467", total_tokens: "56050930" },
      }),
      retainedRow({
        key: "chart-model-c-dec-16",
        period: "2026-12-15",
        model: "model-a",
        calendar: "America/New_York",
        cost_subcents: 100,
        total_tokens: 100,
        amounts_decimal: { cost_subcents: "100", total_tokens: "100" },
      }),
    ];
    const totals = retainedRow({ cost_subcents: 316_512, total_tokens: 145_487_866 });
    await testPage.route("**/api/v1/workspaces/*/stats/token-usage**", async (route) => {
      const query = new URL(route.request().url()).searchParams;
      const offset = Number(query.get("offset") ?? 0);
      if (query.get("group") === "day" && query.get("limit") === "1000") {
        const rows = offset === 0 ? datedRows.slice(0, 2) : datedRows.slice(2);
        await route.fulfill({
          json: retainedReport({
            rows,
            totals,
            total_rows: datedRows.length,
            has_more: offset === 0,
          }),
        });
        return;
      }
      await route.fulfill({
        json: retainedReport({ rows: datedRows, totals, total_rows: datedRows.length }),
      });
    });
    const firstTrendPage = waitForHttp(testPage, "GET", /\/stats\/token-usage$/, {
      predicate: (response) => {
        const query = new URL(response.url()).searchParams;
        return (
          query.get("group") === "day" &&
          query.get("limit") === "1000" &&
          query.get("offset") === "0"
        );
      },
    });
    const secondTrendPage = waitForHttp(testPage, "GET", /\/stats\/token-usage$/, {
      predicate: (response) => {
        const query = new URL(response.url()).searchParams;
        return (
          query.get("group") === "day" &&
          query.get("limit") === "1000" &&
          query.get("offset") === "2"
        );
      },
    });

    await testPage.goto(`/stats/token-usage?workspaceId=${seedData.workspaceId}&range=all`);
    await Promise.all([firstTrendPage, secondTrendPage]);

    const trend = testPage.getByTestId("token-usage-trend");
    const chartRows = trend.getByTestId("token-usage-chart-table").locator("tbody tr");
    await expect(chartRows).toHaveCount(1);
    await expect(chartRows).toContainText("$31.6512");
    await trend.getByRole("button", { name: "Tokens", exact: true }).click();
    await expect(chartRows).toContainText("145,487,866");
    await trend.getByRole("button", { name: "Weekly", exact: true }).click();
    await expect(chartRows).toContainText("145,487,866");
    await trend.getByRole("button", { name: "Monthly", exact: true }).click();
    await expect(chartRows).toContainText("145,487,866");
    await testPage.screenshot({ path: testInfo.outputPath("desktop-usage-chart.png") });

    const breakdown = testPage.getByTestId("token-usage-breakdown");
    const dailyRequest = waitForHttp(testPage, "GET", /\/stats\/token-usage$/, {
      predicate: (response) => {
        const query = new URL(response.url()).searchParams;
        return query.get("group") === "day" && query.get("limit") === "200";
      },
    });
    await breakdown.getByRole("tab", { name: "Days", exact: true }).click();
    await dailyRequest;
    await trend.getByRole("button", { name: "Tokens", exact: true }).click();
    await expect(chartRows).toContainText("145,487,866");
  });

  test("uses task titles and recovers after a provider filter has no matches", async ({
    testPage,
    seedData,
  }, testInfo) => {
    const taskRow = retainedRow({
      key: "task-aggregate",
      task_id: "task-aggregate-id",
      task_available: true,
      task_title: "Merged usage task",
      model: "model-a",
      cost_basis: "mixed",
      cost_coverage: "partial",
      coverage: "partial",
    });
    const emptyTotals = retainedRow({
      input_tokens: 0,
      output_tokens: 0,
      cache_read_tokens: 0,
      cache_write_tokens: 0,
      reasoning_tokens: 0,
      total_tokens: 0,
      cost_subcents: 0,
      cost_basis: "reported",
      cost_coverage: "complete",
    });
    const requests: Array<{ group: string | null; split: string | null; provider: string | null }> =
      [];
    await testPage.route("**/api/v1/workspaces/*/stats/token-usage**", async (route) => {
      const query = new URL(route.request().url()).searchParams;
      const request = {
        group: query.get("group"),
        split: query.get("split"),
        provider: query.get("provider"),
      };
      requests.push(request);
      if (request.provider) {
        await route.fulfill({
          json: retainedReport({
            rows: [],
            totals: emptyTotals,
            total_rows: 0,
            has_range_data: true,
            providers: ["provider-a"],
          }),
        });
        return;
      }
      await route.fulfill({
        json: retainedReport({ rows: [taskRow], totals: taskRow, providers: ["provider-a"] }),
      });
    });

    await testPage.goto(`/stats/token-usage?workspaceId=${seedData.workspaceId}`);
    await testPage.screenshot({ path: testInfo.outputPath("desktop-token-usage-models.png") });
    const partialData = testPage.getByTestId("token-usage-partial-data");
    await expect(partialData).toHaveCount(1);
    await partialData.getByRole("button").click();
    const partialDetails = testPage.getByTestId("token-usage-details-panel");
    await expect(partialDetails).toContainText(
      "Some costs or token amounts are unavailable or incomplete.",
    );
    await testPage.screenshot({
      path: testInfo.outputPath("desktop-token-usage-partial-data.png"),
    });
    await partialDetails.getByRole("button", { name: "Close", exact: true }).click();

    const breakdown = testPage.getByTestId("token-usage-breakdown");
    const taskRead = waitForHttp(testPage, "GET", /\/stats\/token-usage$/, {
      predicate: (response) => new URL(response.url()).searchParams.get("group") === "task",
    });
    await breakdown.getByRole("tab", { name: "Tasks", exact: true }).click();
    await taskRead;
    await expect(breakdown.getByTestId("token-usage-row")).toContainText("Merged usage task");
    expect(requests.some((request) => request.group === "task" && request.split === "none")).toBe(
      true,
    );

    for (const [label, group] of [
      ["Sessions", "session"],
      ["Days", "day"],
      ["Months", "month"],
    ] as const) {
      const read = waitForHttp(testPage, "GET", /\/stats\/token-usage$/, {
        predicate: (response) => {
          const query = new URL(response.url()).searchParams;
          return query.get("group") === group && query.get("limit") === "200";
        },
      });
      await breakdown.getByRole("tab", { name: label, exact: true }).click();
      await read;
      expect(requests.some((request) => request.group === group && request.split === "none")).toBe(
        true,
      );
    }
    const taskViewRead = waitForHttp(testPage, "GET", /\/stats\/token-usage$/, {
      predicate: (response) => {
        const query = new URL(response.url()).searchParams;
        return query.get("group") === "task" && query.get("limit") === "200";
      },
    });
    await breakdown.getByRole("tab", { name: "Tasks", exact: true }).click();
    await taskViewRead;

    const filteredRead = waitForHttp(testPage, "GET", /\/stats\/token-usage$/, {
      predicate: (response) => {
        const query = new URL(response.url()).searchParams;
        return query.get("group") === "task" && query.get("provider") === "provider-a";
      },
    });
    await breakdown.getByRole("combobox", { name: "Provider", exact: true }).click();
    await testPage.getByRole("option", { name: "provider-a", exact: true }).click();
    await filteredRead;
    await expect(breakdown.getByText("No usage matches these filters.")).toBeVisible();
    await expect(
      breakdown.getByRole("button", { name: "Clear filters", exact: true }),
    ).toBeVisible();
    await testPage.screenshot({
      path: testInfo.outputPath("desktop-token-usage-filter-empty.png"),
    });

    const recoveredRead = waitForHttp(testPage, "GET", /\/stats\/token-usage$/, {
      predicate: (response) => {
        const query = new URL(response.url()).searchParams;
        return query.get("group") === "task" && query.get("provider") === null;
      },
    });
    await breakdown.getByRole("button", { name: "Clear filters", exact: true }).click();
    await recoveredRead;
    await expect(breakdown.getByTestId("token-usage-row")).toContainText("Merged usage task");
  });

  // @covers AC-COSTS-TOKEN-USAGE-004.14
  test("bounds displayed rates, preserves exact copy, and shows genuine coverage gaps", async ({
    testPage,
    seedData,
  }, testInfo) => {
    const precise = retainedRow({
      key: "rate-precise",
      model: "rate-precise",
      effective_cost_per_million: 0.217483578653617,
    });
    const small = retainedRow({
      key: "rate-small",
      model: "rate-small",
      effective_cost_per_million: 0.000001,
    });
    const zero = retainedRow({
      key: "rate-zero",
      model: "rate-zero",
      effective_cost_per_million: 0,
    });
    const unavailable = retainedRow({ key: "rate-unavailable", model: "rate-unavailable" });
    const totals = retainedRow({ effective_cost_per_million: precise.effective_cost_per_million });
    await testPage.route("**/api/v1/workspaces/*/stats/token-usage**", (route) =>
      route.fulfill({
        json: retainedReport({
          rows: [precise, small, zero, unavailable],
          totals,
          total_rows: 4,
          dated_coverage: true,
          undated_coverage: true,
        }),
      }),
    );
    await testPage.goto(`/stats/token-usage?workspaceId=${seedData.workspaceId}&range=all`);

    const summary = testPage.getByTestId("token-usage-summary");
    await expect(summary).toContainText("$1.2345");
    const partialData = testPage.getByTestId("token-usage-partial-data");
    await expect(partialData).toHaveCount(1);
    await partialData.getByRole("button").click();
    let detailsPanel = testPage.getByTestId("token-usage-details-panel");
    await expect(
      detailsPanel.getByText(
        "Some usage has no date coverage, so daily and monthly views may be incomplete.",
      ),
    ).toBeVisible();
    await detailsPanel.getByRole("button", { name: "Close", exact: true }).click();
    const table = testPage.getByTestId("token-usage-table");
    const smallRow = table.getByTestId("token-usage-row").filter({ hasText: "rate-small" });
    await smallRow.getByRole("button").click();
    detailsPanel = testPage.getByTestId("token-usage-details-panel");
    await expect(detailsPanel).toContainText("Less than $0.0001");
    await detailsPanel.getByRole("button", { name: "Close", exact: true }).click();
    const zeroRow = table.getByTestId("token-usage-row").filter({ hasText: "rate-zero" });
    await zeroRow.getByRole("button").click();
    detailsPanel = testPage.getByTestId("token-usage-details-panel");
    await expect(detailsPanel).toContainText("$0.00");
    await detailsPanel.getByRole("button", { name: "Close", exact: true }).click();
    const unavailableRow = table
      .getByTestId("token-usage-row")
      .filter({ hasText: "rate-unavailable" });
    await unavailableRow.getByRole("button").click();
    detailsPanel = testPage.getByTestId("token-usage-details-panel");
    await expect(detailsPanel).toContainText("Unavailable");
    await expect(testPage.getByTestId("token-usage-topbar")).toBeInViewport({ ratio: 1 });
    await testPage.screenshot({ path: testInfo.outputPath("desktop-usage-rates.png") });
    await detailsPanel.getByRole("button", { name: "Close", exact: true }).click();

    await testPage.evaluate(() =>
      Object.defineProperty(navigator, "clipboard", {
        configurable: true,
        value: {
          writeText: async (text: string) =>
            ((window as Window & { usageCopy?: string }).usageCopy = text),
        },
      }),
    );
    await testPage.getByRole("button", { name: "Copy Stats", exact: true }).click();
    await expect
      .poll(() => testPage.evaluate(() => (window as Window & { usageCopy?: string }).usageCopy))
      .toContain("Effective cost / 1M tokens: $0.217483578653617");

    await testPage.evaluate(() => {
      document.cookie = "kandev_locale=pt-pt; path=/; SameSite=Lax";
    });
    await testPage.reload();
    await expect(testPage.locator("html")).toHaveAttribute("lang", "pt-pt");
    await smallRow.getByRole("button").click();
    detailsPanel = testPage.getByTestId("token-usage-details-panel");
    await expect(detailsPanel).toContainText("Inferior a");
    const portugueseRate = new Intl.NumberFormat("pt-PT", {
      style: "currency",
      currency: "USD",
      maximumSignificantDigits: 15,
    }).format(precise.effective_cost_per_million!);
    await testPage.evaluate(() =>
      Object.defineProperty(navigator, "clipboard", {
        configurable: true,
        value: {
          writeText: async (text: string) =>
            ((window as Window & { usageCopy?: string }).usageCopy = text),
        },
      }),
    );
    await testPage.getByRole("button", { name: "Copiar estatísticas", exact: true }).click();
    await expect
      .poll(() => testPage.evaluate(() => (window as Window & { usageCopy?: string }).usageCopy))
      .toContain(portugueseRate);
  });

  // DTO presentation cases complement the real collector/projector flows below.
  test("keeps deleted rows exact and exposes an archived live task link and independent attribution", async ({
    testPage,
    seedData,
    apiClient,
  }) => {
    const archived = await apiClient.createTask(seedData.workspaceId, "Retained archived task", {
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
    });
    await apiClient.archiveTask(archived.id);
    const deleted = retainedRow({
      key: "deleted-incarnation",
      total_tokens: null,
      input_tokens: null,
      amounts_decimal: { total_tokens: "9007199254740993", input_tokens: "9007199254740961" },
      provider: "",
    });
    const live = retainedRow({
      key: "live-incarnation",
      task_id: archived.id,
      task_available: true,
      task_archived: true,
    });
    const totals = retainedRow({
      total_tokens: null,
      amounts_decimal: { total_tokens: "9007199254741125" },
    });
    await testPage.route("**/api/v1/workspaces/*/stats/token-usage**", async (route) => {
      const group = new URL(route.request().url()).searchParams.get("group");
      await route.fulfill({
        json: retainedReport({
          rows: group === "day" ? [deleted] : [deleted, live],
          total_rows: group === "day" ? 1 : 2,
          totals,
        }),
      });
    });
    await testPage.goto(`/stats/token-usage?workspaceId=${seedData.workspaceId}`);
    const breakdown = testPage.getByTestId("token-usage-breakdown");
    const taskRead = waitForHttp(testPage, "GET", /\/stats\/token-usage$/, {
      predicate: (response) => new URL(response.url()).searchParams.get("group") === "task",
    });
    await breakdown.getByRole("tab", { name: "Tasks", exact: true }).click();
    await taskRead;
    const deletedRow = breakdown.getByTestId("token-usage-row").filter({ hasText: "Deleted task" });
    await expect(deletedRow).toHaveCount(1);
    await expect(deletedRow.locator("a")).toHaveCount(0);
    await expect(
      deletedRow.locator("td").filter({ hasText: /^9,007,199,254,740,993$/ }),
    ).toBeVisible();
    const archivedRow = breakdown
      .getByTestId("token-usage-table")
      .getByTestId("token-usage-row")
      .filter({ hasText: archived.id });
    await expect(archivedRow).toHaveCount(1);
    await expect(archivedRow.getByText("Archived", { exact: true })).toBeVisible();
    const deletedTrigger = deletedRow.getByRole("button");
    await deletedTrigger.focus();
    await testPage.keyboard.press("Enter");
    const details = testPage.getByTestId("token-usage-details-panel");
    await details.getByText("Sources and coverage", { exact: true }).click();
    for (const text of [
      "Mixed users",
      "Unknown",
      "agent-client-a",
      "exact-model-id",
      "native",
      "collector-a",
      "Asia/Kathmandu",
    ]) {
      await expect(details.getByText(text, { exact: true }).first()).toBeVisible();
    }
    await testPage.keyboard.press("Escape");
    await expect(deletedTrigger).toBeFocused();
    const archivedTrigger = archivedRow.getByRole("button");
    await archivedTrigger.click();
    const archivedDetails = testPage.getByTestId("token-usage-details-panel");
    await archivedDetails.getByText("Sources and coverage", { exact: true }).click();
    await expect(
      archivedDetails.getByRole("link", { name: archived.id, exact: true }),
    ).toHaveAttribute("href", `/t/${archived.id}`);
    await archivedDetails.getByRole("button", { name: "Close", exact: true }).click();
    await testPage.evaluate(() =>
      Object.defineProperty(navigator, "clipboard", {
        configurable: true,
        value: {
          writeText: async (text: string) => {
            (window as Window & { usageCopy?: string }).usageCopy = text;
          },
        },
      }),
    );
    await testPage.getByRole("button", { name: "Copy Stats", exact: true }).click();
    await expect
      .poll(() => testPage.evaluate(() => (window as Window & { usageCopy?: string }).usageCopy))
      .toContain("Total tokens: 9,007,199,254,741,125");
    await expect(testPage.getByTestId("token-usage-summary")).toContainText(
      "9,007,199,254,741,125",
    );
  });

  test("prepares the first generation and retains saved values through a busy retry and recovery", async ({
    testPage,
    seedData,
  }) => {
    let phase: "preparing" | "pending" | "busy" | "ready" = "preparing";
    await testPage.route("**/api/v1/workspaces/*/stats/token-usage**", async (route) => {
      if (phase === "busy") {
        await route.fulfill({
          status: 503,
          json: { error: "History fixture busy", error_code: "analytics_busy" },
        });
        return;
      }
      const preparing = phase === "preparing";
      await route.fulfill({
        json: retainedReport({
          projection_status: preparing ? "preparing" : "ready",
          projection_generation: preparing ? "" : "opaque/z",
          projection_pending: phase !== "ready",
          has_history: !preparing,
          rows: preparing ? [] : [retainedRow()],
        }),
      });
    });
    await testPage.goto(`/stats/token-usage?workspaceId=${seedData.workspaceId}`);
    await expect(testPage.getByTestId("token-usage-preparing")).toContainText(
      "Preparing usage history.",
    );
    await expect(testPage.getByTestId("token-usage-summary")).toHaveCount(0);
    await expect(testPage.getByTestId("token-usage-empty-history")).toHaveCount(0);
    phase = "pending";
    await testPage.getByRole("button", { name: "Retry status", exact: true }).click();
    await expect(testPage.getByTestId("token-usage-summary")).toContainText("132");
    await expect(testPage.getByTestId("token-usage-projection-notice")).toContainText(
      "Saved values remain visible. Updating history...",
    );
    phase = "busy";
    await testPage.getByRole("button", { name: "Retry status", exact: true }).click();
    await expect(testPage.getByTestId("token-usage-error").first()).toContainText(
      "History fixture busy",
    );
    await expect(testPage.getByTestId("token-usage-summary")).toContainText("132");
    phase = "ready";
    await testPage
      .getByTestId("token-usage-error")
      .first()
      .getByRole("button", { name: "Retry", exact: true })
      .click();
    await expect(testPage.getByTestId("token-usage-error")).toHaveCount(0);
    await expect(testPage.getByTestId("token-usage-preparing")).toHaveCount(0);
    await expect(testPage.getByTestId("token-usage-projection-notice")).toHaveCount(0);
    await expect(testPage.getByTestId("token-usage-summary")).toContainText("132");
  });
});

test("real collector accounting survives archive, deletion and an exact correction", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  test.setTimeout(120_000);
  await exerciseCollectorRetention(testPage, apiClient, seedData, false);
});

test("real first publication and rebuild preserve saved values through a database deadline", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  test.setTimeout(120_000);
  await exerciseProjectionRecovery(testPage, apiClient, seedData, true);
});

test("native accounting survives delivery pruning, tool payload retention and session deletion", async ({
  testPage,
  apiClient,
  seedData,
  backend,
}) => {
  test.setTimeout(180_000);
  await exerciseNativeRetention(testPage, apiClient, seedData, backend, false);
});
