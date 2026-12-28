import { test, expect } from "../../fixtures/office-fixture";

export function officePublicationTest() {
  test("Office receives a published composition and retains legacy output on reload", async ({
    testPage,
    apiClient,
    officeSeed,
    prCapture,
  }, testInfo) => {
    const task = await apiClient.createTask(officeSeed.workspaceId, "Office publication", {
      workflow_id: officeSeed.workflowId,
    });
    const { session_id } = await apiClient.seedTaskSession(task.id, {
      state: "WAITING_FOR_INPUT",
      agentProfileId: officeSeed.agentId,
    });
    await testPage.goto("/office/tasks/" + task.id);
    const tab = testPage.getByTestId("agent-tab-" + session_id);
    await tab.click();
    const chat = testPage.getByTestId("agent-tab-embed-" + session_id);
    await expect(chat).toBeVisible();
    for (const legacy of [false, true]) {
      const name = legacy
        ? "kandev/show_rich_output_kandev"
        : "kandev-rich-output/show_rich_output_kandev";
      const title = legacy ? "Existing report" : "Office publication received";
      const input = {
        version: 2,
        catalog_version: 1,
        title,
        spec: {
          root: "report",
          elements: {
            report: {
              type: "Callout",
              props: { kind: "info", title, text: "Review the changes." },
              children: [],
            },
          },
        },
      };
      await apiClient.seedSessionMessage(session_id, {
        type: "tool_call",
        content: legacy ? name : "Rich output",
        authorType: "agent",
        newTurn: true,
        turnStartedAt: new Date().toISOString(),
        metadata: {
          tool_call_id: name,
          tool_name: name,
          status: "complete",
          normalized: {
            kind: "generic",
            generic: {
              name,
              input,
              output: { content: [{ type: "text", text: "Rich output accepted." }] },
            },
          },
        },
      });
      const report = chat.getByTestId("rich-output").filter({ hasText: title });
      await expect(report).toHaveCount(1, { timeout: 15000 });
      await report.scrollIntoViewIfNeeded();
      await expect(report).toBeInViewport();
      const bounds = await report.boundingBox();
      expect(bounds!.width).toBeGreaterThan(240);
      expect(bounds!.x + bounds!.width).toBeLessThanOrEqual(testPage.viewportSize()!.width);
      await expect(testPage.getByTestId("task-properties")).toHaveCount(1);
      await testPage.screenshot({
        path: testInfo.outputPath(legacy ? "legacy.png" : "office-live.png"),
      });
      await prCapture.screenshot(legacy ? "office-legacy" : "office-live", {
        caption: "Office keeps rich output readable inside the embedded chat panel.",
      });
    }
    await testPage.reload();
    await tab.click();
    await expect(chat.getByTestId("rich-output")).toHaveCount(2);
    await prCapture.screenshot("office-reloaded", {
      caption: "Office retains both rich output cards after reload.",
    });
  });
}
