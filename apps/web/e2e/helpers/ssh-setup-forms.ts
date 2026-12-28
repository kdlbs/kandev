import { expect, test, type Page } from "@playwright/test";
import { seedSSHLayout } from "./ssh-management-layout";
import { assertNoDocumentHorizontalOverflow, requireBox } from "./layout-assertions";

// UI discovery fixtures prove the submitted reference; no private key is read.
export async function exerciseSSHSetupForms(page: Page, baseUrl: string, touch: boolean) {
  const { identity } = await seedSSHLayout(baseUrl);
  const identities = [identity];
  let submittedReference = "";
  await page.route("**/api/v1/ssh/identities", (request) =>
    request.fulfill({
      json: {
        home_dir: "/home/fixture",
        identities: [
          {
            path: "/home/fixture/.ssh/deploy",
            display_path: "~/.ssh/deploy",
            key_type: "ssh-ed25519",
            encrypted: false,
            source: "ssh_dir",
          },
          {
            path: "/home/fixture/.ssh/locked",
            display_path: "~/.ssh/locked",
            key_type: "ssh-ed25519",
            encrypted: true,
            source: "ssh_dir",
          },
        ],
      },
    }),
  );
  await page.route("**/api/v1/ssh/managed/identities", (request) => {
    if (request.request().method() !== "POST") return request.fulfill({ json: identities });
    const body = request.request().postDataJSON();
    submittedReference = body.reference;
    const created = {
      ...identity,
      id: `file-${identities.length}`,
      label: body.label,
      kind: "file",
      reference: body.reference,
      public_key: "",
      dependencies: [],
    };
    identities.push(created);
    return request.fulfill({ json: created });
  });
  for (const width of touch ? [390] : [767, 768, 1280, 1920]) {
    await page.setViewportSize({ width, height: 1000 });
    await page.goto(`/settings/executors/ssh-connections?tab=identities&id=${identity.id}`);
    await expect(
      page.getByText("Test this identity by signing in through a connection.", { exact: true }),
    ).toBeVisible();
    await page.getByRole("link", { name: "New connection", exact: true }).click();
    await expect(page.getByLabel("Identity", { exact: true })).toHaveText(identity.label);
    await expect(
      page.getByText("Enter a connection name first.", { exact: true }).first(),
    ).toBeVisible();
    await page.getByLabel("Name", { exact: true }).fill(`New connection ${width}`);
    await page.getByLabel("Host", { exact: true }).fill("worker.invalid");
    await page.getByLabel("SSH user", { exact: true }).fill("deploy");
    await expect(
      page.getByText("Save this connection, verify the server key, then test sign-in.", {
        exact: true,
      }),
    ).toBeVisible();
    const name = await requireBox(page.getByLabel("Name", { exact: true }), "connection name");
    const picker = await requireBox(
      page.getByLabel("Identity", { exact: true }),
      "connection identity",
    );
    if (width >= 1280) expect(Math.abs(name.y - picker.y)).toBeLessThanOrEqual(2);
    if (width < 768) expect(picker.y).toBeGreaterThan(name.y + name.height);
    await assertNoDocumentHorizontalOverflow(page);
    await page.screenshot({
      path: test.info().outputPath(`new-connection-${width}.png`),
      fullPage: true,
      animations: "disabled",
    });
    await page.goto("/settings/executors/ssh-connections?tab=identities&new=1");
    await page.getByLabel("Name", { exact: true }).fill(`File identity ${width}`);
    await page.locator("#ssh-identity-kind").selectOption("file");
    await expect(page.getByText(/Managed keys are encrypted by Kandev/)).toHaveCount(0);
    await page.getByTestId("ssh-identity-file-select").click();
    await expect(page.getByRole("option").filter({ hasText: "~/.ssh/locked" })).toHaveAttribute(
      "aria-disabled",
      "true",
    );
    await page.getByRole("option").filter({ hasText: "~/.ssh/deploy" }).click();
    await expect(page.getByRole("listbox")).toBeHidden();
    await assertNoDocumentHorizontalOverflow(page);
    await page.screenshot({
      path: test.info().outputPath(`new-identity-${width}.png`),
      fullPage: true,
      animations: "disabled",
    });
    await page.getByRole("button", { name: "Create identity", exact: true }).click();
    await expect(
      page.getByRole("heading", { name: `File identity ${width}`, exact: true }),
    ).toBeVisible();
    expect(submittedReference).toBe("/home/fixture/.ssh/deploy");
  }
  await page.evaluate(() => {
    document.cookie = "kandev_locale=pseudo; path=/; max-age=31536000; SameSite=Lax";
  });
  for (const path of ["?new=1", "?tab=identities&new=1"]) {
    await page.goto(`/settings/executors/ssh-connections${path}`);
    await expect(page.locator("html")).toHaveAttribute("lang", "pseudo");
    if (path.includes("identities")) await page.locator("#ssh-identity-kind").selectOption("file");
    await assertNoDocumentHorizontalOverflow(page);
    await page.screenshot({
      path: test
        .info()
        .outputPath(
          path.includes("identities") ? "new-identity-pseudo.png" : "new-connection-pseudo.png",
        ),
      fullPage: true,
      animations: "disabled",
    });
  }
}
