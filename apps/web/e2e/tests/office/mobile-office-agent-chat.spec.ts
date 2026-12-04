import { test, expect } from "../../fixtures/office-fixture";

test("agent profile opens a phone chat with an accessible composer", async ({
  testPage,
  officeSeed,
}) => {
  await testPage.goto(`/office/agents/${officeSeed.agentId}/channels`);
  const chat = testPage.getByTestId("agent-identity-strip").getByRole("link", { name: "Chat" });
  await expect(chat).toBeInViewport();
  expect((await chat.boundingBox())!.height).toBeGreaterThanOrEqual(44);
  const phone = testPage.viewportSize()!;
  await testPage.setViewportSize({ width: 820, height: phone.height });
  expect((await chat.boundingBox())!.height).toBeGreaterThanOrEqual(44);
  await testPage.setViewportSize(phone);
  await chat.click();
  const field = testPage.getByRole("textbox", { name: "Send a message..." });
  await expect(field).toBeEnabled();
  await field.fill("Hello");
  const button = testPage.getByRole("button", { name: "Send", exact: true });
  await expect(button).toBeInViewport();
  expect((await button.boundingBox())!.height).toBeGreaterThanOrEqual(44);
  const sent = testPage.waitForResponse(
    (r) =>
      r.url().endsWith(`/agents/${officeSeed.agentId}/chat`) && r.request().method() === "POST",
  );
  await button.tap();
  expect((await sent).ok()).toBe(true);
  await expect(testPage.getByText("Hello", { exact: true })).toBeVisible();
  await expect(testPage.getByRole("link", { name: "CEO", exact: true }).last()).toBeVisible();
  expect(
    await testPage.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth),
  ).toBe(true);
});

test("grant and revoke project chat access on a phone", async ({
  testPage,
  officeSeed,
  officeApi,
}) => {
  const projectName = "Phone chat coordination";
  await officeApi.createProject(officeSeed.workspaceId, projectName);
  await testPage.goto(
    `/office/agents/${officeSeed.agentId}/permissions?workspaceId=${officeSeed.workspaceId}`,
  );
  const permissions = testPage.getByTestId("agent-detail-section");
  const label = permissions.getByText(projectName, { exact: true });
  const access = permissions.getByRole("switch", { name: projectName, exact: true });
  const save = permissions.getByRole("button", { name: "Save Permissions", exact: true });
  await expect(access).toBeEnabled();
  await expect(access).not.toBeChecked();
  expect((await label.boundingBox())!.height).toBeGreaterThanOrEqual(44);
  await label.tap();
  await expect(save).toBeVisible();
  expect((await save.boundingBox())!.height).toBeGreaterThanOrEqual(44);
  await save.tap();
  await expect(save).toBeHidden();
  await testPage.reload();
  await expect(access).toBeEnabled();
  await expect(access).toBeChecked();

  await label.tap();
  await save.tap();
  await expect(save).toBeHidden();
  await testPage.reload();
  await expect(access).toBeEnabled();
  await expect(access).not.toBeChecked();
});
