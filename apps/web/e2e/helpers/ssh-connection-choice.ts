import { expect, test, type Page } from "@playwright/test";
import { assertNoDocumentHorizontalOverflow } from "./layout-assertions";

// UI fixtures prove collection, selection and navigation without contacting a host.
export async function exerciseSSHConnectionChoice(page: Page) {
  let failRead = true;
  let populated = false;
  const destination = {
    id: "choice-target",
    name: "Untrusted target",
    host: "choice.invalid",
    port: 22,
    user: "builder",
    identity_id: "choice-key",
    fingerprint: "",
    public_key: "",
    version: 1,
    revision: 1,
  };
  await page.route("**/api/v1/ssh/managed/identities", (route) =>
    route.fulfill({
      json: [
        {
          id: "choice-key",
          label: "Choice key",
          kind: "managed",
          public_key: "",
          fingerprint: "key-pin",
          generation: "fixture",
          version: 1,
        },
      ],
    }),
  );
  await page.route("**/api/v1/ssh/managed/connections", (route) => {
    if (failRead) return route.fulfill({ status: 503, json: { error: "ssh_operation_failed" } });
    return route.fulfill({
      json: populated
        ? [
            { destination, stamp: "untrusted" },
            {
              destination: {
                ...destination,
                id: "ready-choice",
                name: "Ready target",
                fingerprint: "pin",
                verified_route: "ready",
              },
              stamp: "ready",
            },
          ]
        : [],
    });
  });
  await page.goto("/settings/executors/new/ssh");
  await page.getByLabel("Name", { exact: true }).fill("Preserved choice draft");
  await expect(page.getByRole("button", { name: "Retry", exact: true })).toBeVisible();
  await expect(
    page.getByText("No connections yet. Save a host to begin setup.", { exact: true }),
  ).toHaveCount(0);
  await page.getByRole("button", { name: "Retry", exact: true }).scrollIntoViewIfNeeded();
  await page.screenshot({ path: test.info().outputPath("choice-failed.png") });
  failRead = false;
  await page.getByRole("button", { name: "Retry", exact: true }).click();
  await expect(
    page.getByText("No connections yet. Save a host to begin setup.", { exact: true }),
  ).toBeVisible();
  await expect(page.getByLabel("Name", { exact: true })).toHaveValue("Preserved choice draft");
  await expect(page.getByRole("button", { name: "New connection", exact: true })).toHaveAttribute(
    "data-variant",
    "default",
  );
  await settleAnimations(page);
  await page.screenshot({ path: test.info().outputPath("choice-empty.png") });
  await page.getByRole("button", { name: "New connection", exact: true }).click();
  await expect(page).toHaveURL(/new=1/);
  populated = true;
  await page.getByRole("button", { name: "Return to executor", exact: true }).click();
  await page.getByLabel("Shared connection", { exact: true }).click();
  const options = page.getByRole("option");
  await expect(options).toHaveCount(3);
  await expect(options.nth(1)).toContainText("Ready target");
  await expect(options.nth(2)).toContainText("Untrusted target");
  await expect(options.nth(2)).toContainText("builder@choice.invalid:22");
  await settleAnimations(page);
  await page.screenshot({ path: test.info().outputPath("choice-options.png") });
  await options.nth(2).click();
  await expect(page.getByRole("button", { name: "Test executor", exact: true })).toBeDisabled();
  await expect(page.getByRole("button", { name: "Save", exact: true })).toBeDisabled();
  await assertNoDocumentHorizontalOverflow(page);
  await page
    .getByRole("button", { name: "Review connection", exact: true })
    .scrollIntoViewIfNeeded();
  await page.screenshot({ path: test.info().outputPath("choice-blocked.png") });
  await page.getByRole("button", { name: "Review connection", exact: true }).click();
  await expect(page).toHaveURL(/id=choice-target/);
  await expect(page.getByRole("button", { name: "Inspect host key", exact: true })).toBeVisible();
  await page.getByRole("button", { name: "Return to executor", exact: true }).click();
  await expect(page.getByLabel("Name", { exact: true })).toHaveValue("Preserved choice draft");
  await expect(page.getByLabel("Shared connection", { exact: true })).toHaveText(
    "Untrusted target",
  );
}

async function settleAnimations(page: Page) {
  await page.locator("body").evaluate(async (node) => {
    await Promise.all(
      node
        .getAnimations({ subtree: true })
        .filter((animation) => animation.effect?.getComputedTiming().iterations !== Infinity)
        .map((animation) => animation.finished.catch(() => undefined)),
    );
  });
}
