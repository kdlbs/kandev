import { expect, test, type Page } from "@playwright/test";
import type { SSHWorkspaceScan } from "../../lib/types/http-ssh";
import { assertNoDocumentHorizontalOverflow } from "./layout-assertions";
import { dwell } from "./causal-waits";
import { exerciseWorkspaceRemoval } from "./ssh-workspace-removal";

export async function exerciseSSHWorkspaces(page: Page, mobile: boolean) {
  const id = "workspace-scan-fixture";
  let requests = 0;
  let fail = false;
  let report: SSHWorkspaceScan = {
    connection_stamp: "workspace-route",
    scanned_at: "2026-12-27T12:00:00Z",
    roots: [{ path: "/work" }, { path: "/unreadable", error: "ssh_workspace_scan_failed" }],
    workspaces: [
      {
        root: "/work",
        name: "large-archived",
        state: "archived",
        size_bytes: 4096,
        modified_at: "2026-12-27T11:00:00Z",
        task: { id: "archived", title: "Archived task" },
        last_cleanup: {
          outcome: "skipped",
          reason: "unpushed_commits",
          at: "2026-12-27T11:30:00Z",
        },
      },
      {
        root: "/work",
        name: "unknown-" + "long-name-".repeat(15),
        state: "unknown",
        size_bytes: null,
        modified_at: "2026-12-27T11:00:00Z",
      },
      {
        root: "/work",
        name: "active-directory",
        state: "active",
        size_bytes: 1024,
        modified_at: "2026-12-27T11:00:00Z",
        task: { id: "active", title: "Active task" },
      },
      {
        root: "/work",
        name: "interrupted-directory",
        state: "deleted",
        size_bytes: 512,
        modified_at: "2026-12-27T11:00:00Z",
        removal_id: "operation",
        blocked_reason: "removal_incomplete",
      },
    ],
  };
  const populated = report;
  await page.route(`**/api/v1/executors/${id}`, (route) =>
    route.fulfill({ json: { id, name: "Workspace scan", type: "ssh", config: {} } }),
  );
  await page.route(`**/api/v1/ssh/executors/${id}/sessions`, (route) =>
    route.fulfill({ json: [] }),
  );
  await page.route(`**/api/v1/ssh/executors/${id}/workspaces`, (route) => {
    requests++;
    return route.fulfill(
      fail ? { status: 502, json: { error: "ssh_workspace_scan_failed" } } : { json: report },
    );
  });
  await page.goto(`/settings/executors/ssh/${id}`);
  const card = page.getByTestId("ssh-workspaces-card");
  await expect(card).toBeVisible();
  await card.scrollIntoViewIfNeeded();
  const scan = card.getByRole("button", { name: "Scan host", exact: true });
  if (mobile) {
    const target = await scan.boundingBox();
    expect(target?.height).toBeGreaterThanOrEqual(44);
  }
  const activate = () => (mobile ? scan.tap() : scan.click());
  const capture = async (name: string) => {
    await card.evaluate((element) => element.scrollIntoView({ block: "start" }));
    await page.screenshot({
      path: test.info().outputPath(name),
      fullPage: true,
      animations: "disabled",
    });
  };
  await dwell(
    page,
    300,
    "negative-assertion",
    "The workspace list must remain idle until Scan host is selected.",
  );
  expect(requests).toBe(0);
  await capture("workspace-initial.png");
  fail = true;
  await activate();
  await expect(card.getByRole("status")).toContainText("Could not scan this host");
  await capture("workspace-failed.png");
  fail = false;
  await activate();
  const visibleList = card.locator('[data-testid="ssh-workspaces-list"]:visible');
  await expect(visibleList.getByText("Unpushed commits", { exact: false })).toBeVisible();
  await expect(visibleList.getByText("Removal incomplete", { exact: true })).toBeVisible();
  await expect(card.getByText("Could not read /unreadable.", { exact: true })).toBeVisible();
  await assertNoDocumentHorizontalOverflow(page);
  await capture("workspace-list.png");
  if (mobile) {
    await visibleList.getByText("Removal incomplete", { exact: true }).scrollIntoViewIfNeeded();
    await page.screenshot({
      path: test.info().outputPath("workspace-list-tail.png"),
      fullPage: true,
      animations: "disabled",
    });
  }
  fail = true;
  await activate();
  await expect(card.getByRole("status")).toContainText("These results are outdated");
  await expect(visibleList.getByText("large-archived", { exact: true })).toBeVisible();
  fail = false;
  report = { ...report, roots: [{ path: "/work" }], workspaces: [] };
  await activate();
  await expect(
    card.getByText("No task directories were found in the readable roots.", { exact: true }),
  ).toBeVisible();
  await capture("workspace-empty.png");
  expect(requests).toBe(4);
  report = populated;
  await exerciseWorkspaceRemoval(page, mobile, {
    report: () => report,
    replace: (value) => {
      report = value;
    },
    scans: () => requests,
  });
}
