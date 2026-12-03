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
