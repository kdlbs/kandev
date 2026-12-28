import { expect, test, type Page, type Locator } from "@playwright/test";
import type { SSHWorkspaceScan } from "../../lib/types/http-ssh";
import { dwell } from "./causal-waits";
import { assertNoDocumentHorizontalOverflow } from "./layout-assertions";

type Fixture = {
  report: () => SSHWorkspaceScan;
  replace: (value: SSHWorkspaceScan) => void;
  scans: () => number;
};

export async function exerciseWorkspaceRemoval(page: Page, mobile: boolean, fixture: Fixture) {
  const card = page.getByTestId("ssh-workspaces-card");
  const scan = card.getByTestId("ssh-workspaces-scan");
  const list = card.locator('[data-testid="ssh-workspaces-list"]:visible');
  const row = (name: string) => list.getByTestId("ssh-workspace-row").filter({ hasText: name });
  const activate = (locator: Locator) => (mobile ? locator.tap() : locator.click());
  let outcome = "refused";
  let lastBody: Record<string, unknown> = {};
  await page.route(
    "**/api/v1/ssh/executors/workspace-scan-fixture/workspaces/remove",
    async (route) => {
      lastBody = route.request().postDataJSON();
      if (outcome === "changed" || outcome === "busy") {
        await route.fulfill({
          status: 409,
          json: { code: outcome === "changed" ? "connection_changed" : "workspace_busy" },
        });
      } else if (outcome === "failed") {
        await route.fulfill({ status: 502, json: { error: "ssh_workspace_removal_failed" } });
      } else {
        if (outcome === "removed")
          fixture.replace({
            ...fixture.report(),
            workspaces: fixture.report().workspaces.filter((item) => item.name !== lastBody.name),
          });
        await route.fulfill({
          json: {
            removed: outcome === "removed",
            reason: outcome === "removed" ? undefined : "unpushed_commits",
          },
        });
      }
    },
  );
  const rescan = async () => {
    const response = page.waitForResponse((response) => response.url().endsWith("/workspaces"));
    await activate(scan);
    await response;
  };
  await rescan();
  const unknown = fixture.report().workspaces.find((item) => item.state === "unknown")!;
  const unknownRow = row(unknown.name);
  await expect(unknownRow.getByTestId("ssh-workspace-remove")).toBeEnabled();
  await expect(row("active-directory").getByTestId("ssh-workspace-remove")).toHaveCount(0);
  const dialog = page.getByTestId("ssh-workspace-remove-dialog");
  const confirm = dialog.getByTestId("ssh-workspace-remove-confirm");
  const submit = async () => {
    const response = page.waitForResponse((response) =>
      response.url().endsWith("/workspaces/remove"),
    );
    const scanned =
      outcome === "changed"
        ? null
        : page.waitForResponse((response) => response.url().endsWith("/workspaces"));
    await activate(confirm);
    await response;
    if (scanned) await scanned;
  };
  await activate(unknownRow.getByTestId("ssh-workspace-remove"));
  await expect(confirm).toBeDisabled();
  await expect(dialog).toContainText("Workspace scan");
  await page.screenshot({
    path: test.info().outputPath("workspace-dialog.png"),
    fullPage: true,
    animations: "disabled",
  });
  if (mobile) expect((await confirm.boundingBox())?.height).toBeGreaterThanOrEqual(44);
  await activate(
    dialog.getByText("I understand that another Kandev installation may own this directory.", {
      exact: true,
    }),
  );
  await submit();
  await expect(dialog).toBeHidden();
  await expect(unknownRow.getByRole("status")).toHaveText("Unpushed commits");
  await expect(scan).toBeEnabled();
  expect(lastBody).toEqual({
    expected_stamp: "workspace-route",
    root: "/work",
    name: unknown.name,
    acknowledge_unknown: true,
  });
  await unknownRow.scrollIntoViewIfNeeded();
  await page.screenshot({
    path: test.info().outputPath("workspace-refused.png"),
    fullPage: true,
    animations: "disabled",
  });
  outcome = "changed";
  const count = fixture.scans();
  await activate(unknownRow.getByTestId("ssh-workspace-remove"));
  await activate(
    dialog.getByText("I understand that another Kandev installation may own this directory.", {
      exact: true,
    }),
  );
  await submit();
  await expect(dialog).toBeHidden();
  await expect(card).toContainText(
    "The connection changed. Scan this host again before removing a directory.",
  );
  for (const button of await list.getByTestId("ssh-workspace-remove").all())
    await expect(button).toBeDisabled();
  await dwell(
    page,
    300,
    "negative-assertion",
    "A changed connection requires an explicit scan before another removal.",
  );
  expect(fixture.scans()).toBe(count);
  await card.evaluate((element) => element.scrollIntoView({ block: "start" }));
  await page.screenshot({
    path: test.info().outputPath("workspace-connection-changed.png"),
    fullPage: true,
    animations: "disabled",
  });
  fixture.replace({ ...fixture.report(), connection_stamp: "new-route" });
  await rescan();
  const archived = row("large-archived");
  await expect(archived.getByTestId("ssh-workspace-remove")).toBeEnabled();
  for (const [mode, message] of [
    ["busy", "This directory is busy. Try again after the current operation finishes."],
    ["failed", "Cleanup failed"],
  ]) {
    outcome = mode;
    await activate(archived.getByTestId("ssh-workspace-remove"));
    await expect(dialog.getByRole("checkbox")).toHaveCount(0);
    await submit();
    await expect(archived.getByRole("status")).toHaveText(message);
    await expect(archived.getByTestId("ssh-workspace-remove")).toBeEnabled();
  }
  outcome = "removed";
  await activate(archived.getByTestId("ssh-workspace-remove"));
  await submit();
  await expect(archived).toHaveCount(0);
  expect(lastBody.expected_stamp).toBe("new-route");
  await assertNoDocumentHorizontalOverflow(page);
}
