import { test, expect } from "../../fixtures/test-base";
import {
  exerciseFileToolsJourney,
  withFileToolsTask,
  withToolFileTask,
} from "../../helpers/tool-file-opening";

test.describe("Mobile tool file references", () => {
  test.setTimeout(90_000);

  // @covers AC-UI-TOOL-FILE-OPEN-001.2 AC-UI-TOOL-FILE-OPEN-001.4
  test("opens an extensionless read at its requested line", async ({
    testPage,
    apiClient,
    seedData,
    backend,
  }) => {
    await withToolFileTask(
      { testPage, apiClient, seedData, backend },
      "read",
      async (session, title) => {
        const link = session
          .activeChat()
          .locator("button[title]")
          .filter({ hasText: "Dockerfile" });
        await expect(link).toHaveAttribute("title", title);
        await link.tap();
        const viewer = testPage.getByTestId("mobile-file-viewer-panel");
        await expect(viewer).toBeVisible();
        await expect(viewer.getByText("Dockerfile")).toBeVisible();
        await expect(viewer.locator(".cm-content, .monaco-editor .view-lines")).toContainText(
          "read fixture line 300",
        );
        await expect(
          viewer
            .locator(".cm-line, .monaco-editor .view-line")
            .filter({ hasText: "read fixture line 300" }),
        ).toBeInViewport();
      },
    );
  });

  // @covers AC-UI-TOOL-FILE-OPEN-001.1 AC-UI-TOOL-FILE-OPEN-001.4
  test("opens an extensionless expanded search result", async ({
    testPage,
    apiClient,
    seedData,
    backend,
  }) => {
    await withToolFileTask(
      { testPage, apiClient, seedData, backend },
      "search",
      async (session, title) => {
        const chat = session.activeChat();
        await chat.getByText("Found 1 file").tap();
        const link = chat.locator("button[title]").filter({ hasText: "LICENSE" });
        await expect(link).toHaveAttribute("title", title);
        await link.tap();
        const viewer = testPage.getByTestId("mobile-file-viewer-panel");
        await expect(viewer).toBeVisible();
        await expect(viewer.getByText("LICENSE")).toBeVisible();
        await expect(viewer.locator(".cm-content, .monaco-editor .view-lines")).toContainText(
          "search fixture content",
        );
      },
    );
  });
});

test.describe("Mobile file and search tool summaries", () => {
  // @covers AC-AGENTS-ACP-FILE-TOOLS-001.1 AC-AGENTS-ACP-FILE-TOOLS-001.2 AC-AGENTS-ACP-FILE-TOOLS-001.3 AC-AGENTS-ACP-FILE-TOOLS-001.4 AC-AGENTS-ACP-FILE-TOOLS-001.5 AC-AGENTS-ACP-FILE-TOOLS-001.6 AC-AGENTS-ACP-FILE-TOOLS-001.7
  test("streams file and search calls, opens distinct targets and survives reload", async ({
    testPage,
    apiClient,
    seedData,
    backend,
  }) => {
    test.setTimeout(150_000);
    await withFileToolsTask({ testPage, apiClient, seedData, backend }, async (journey) => {
      await exerciseFileToolsJourney(testPage, journey, { prefix: "phone", mobile: true });
    });
  });
});
