import { waitForHttp } from "../../helpers/causal-waits";
import { expectOnlyCliInstallBadge, test, expect } from "./dynamic-agent-menu-badge-fixture";

// @covers AC-AGENTS-DYNAMIC-AGENT-ROUTING-001.33
test("keeps the Dynamic agent's install badge out of the phone Settings index", async ({
  testPage,
  prCapture,
}) => {
  const [discovery] = await Promise.all([
    waitForHttp(testPage, "GET", /\/api\/v1\/agents\/discovery$/),
    testPage.goto("/settings"),
  ]);
  expect(discovery.ok()).toBe(true);

  const agents = testPage.getByTestId("settings-index").getByTestId("settings-section-agents");
  await agents.getByRole("button", { name: "Expand Agents", exact: true }).tap();
  await expectOnlyCliInstallBadge(agents);
  await prCapture.screenshot("phone-settings-menu-dynamic-agent", {
    caption: "The phone Settings index shows an install badge for Mock but not for Dynamic",
    locator: agents,
  });
});
