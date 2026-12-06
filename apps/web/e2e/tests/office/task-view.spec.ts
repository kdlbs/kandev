import { expect, test } from "../../fixtures/office-fixture";

test("groups studio projects and restores the filtered, sorted task list after refresh", async ({
  apiClient,
  officeSeed,
  testPage: page,
}, testInfo) => {
  const names = ["Atlas", "Beacon", "Cinder"];
  for (const name of names) {
    const res = await apiClient.rawRequest(
      "POST",
      `/api/v1/office/workspaces/${officeSeed.workspaceId}/projects`,
      { name },
    );
    expect(res.ok).toBeTruthy();
    const body = await res.json();
    const projectId = body.project?.id ?? body.id;
    for (const title of ["Arrival", "Departure"]) {
      const task = await apiClient.rawRequest("POST", "/api/v1/tasks", {
        title: name + " " + title,
        description: "",
        workspace_id: officeSeed.workspaceId,
        workflow_id: officeSeed.workflowId,
        project_id: projectId,
      });
      expect(task.ok).toBeTruthy();
    }
  }
  await page.goto("/office/tasks");
  const button = (name: string) => page.getByRole("button", { name, exact: true });
  await button("Group by").click();
  await button("Project").click();
  await page.keyboard.press("Escape");
  for (const name of names)
    await expect(page.getByRole("heading", { name, exact: true })).toBeVisible();
  await expect(button("Project")).toBeHidden();
  await page.screenshot({ path: testInfo.outputPath("grouped.png") });
  await testInfo.attach("Grouped studio projects", {
    path: testInfo.outputPath("grouped.png"),
    contentType: "image/png",
  });
  await button("Sort").click();
  await button("Title").click();
  await button("Asc").click();
  await page.keyboard.press("Escape");
  await button("Filter").click();
  const select = page.getByRole("combobox", { name: "Project" });
  await select.selectOption({ label: "Cinder" });
  await page.keyboard.press("Escape");
  await page.reload();
  await expect(page.getByRole("heading", { name: "Cinder", exact: true })).toBeVisible();
  await expect(page.getByText(/^Cinder (Arrival|Departure)$/)).toHaveText([
    "Cinder Arrival",
    "Cinder Departure",
  ]);
  await expect(page.getByRole("heading", { name: "Atlas", exact: true })).toHaveCount(0);
  await button("Filter").click();
  await expect(select.locator("option:checked")).toHaveText("Cinder");
  await select.selectOption("");
  await page.keyboard.press("Escape");
  await expect(page.getByRole("heading", { name: "Atlas", exact: true })).toBeVisible();
  // Reduce the server page size so the desired project has no cards on the first page.
  await page.route(`**/workspaces/${officeSeed.workspaceId}/tasks?**`, async (route) => {
    const url = new URL(route.request().url());
    url.searchParams.set("limit", "1");
    await route.continue({ url: url.href });
  });
  await page.reload();
  await page.getByTestId("task-view-board").click();
  await button("Filter").click();
  await select.selectOption({ label: "Atlas" });
  await page.keyboard.press("Escape");
  const atlasCards = page.getByText(/^Atlas (Arrival|Departure)$/);
  await expect(atlasCards).toHaveCount(1);
  await button("Load more").click();
  await expect(atlasCards).toHaveCount(2);
});
