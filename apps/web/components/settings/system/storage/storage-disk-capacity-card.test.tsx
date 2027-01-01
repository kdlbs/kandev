import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import type { StorageDiskCapacityResponse } from "@/lib/types/system";
import { StorageDiskCapacityCard } from "./storage-disk-capacity-card";

afterEach(cleanup);

const CARD_TEST_ID = "storage-disk-capacity-card";
const USED_PERCENT_TEST_ID = "storage-disk-used-percent";
const SEVERITY_ATTR = "data-severity";
const VAR_TMP = "/var/tmp";

const disk: StorageDiskCapacityResponse = {
  path: "/data",
  total_bytes: 100 * 1024 ** 3,
  used_bytes: 80 * 1024 ** 3,
  available_bytes: 20 * 1024 ** 3,
  used_percent: 80,
  available: true,
  observed_at: "2026-09-28T10:00:00Z",
};

function temporaryRoot(overrides: Record<string, unknown> = {}) {
  return {
    requested_path: VAR_TMP,
    path: "/tmp",
    aliases: [VAR_TMP],
    total_bytes: 100 * 1024 ** 3,
    used_bytes: 95 * 1024 ** 3,
    available_bytes: 5 * 1024 ** 3,
    used_percent: 95,
    available: true,
    observed_at: "2026-09-28T10:00:00Z",
    shared_with_home: false,
    ...overrides,
  } as StorageDiskCapacityResponse["temporary_roots"] extends (infer T)[] | undefined ? T : never;
}

describe("StorageDiskCapacityCard", () => {
  it("renders compact percentage, free space, warning and accessible progress value", () => {
    render(<StorageDiskCapacityCard disk={disk} />);

    expect(screen.getByTestId(CARD_TEST_ID).getAttribute(SEVERITY_ATTR)).toBe("warning");
    expect(screen.getByTestId(USED_PERCENT_TEST_ID).textContent).toContain("80% used");
    expect(screen.getByText("20 GB free of 100 GB")).toBeTruthy();
    expect(screen.getByRole("progressbar").getAttribute("aria-valuenow")).toBe("80");
    expect(screen.getByTestId("storage-disk-threshold-warning").textContent).toContain(
      "becoming full",
    );
    expect(screen.getByTestId("storage-disk-capacity-path").textContent).toContain("/data");
    expect(screen.getByTestId("storage-disk-observed-at").textContent).toContain("Measured");
    expect(screen.getByTestId("storage-disk-status").textContent).toContain("Last measured");
  });

  it("uses critical styling at exactly 90 percent full or zero free bytes", () => {
    render(
      <StorageDiskCapacityCard
        disk={{
          ...disk,
          used_percent: 90,
          used_bytes: 90 * 1024 ** 3,
          available_bytes: 10 * 1024 ** 3,
        }}
      />,
    );
    expect(screen.getByTestId("storage-main-disk-meter").getAttribute(SEVERITY_ATTR)).toBe(
      "critical",
    );

    cleanup();
    render(<StorageDiskCapacityCard disk={{ ...disk, used_percent: 70, available_bytes: 0 }} />);
    expect(screen.getByTestId("storage-main-disk-meter").getAttribute(SEVERITY_ATTR)).toBe(
      "critical",
    );
  });

  it("clamps invalid percentages before rendering the progress bar", () => {
    render(<StorageDiskCapacityCard disk={{ ...disk, used_percent: 120 }} />);

    expect(screen.getByRole("progressbar").getAttribute("aria-valuenow")).toBe("100");
    expect(screen.getByTestId(USED_PERCENT_TEST_ID).textContent).toContain("100% used");
  });

  it("renders checking and unavailable alternates without inventing capacity", () => {
    const { rerender } = render(<StorageDiskCapacityCard disk={null} loading />);
    expect(screen.getAllByText("Checking...").length).toBeGreaterThan(0);
    expect(screen.queryByRole("progressbar")).toBeNull();

    rerender(
      <StorageDiskCapacityCard disk={{ ...disk, available: false, warning: "unavailable" }} />,
    );
    expect(screen.getByTestId("storage-disk-unavailable")).toBeTruthy();
    expect(screen.queryByRole("progressbar")).toBeNull();

    rerender(<StorageDiskCapacityCard disk={null} loading={false} error="disk request failed" />);
    expect(screen.getByTestId("storage-disk-error").textContent).toContain("disk request failed");
    expect(screen.getByTestId("storage-temporary-disk-error").textContent).toContain(
      "disk request failed",
    );
    expect(screen.getAllByTestId("storage-temporary-disk-unavailable").length).toBeGreaterThan(0);
    expect(screen.queryByText("Checking...")).toBeNull();
  });
});

describe("StorageDiskCapacityCard temporary volumes", () => {
  it("shows temporary filesystem pressure beside home capacity", () => {
    render(<StorageDiskCapacityCard disk={{ ...disk, temporary_roots: [temporaryRoot()] }} />);

    const temporary = screen.getByTestId("storage-temporary-disk-capacity-0");
    expect(temporary.getAttribute(SEVERITY_ATTR)).toBe("critical");
    expect(temporary.textContent).toContain("95% used");
    expect(screen.getByTestId("storage-temporary-disk-warning").textContent).toContain(
      "critically full",
    );
    expect(screen.getByTestId("storage-disk-view-temporary")).toBeTruthy();
    expect(screen.getByText(/Temporary-file operations can fail/)).toBeTruthy();
  });

  it("collapses known temporary aliases so a shared filesystem counts once", () => {
    render(
      <StorageDiskCapacityCard
        disk={{
          ...disk,
          temporary_roots: [
            temporaryRoot(),
            temporaryRoot({
              path: "/tmp",
              requested_path: VAR_TMP,
              aliases: ["/tmp", VAR_TMP],
            }),
          ],
        }}
      />,
    );

    expect(screen.getAllByTestId("storage-temporary-disk-capacity-0")).toHaveLength(1);
    expect(screen.queryByTestId("storage-temporary-disk-capacity-1")).toBeNull();
    expect(screen.getByTestId("storage-temporary-disk-used-percent")).toBeTruthy();
  });

  it("labels an uncertain temporary relationship and preserves stale details", () => {
    const props = {
      disk: {
        ...disk,
        temporary_roots_warning: "temporary storage paths unavailable",
        temporary_roots: [
          temporaryRoot({
            used_percent: 40,
            stale: true,
            shared_with_home: null,
            observed_at: "2026-09-28T10:00:00.000Z",
          }),
        ],
      },
    };
    const { rerender } = render(<StorageDiskCapacityCard {...props} />);

    expect(screen.getByTestId("storage-temporary-disk-refresh-failed")).toBeTruthy();
    expect(screen.getByTestId("storage-temporary-disk-stale").textContent).toContain(
      "latest refresh failed",
    );
    expect(screen.getByText("The filesystem relationship to Kandev home is unknown.")).toBeTruthy();
    expect(screen.getByTestId("storage-temporary-disk-used-percent").textContent).toContain("40%");

    rerender(
      <StorageDiskCapacityCard
        {...props}
        disk={{ ...props.disk, temporary_roots_warning: undefined }}
        error="temporary capacity request failed"
      />,
    );
    expect(screen.getByTestId("storage-temporary-disk-refresh-failed")).toBeTruthy();
  });

  it("does not describe a never-measured temporary capacity as a stale success", () => {
    render(
      <StorageDiskCapacityCard
        disk={{
          ...disk,
          temporary_roots: [
            temporaryRoot({
              total_bytes: 0,
              used_bytes: 0,
              available_bytes: 0,
              used_percent: 0,
              available: false,
              warning: "disk usage unavailable",
              shared_with_home: null,
            }),
          ],
        }}
      />,
    );

    expect(screen.getAllByTestId("storage-temporary-disk-unavailable").length).toBeGreaterThan(0);
    expect(screen.queryByTestId("storage-temporary-disk-stale")).toBeNull();
  });
});
