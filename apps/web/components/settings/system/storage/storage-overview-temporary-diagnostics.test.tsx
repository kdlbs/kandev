import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { StorageOverviewResponse } from "@/lib/types/system";
import { StorageOverviewCard } from "./storage-overview-card";
import { degradedOverview } from "./storage-overview-card.test-fixtures";

const SYSTEM_TEMPORARY_TRIGGER_TEST_ID = "storage-resource-system-temporary-trigger";
const SYSTEM_TEMPORARY_RESOURCE_TEST_ID = "storage-resource-system-temporary";
const PERMISSION_DENIED_WARNING = "permission denied";

afterEach(cleanup);

describe("older temporary diagnostics", () => {
  it("shows one localized timeout and keeps older diagnostics under closed details", () => {
    const overview = {
      ...degradedOverview,
      summary: {
        ...degradedOverview.summary,
        system_temporary: {
          status: "partial",
          size_bytes: 24,
          included_in_total: false,
          reason: "deadline",
          roots: [
            {
              requested_path: "/tmp",
              path: "/tmp",
              status: "partial",
              size_bytes: 24,
              skipped_count: 1,
              warnings: [
                "context deadline exceeded",
                "context deadline exceeded\ncontext deadline exceeded",
                PERMISSION_DENIED_WARNING,
              ],
            },
          ],
          warnings: [
            "context deadline exceeded",
            PERMISSION_DENIED_WARNING,
            PERMISSION_DENIED_WARNING,
          ],
        },
      },
    } satisfies StorageOverviewResponse;

    render(<StorageOverviewCard overview={overview} onRunGoCache={vi.fn()} />);
    fireEvent.click(screen.getByTestId(SYSTEM_TEMPORARY_TRIGGER_TEST_ID));

    const resource = screen.getByTestId(SYSTEM_TEMPORARY_RESOURCE_TEST_ID);
    const technicalDetails = resource.querySelector("details");
    expect(resource.textContent).toContain("Scan timed out. Showing partial usage.");
    expect(resource.textContent).toContain(
      "Some entries could not be measured. See Technical details.",
    );
    expect(resource.textContent?.match(/could not be measured/g)).toHaveLength(1);
    expect(resource.textContent).not.toContain("context deadline exceeded");
    expect(technicalDetails?.hasAttribute("open")).toBe(false);
    expect(technicalDetails?.textContent).toContain(PERMISSION_DENIED_WARNING);

    fireEvent.click(
      screen.getByTestId("storage-resource-system-temporary-technical-details-trigger"),
    );
    expect(technicalDetails?.hasAttribute("open")).toBe(true);
    expect(screen.getByText(PERMISSION_DENIED_WARNING)).toBeTruthy();
  });
});

describe("current temporary diagnostics", () => {
  it("groups issues and keeps paths and Docker diagnostics under Technical details", () => {
    const dockerDiagnostic = "Cannot connect to Docker daemon at unix:///var/run/docker.sock";
    const firstSample = "/tmp/systemd-private-3f1c";
    const overview = {
      ...degradedOverview,
      summary: {
        ...degradedOverview.summary,
        docker: {
          ...degradedOverview.summary.docker,
          available: false,
          warnings: [dockerDiagnostic],
        },
        system_temporary: {
          status: "partial",
          size_bytes: 9.8 * 1024 ** 3,
          included_in_total: false,
          excluded_count: 14,
          issues: [
            {
              code: "permission_denied",
              count: 2,
              sample_paths: [firstSample, "/tmp/systemd-private-77ab"],
            },
            { code: "read_failed", count: 3, sample_paths: ["/tmp/read-failed"] },
          ],
          warnings: [`${firstSample}: permission denied`],
          roots: [
            {
              requested_path: "/tmp",
              path: "/tmp",
              status: "partial",
              size_bytes: 9.8 * 1024 ** 3,
              excluded_count: 14,
              issues: [
                {
                  code: "permission_denied",
                  count: 2,
                  sample_paths: [firstSample, "/tmp/systemd-private-77ab"],
                },
                { code: "read_failed", count: 3, sample_paths: ["/tmp/read-failed"] },
              ],
              warnings: [`${firstSample}: permission denied`],
              breakdown: {
                status: "partial",
                entries: [],
                other_observed_count: 0,
                other_observed_bytes: 0,
              },
            },
          ],
        },
      },
    } satisfies StorageOverviewResponse;

    render(<StorageOverviewCard overview={overview} onRunGoCache={vi.fn()} />);
    expect(screen.getByTestId("storage-docker-unavailable").textContent).toBe(
      "Docker is unavailable on the configured host.",
    );
    fireEvent.click(screen.getByTestId("storage-resource-managed-containers-trigger"));
    const dockerDetails = screen.getByTestId(
      "storage-resource-managed-containers-technical-details",
    );
    expect(dockerDetails.hasAttribute("open")).toBe(false);
    expect(dockerDetails.textContent).toContain(dockerDiagnostic);

    fireEvent.click(screen.getByTestId(SYSTEM_TEMPORARY_TRIGGER_TEST_ID));
    const resource = screen.getByTestId(SYSTEM_TEMPORARY_RESOURCE_TEST_ID);
    const technicalDetails = resource.querySelector("details");
    expect(resource.textContent).toContain(
      "2 folders need permission. Their size is not included.",
    );
    expect(resource.textContent).toContain(
      "3 entries could not be read. Their size is not included.",
    );
    expect(resource.textContent).not.toContain("Some entries could not be measured");
    expect(technicalDetails?.hasAttribute("open")).toBe(false);
    expect(technicalDetails?.textContent).toContain(firstSample);
    expect(technicalDetails?.textContent).toContain(`${firstSample}: permission denied`);

    fireEvent.click(
      screen.getByTestId("storage-resource-system-temporary-technical-details-trigger"),
    );
    expect(technicalDetails?.hasAttribute("open")).toBe(true);
    expect(screen.getByText(firstSample)).toBeTruthy();
    expect(
      screen.getByText("Left out by design: 14 links, sockets and other mounts."),
    ).toBeTruthy();
  });
});
