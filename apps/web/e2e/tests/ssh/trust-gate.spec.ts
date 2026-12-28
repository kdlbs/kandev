import { randomUUID } from "node:crypto";
import { readFileSync } from "node:fs";
import path from "node:path";
import type { SSHRoute } from "../../../lib/types/http-ssh-connections";
import { generateKeypair, execInContainer, type SSHServerHandle } from "../../helpers/ssh";
import { test, expect } from "../../fixtures/ssh-test-base";
import {
  createSSHRoute,
  managedSSHRequest,
  sshBinding,
  observeSSHRoute,
  readSSHRoute,
  trustAndTestSSHRoute,
} from "../../helpers/ssh-managed-fixture";
import { SSHSettingsPage } from "../../pages/SSHSettingsPage";

test("executor shows an untrusted route but requires trust and successful access", async ({
  backend,
  seedData,
  testPage,
}) => {
  const route = await createSSHRoute(backend.baseUrl, "Untrusted connection", seedData.sshTarget);
  const page = new SSHSettingsPage(testPage);
  await page.gotoNew();
  await page.selectConnection(route.destination.id);
  await expect(page.testButton).toBeDisabled();
  await expect(page.saveButton).toBeDisabled();
  await observeSSHRoute(backend.baseUrl, route);
  expect((await readSSHRoute(backend.baseUrl, route.destination.id)).destination.fingerprint).toBe(
    "",
  );

  await trustAndTestSSHRoute(backend.baseUrl, route);
  await testPage.reload();
  await page.selectConnection(route.destination.id);
  await expect(page.testButton).toBeEnabled();
  await expect(page.saveButton).toBeDisabled();
});

async function trustOnly(baseUrl: string, route: SSHRoute) {
  const observation = await observeSSHRoute(baseUrl, route);
  return managedSSHRequest<SSHRoute>(baseUrl, `/connections/${route.destination.id}/trust`, {
    expected_stamp: observation.stamp,
    receipt: observation.receipt,
    fingerprint: observation.fingerprint,
  });
}

async function rejectedConnection(baseUrl: string, target: SSHServerHandle, name: string) {
  const identityFile = path.join(target.workDir, `rejected-${randomUUID()}`);
  generateKeypair(identityFile);
  const route = await trustOnly(
    baseUrl,
    await createSSHRoute(baseUrl, name, target, {
      identity: { kind: "file", reference: identityFile },
    }),
  );
  return { route, publicKey: readFileSync(`${identityFile}.pub`, "utf8").trim() };
}

const rejection =
  "The remote account rejected this identity. Authorize its public key or choose another identity.";

// @covers AC-EXECUTORS-SSH-SETUP-002.1 AC-EXECUTORS-SSH-SETUP-002.2
test("connection page persists real SSH rejection and replaces it after authorization", async ({
  backend,
  seedData,
  testPage,
}) => {
  test.setTimeout(120_000);
  const { route, publicKey } = await rejectedConnection(
    backend.baseUrl,
    seedData.sshTarget,
    "Page sign-in retry",
  );
  expect(route.destination.last_test).toBeUndefined();
  await testPage.goto(`/settings/executors/ssh-connections?id=${route.destination.id}`);
  await testPage.getByRole("button", { name: "Test SSH access", exact: true }).click();
  await expect(testPage.getByText(rejection).first()).toBeVisible();
  const failed = await readSSHRoute(backend.baseUrl, route.destination.id);
  expect(failed.destination.last_test).toMatchObject({
    stamp: failed.stamp,
    code: "ssh_authentication_rejected",
    hop: "destination",
  });
  expect(failed.destination.verified_route).toBeFalsy();
  await testPage.reload();
  await expect(testPage.getByText(rejection).first()).toBeVisible();
  await expect(testPage.locator("time")).toHaveAttribute(
    "datetime",
    failed.destination.last_test!.at,
  );
  await testPage.screenshot({
    path: test.info().outputPath("real-sign-in-rejected.png"),
    fullPage: true,
    animations: "disabled",
  });
  execInContainer(seedData.sshTarget, [
    "sh",
    "-c",
    'printf "%s\n" "$1" >> /home/kandev/.ssh/authorized_keys',
    "sh",
    publicKey,
  ]);
  await testPage.getByRole("button", { name: "Test SSH access", exact: true }).click();
  await expect(testPage.getByText("SSH access verified", { exact: true })).toBeVisible();
  const verified = await readSSHRoute(backend.baseUrl, route.destination.id);
  expect(verified.destination.verified_route).toBe(verified.stamp);
  expect(verified.destination.last_test?.code).toBeFalsy();
  expect(verified.destination.last_test?.stamp).toBe(verified.stamp);
  await testPage.reload();
  await expect(testPage.getByText("SSH access verified", { exact: true })).toBeVisible();
  await expect(testPage.locator("time")).toHaveAttribute(
    "datetime",
    verified.destination.last_test!.at,
  );
  await expect(testPage.getByText(rejection).first()).toHaveCount(0);
  await testPage.screenshot({
    path: test.info().outputPath("real-sign-in-verified.png"),
    fullPage: true,
    animations: "disabled",
  });
});

// @covers AC-EXECUTORS-SSH-SETUP-001.2 AC-EXECUTORS-SSH-SETUP-001.4
test("executor setup tests unverified connections and refuses a rejected binding", async ({
  backend,
  seedData,
  testPage,
  apiClient,
}) => {
  test.setTimeout(120_000);
  const { route: rejected } = await rejectedConnection(
    backend.baseUrl,
    seedData.sshTarget,
    "Rejected setup connection",
  );
  const accepted = await trustOnly(
    backend.baseUrl,
    await createSSHRoute(backend.baseUrl, "Accepted setup connection", seedData.sshTarget),
  );
  expect(accepted.destination.verified_route).toBeFalsy();
  const page = new SSHSettingsPage(testPage);
  await page.gotoNew();
  await page.nameInput.fill("Rejected executor");
  await page.selectConnection(rejected.destination.id);
  await page.testButton.click();
  await expect(testPage.getByText(rejection).first()).toBeVisible();
  await expect(page.saveButton).toBeDisabled();
  await testPage.reload();
  await page.selectConnection(rejected.destination.id);
  await expect(testPage.getByText(rejection).first()).toBeVisible();
  const refused = await fetch(`${backend.baseUrl}/api/v1/executors`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({
      name: "Rejected direct binding",
      type: "ssh",
      config: sshBinding(await readSSHRoute(backend.baseUrl, rejected.destination.id)),
    }),
  });
  expect(refused.status).toBe(400);
  expect((await refused.json()).error).toContain("ssh_invalid_route");
  await page.nameInput.fill("Verified setup executor");
  await page.selectConnection(accepted.destination.id);
  await page.testButton.click();
  await expect(page.executorReady).toBeVisible({ timeout: 30_000 });
  await expect(page.saveButton).toBeEnabled();
  const saved = testPage.waitForResponse(
    (response) =>
      response.url().endsWith("/api/v1/executors") && response.request().method() === "POST",
  );
  await page.saveButton.click();
  const response = await saved;
  expect(response.ok()).toBe(true);
  const executor = await response.json();
  // The default profile is created after the executor. Leaving earlier aborts
  // that request, and the page then rolls the executor back.
  await testPage.waitForURL((url) => !url.pathname.endsWith("/new/ssh"));
  await page.gotoExisting(executor.id);
  await testPage.reload();
  await expect(page.connectionPicker).toContainText("Accepted setup connection");
  expect((await apiClient.getExecutor(executor.id)).config?.ssh_connection_id).toBe(
    accepted.destination.id,
  );
  const checked = await readSSHRoute(backend.baseUrl, accepted.destination.id);
  expect(checked.destination.verified_route).toBe(checked.stamp);
  await testPage.screenshot({
    path: test.info().outputPath("real-executor-saved.png"),
    fullPage: true,
    animations: "disabled",
  });
});
