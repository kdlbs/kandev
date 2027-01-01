import { cleanup, render, screen } from "@testing-library/react";
import type { ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

const captured = vi.hoisted(() => ({
  bars: [] as Array<Record<string, unknown>>,
  barCharts: [] as Array<Record<string, unknown>>,
  chartContainers: [] as Array<Record<string, unknown>>,
  lineCharts: [] as Array<Record<string, unknown>>,
  lines: [] as Array<Record<string, unknown>>,
  xAxes: [] as Array<Record<string, unknown>>,
  yAxes: [] as Array<Record<string, unknown>>,
}));

vi.mock("react-i18next", () => ({
  useTranslation: () => ({
    t: (key: string) => {
      const copy: Record<string, string> = {
        "plugins:chatCardChartEmpty": "No data to show",
        "plugins:chatCardChartLabel": "Chart",
        "plugins:chatCardChartColumnLabel": "Label",
        "plugins:chatCardChartValue": "Value",
      };
      return copy[key] ?? key;
    },
    i18n: { language: "en", resolvedLanguage: "en" },
  }),
}));

vi.mock("@kandev/ui/chart", () => ({
  ChartContainer: (props: { children: ReactNode; "aria-label"?: string; className?: string }) => {
    captured.chartContainers.push(props);
    return (
      <div
        data-testid="chart-container"
        aria-label={props["aria-label"]}
        className={props.className}
      >
        {props.children}
      </div>
    );
  },
  ChartTooltip: () => null,
  ChartTooltipContent: () => null,
}));

vi.mock("recharts", () => ({
  Bar: (props: Record<string, unknown>) => {
    captured.bars.push(props);
    return null;
  },
  BarChart: (props: { children: ReactNode; data?: unknown[]; layout?: string }) => {
    captured.barCharts.push(props);
    return (
      <div data-testid="mock-bar-chart" data-layout={props.layout ?? "horizontal"}>
        {props.children}
      </div>
    );
  },
  CartesianGrid: () => null,
  Line: (props: Record<string, unknown>) => {
    captured.lines.push(props);
    return null;
  },
  LineChart: (props: { children: ReactNode; data?: unknown[] }) => {
    captured.lineCharts.push(props);
    return <div data-testid="mock-line-chart">{props.children}</div>;
  },
  XAxis: (props: Record<string, unknown>) => {
    captured.xAxes.push(props);
    return null;
  },
  YAxis: (props: Record<string, unknown>) => {
    captured.yAxes.push(props);
    return null;
  },
}));

import { Chart } from "./recipe-chart";

beforeEach(() => {
  captured.bars.length = 0;
  captured.barCharts.length = 0;
  captured.chartContainers.length = 0;
  captured.lineCharts.length = 0;
  captured.lines.length = 0;
  captured.xAxes.length = 0;
  captured.yAxes.length = 0;
});

afterEach(cleanup);

describe("recipe Chart", () => {
  it("renders an empty state when data is empty", () => {
    render(<Chart type="bar" title="Tasks by step" data={[]} />);

    expect(screen.getByText("Tasks by step")).toBeTruthy();
    expect(screen.getByText("No data to show")).toBeTruthy();
    expect(screen.queryByTestId("mock-bar-chart")).toBeNull();
  });

  it("uses custom emptyText when provided", () => {
    render(<Chart type="line" data={[]} emptyText="Add a habit entry to see your trend." />);

    expect(screen.getByText("Add a habit entry to see your trend.")).toBeTruthy();
  });

  it("renders a vertical bar chart with theme token color and accessible table", () => {
    render(
      <Chart
        type="bar"
        title="Tasks per step"
        valueLabel="Tasks"
        data={[
          { label: "Todo", value: 4 },
          { label: "In Progress", value: 2 },
          { label: "Done", value: 7 },
        ]}
      />,
    );

    expect(screen.getByTestId("mock-bar-chart")).toBeTruthy();
    expect(screen.getByTestId("chart-container").getAttribute("aria-label")).toBe("Tasks per step");
    expect(captured.bars[0]?.fill).toBe("var(--color-value)");
    expect(captured.bars[0]?.maxBarSize).toBe(48);
    expect(captured.bars[0]?.isAnimationActive).toBe(false);
    const directChild = captured.chartContainers[0]?.children as { type?: { name?: string } };
    expect(typeof directChild?.type).toBe("function");
    expect(directChild?.type?.name).toBe("BarChart");
    expect(screen.getByRole("table")).toBeTruthy();
    expect(screen.getByRole("columnheader", { name: "Tasks" })).toBeTruthy();
    expect(screen.getByRole("cell", { name: "In Progress" })).toBeTruthy();
    expect(screen.getByRole("cell", { name: "7" })).toBeTruthy();
  });

  it("renders a horizontal bar chart with scaled height for many values", () => {
    const many = Array.from({ length: 20 }, (_, i) => ({
      label: `Step number ${i + 1}`,
      value: i + 1,
    }));

    render(<Chart type="bar" orientation="horizontal" data={many} />);

    expect(screen.getByTestId("mock-bar-chart").getAttribute("data-layout")).toBe("vertical");
    expect(captured.yAxes[0]?.type).toBe("category");
    expect(captured.xAxes[0]?.type).toBe("number");
    const wrapper = screen.getByTestId("recipe-chart-plot");
    expect(wrapper.className).toContain("overflow-y-auto");
  });

  it("shows a dot for single-value line charts so the point is visible", () => {
    render(<Chart type="line" title="Today" data={[{ label: "Mon", value: 5 }]} />);

    expect(screen.getByTestId("mock-line-chart")).toBeTruthy();
    expect(captured.lines[0]?.dot).toBeTruthy();
  });

  it("hides dots for dense line charts with many values", () => {
    const many = Array.from({ length: 25 }, (_, i) => ({
      label: `D${i + 1}`,
      value: i,
    }));

    render(<Chart type="line" data={many} />);

    expect(captured.lines[0]?.dot).toBe(false);
  });

  it("clips long labels on axis ticks while keeping full labels in the accessible table", () => {
    const longLabel = "Very long workflow step name exceeding limit";
    render(<Chart type="bar" data={[{ label: longLabel, value: 3 }]} />);

    const formatter = captured.xAxes[0]?.tickFormatter as (value: unknown) => string;
    expect(formatter(longLabel)).toContain("…");
    expect(formatter(longLabel).length).toBeLessThanOrEqual(16);
    expect(screen.getByRole("cell", { name: longLabel })).toBeTruthy();
  });

  it("forces every bar to show a label when there are few vertical bars", () => {
    render(
      <Chart
        type="bar"
        data={[
          { label: "Customer Discovery & Interviews", value: 12 },
          { label: "Architecture & Design Review", value: 7 },
          { label: "Backend Implementation Sprint", value: 19 },
          { label: "Quality Assurance & Sign-off", value: 5 },
        ]}
      />,
    );

    expect(captured.xAxes[0]?.interval).toBe(0);
    expect(captured.xAxes[0]?.minTickGap).toBe(0);
  });

  it("keeps tick spacing guards when there are many vertical bars", () => {
    const many = Array.from({ length: 16 }, (_, i) => ({
      label: `Step ${i + 1}`,
      value: i + 1,
    }));
    render(<Chart type="bar" data={many} />);

    expect(captured.xAxes[0]?.interval).not.toBe(0);
    expect(captured.xAxes[0]?.minTickGap).toBe(20);
  });
});

describe("recipe Chart whole number value axes", () => {
  const wholeData = [
    { label: "Todo", value: 4 },
    { label: "Doing", value: 1 },
    { label: "Done", value: 7 },
  ];
  const fractionalData = [
    { label: "Half", value: 0.5 },
    { label: "One and a half", value: 1.5 },
  ];

  it("uses whole number ticks for vertical bars", () => {
    render(<Chart type="bar" data={wholeData} />);

    expect(captured.yAxes[0]?.allowDecimals).toBe(false);
    expect(captured.xAxes[0]?.allowDecimals).toBeUndefined();
  });

  it("uses whole number ticks for horizontal bars", () => {
    render(<Chart type="bar" orientation="horizontal" data={wholeData} />);

    expect(captured.xAxes[0]?.allowDecimals).toBe(false);
    expect(captured.yAxes[0]?.allowDecimals).toBeUndefined();
  });

  it("uses whole number ticks for lines", () => {
    render(<Chart type="line" data={wholeData} />);

    expect(captured.yAxes[0]?.allowDecimals).toBe(false);
  });

  it("ignores non-finite values when deciding whether ticks are whole numbers", () => {
    render(
      <Chart
        type="bar"
        data={[
          { label: "Whole", value: 3 },
          { label: "Bad", value: Number.NaN },
          { label: "Inf", value: Number.POSITIVE_INFINITY },
        ]}
      />,
    );

    expect(captured.yAxes[0]?.allowDecimals).toBe(false);
  });

  it("keeps decimal ticks for vertical bars with fractional values", () => {
    render(<Chart type="bar" data={fractionalData} />);

    expect(captured.yAxes[0]?.allowDecimals).toBe(true);
  });

  it("keeps decimal ticks for horizontal bars with fractional values", () => {
    render(<Chart type="bar" orientation="horizontal" data={fractionalData} />);

    expect(captured.xAxes[0]?.allowDecimals).toBe(true);
  });

  it("keeps decimal ticks for lines with fractional values", () => {
    render(<Chart type="line" data={fractionalData} />);

    expect(captured.yAxes[0]?.allowDecimals).toBe(true);
  });

  it("keeps decimal ticks when whole and fractional values are mixed", () => {
    render(
      <Chart
        type="bar"
        data={[
          { label: "Whole", value: 2 },
          { label: "Quarter", value: 0.25 },
        ]}
      />,
    );

    expect(captured.yAxes[0]?.allowDecimals).toBe(true);
  });
});

describe("recipe Chart value sanitization", () => {
  it("handles NaN, Infinity, negative, and zero values safely", () => {
    render(
      <Chart
        type="bar"
        data={[
          { label: "Zero", value: 0 },
          { label: "Neg", value: -3 },
          { label: "Bad", value: Number.NaN },
          { label: "Inf", value: Number.POSITIVE_INFINITY },
        ]}
      />,
    );

    const chartData = captured.barCharts[0]?.data as Array<{ label: string; value: number | null }>;
    expect(chartData.map((row) => row.value)).toEqual([0, -3, null, null]);
    expect(screen.getAllByRole("cell", { name: "-" })).toHaveLength(2);
  });

  it("sanitizes non-finite line values to null so lines break cleanly", () => {
    render(
      <Chart
        type="line"
        data={[
          { label: "A", value: 1 },
          { label: "B", value: Number.NaN },
          { label: "C", value: 3 },
        ]}
      />,
    );

    const chartData = captured.lineCharts[0]?.data as Array<{
      label: string;
      value: number | null;
    }>;
    expect(chartData.map((row) => row.value)).toEqual([1, null, 3]);
    expect(captured.lines[0]?.connectNulls).toBe(false);
  });
});
