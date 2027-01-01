import fs from "node:fs";
import path from "node:path";
import { test, expect, type SeedData } from "../../fixtures/test-base";
import type { ApiClient } from "../../helpers/api-client";
import { PrAssetCapture } from "../../helpers/pr-asset-capture";
import { waitForAgentMessage, waitForSessionDone } from "../../helpers/session";
import { SessionPage } from "../../pages/session-page";
import type { Locator, Page } from "@playwright/test";

function messageScript(content: string): string {
  const escaped = content.replaceAll("\\", "\\\\").replaceAll('"', '\\"').replaceAll("\n", "\\n");
  return `e2e:message("${escaped}")`;
}

async function openScriptedTask(
  testPage: Page,
  apiClient: ApiClient,
  seedData: SeedData,
  title: string,
  content: string,
): Promise<SessionPage> {
  const task = await apiClient.createTaskWithAgent(
    seedData.workspaceId,
    title,
    seedData.agentProfileId,
    {
      description: messageScript(content),
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
      repository_ids: [seedData.repositoryId],
    },
  );

  if (!task.session_id) throw new Error("createTaskWithAgent did not return a session_id");
  await waitForAgentMessage(apiClient, task.session_id, content.split("\n", 1)[0]);
  await waitForSessionDone(
    apiClient,
    task.id,
    task.session_id,
    "Waiting for the Markdown math response to finish",
    30_000,
  );

  await testPage.goto(`/t/${task.id}`);
  const session = new SessionPage(testPage);
  await session.waitForLoad();
  return session;
}

async function openMarkdownPreview(
  testPage: Page,
  session: SessionPage,
  fileName: string,
): Promise<void> {
  await session.clickTab("Files");
  await expect(session.files).toBeVisible({ timeout: 5_000 });
  await expect(session.files.getByText(fileName)).toBeVisible({ timeout: 10_000 });
  await session.files.getByText(fileName).click();

  await expect(testPage.locator(`.dv-default-tab:has-text('${fileName}')`)).toBeVisible({
    timeout: 10_000,
  });
  const previewToggle = testPage.getByTestId("markdown-preview-toggle").first();
  await expect(previewToggle).toBeVisible({ timeout: 10_000 });
  await expect(testPage.getByTestId("markdown-preview")).toBeVisible({ timeout: 10_000 });
}

async function assertIntervalAndLinkBoundaries(assistantReply: Locator): Promise<void> {
  const intervals = assistantReply.locator("p").filter({ hasText: "is a scaled interval." });
  await expect(intervals).toHaveCount(2);
  await expect(intervals.nth(0).locator('annotation[encoding="application/x-tex"]')).toHaveText(
    "2[0,1)",
  );
  await expect(intervals.nth(1).locator('annotation[encoding="application/x-tex"]')).toHaveText(
    "2\\left[0,1\\right)",
  );

  const pricingGuideLinks = assistantReply.locator("p").filter({ hasText: "pricing guide" });
  await expect(pricingGuideLinks).toHaveCount(5);
  const escapedDestination = pricingGuideLinks.nth(1);
  await expect(escapedDestination.locator("a")).toHaveAttribute(
    "href",
    "https://example.test/docs/finish)/$item",
  );
  await expect(escapedDestination.locator("a")).toHaveText("pricing guide");
  const decimalDestination = pricingGuideLinks.nth(2);
  await expect(decimalDestination.locator("a")).toHaveAttribute(
    "href",
    "https://example.test/docs/finish)/$item",
  );
  await expect(decimalDestination.locator("a")).toHaveText("pricing guide");
  const angleDestination = pricingGuideLinks.nth(3);
  await expect(angleDestination.locator('a[href="/docs/finish)/$item"]')).toHaveText(
    "pricing guide",
  );
  const quotedTitle = pricingGuideLinks.nth(4).locator('a[href="/docs/rates"]');
  await expect(quotedTitle).toHaveText("pricing guide");
  const codeLabel = assistantReply
    .locator('p:has(a[href="https://example.test/pricing"])')
    .filter({ hasText: "export V=]$HOME" });
  await expect(codeLabel.locator("code")).toHaveText("export V=]$HOME");
  await expect(codeLabel.locator("a")).toHaveText("read export V=]$HOME");
  const decimalCodeLabel = assistantReply.locator(
    'p:has(a[href="https://example.test/decimal-pricing"])',
  );
  await expect(decimalCodeLabel.locator("code")).toHaveText("export V=]$HOME");
  await expect(decimalCodeLabel.locator("a")).toHaveText("read export V=]$HOME");

  const scaledValues = assistantReply.locator("p").filter({ hasText: "is the scaled value." });
  await expect(scaledValues).toHaveCount(3);
  await expect(scaledValues.locator('annotation[encoding="application/x-tex"]')).toHaveText([
    "2 [f](x)",
    "2 [0,1](x)",
    "2 [f](0,1]",
  ]);

  const groupedFormulas = assistantReply.locator("p").filter({ hasText: "Cost: ($100 and $200" });
  await expect(groupedFormulas).toHaveCount(6);
  await expect(groupedFormulas.locator('annotation[encoding="application/x-tex"]')).toHaveText([
    "2 [f](0,1]",
    "2 [f](0,1]",
    "2 [f](0,1]",
    "2 [f](0,1]",
    "2 [f](0,1]",
    "[0,1)",
    "2 [f](0,1]",
    "f(1)",
  ]);
  await expect(groupedFormulas.nth(0)).toContainText(").");
  await expect(groupedFormulas.nth(1)).toContainText(").");
  await expect(groupedFormulas.nth(2)).toContainText(").");
  const spacedClosingParenthesis = groupedFormulas.nth(1);
  await expect(
    spacedClosingParenthesis.locator('annotation[encoding="application/x-tex"]'),
  ).toHaveText("2 [f](0,1]");
  await expect(
    groupedFormulas.nth(4).locator('annotation[encoding="application/x-tex"]'),
  ).toHaveText(["2 [f](0,1]", "[0,1)"]);
  await expect(groupedFormulas.nth(4).locator("a")).toHaveCount(0);
  await expect(
    groupedFormulas.nth(5).locator('annotation[encoding="application/x-tex"]'),
  ).toHaveText(["2 [f](0,1]", "f(1)"]);
  await expect(groupedFormulas.nth(5).locator("a")).toHaveCount(0);

  const directlyAttachedCodeLink = assistantReply
    .locator('p:has(a[href="/pricing"])')
    .filter({ hasText: "export V=]$HOME" });
  await expect(directlyAttachedCodeLink.locator("a")).toHaveText("read export V=]$HOME");
  await expect(directlyAttachedCodeLink.locator("code")).toHaveText("export V=]$HOME");

  const bracketDollarDestination = assistantReply.locator(
    'p:has(a[href="/reports/%5Blatest%5D$"])',
  );
  await expect(bracketDollarDestination).toHaveCount(13);
  await expect(bracketDollarDestination.locator('a[href="/reports/%5Blatest%5D$"]')).toHaveText([
    "pricing",
    "pricing",
    "pricing",
    "pricing",
    "pricing",
    "pricing",
    "pricing",
    "pricing",
    "pricing",
    "pricing",
    "pricing",
    "pricing",
    "pricing",
  ]);
  await expect(bracketDollarDestination.locator(".katex")).toHaveCount(0);
  const proseWithLaterPrices = assistantReply
    .locator("p")
    .filter({ hasText: "Add $400 if needed." });
  await expect(proseWithLaterPrices).toHaveCount(2);
  await expect(proseWithLaterPrices.locator('a[href="/reports/%5Blatest%5D$"]')).toHaveText([
    "pricing",
    "pricing",
  ]);
  await expect(proseWithLaterPrices.locator(".katex")).toHaveCount(0);
  const parenthesizedDestinationParagraphs = assistantReply
    .locator("p")
    .filter({ hasText: "Compare the plans" });
  await expect(parenthesizedDestinationParagraphs).toHaveCount(11);
  await expect(
    parenthesizedDestinationParagraphs.locator('a[href="/reports/%5Blatest%5D$"]'),
  ).toHaveText(Array.from({ length: 11 }, () => "pricing"));
  await expect(parenthesizedDestinationParagraphs.locator(".katex")).toHaveCount(0);
  const nonProseParentheses = assistantReply.locator('p:has(a[href="/reports/(latest"])');
  await expect(nonProseParentheses.locator("code")).toHaveText("(");
  await expect(nonProseParentheses.locator('a[href="/reports/(latest"]')).toHaveText("legacy");
  await expect(nonProseParentheses.locator('a[href="/reports/%5Blatest%5D$"]')).toHaveText(
    "pricing",
  );
  await expect(nonProseParentheses.locator(".katex")).toHaveCount(0);
  const unmatchedCodeLabel = assistantReply
    .locator('p:has(a[href="/docs/$item"])')
    .filter({ hasText: "read `notes" });
  await expect(unmatchedCodeLabel.locator("a")).toHaveText("read `notes");
  await expect(unmatchedCodeLabel.locator("code")).toHaveCount(0);
  await expect(unmatchedCodeLabel.locator(".katex")).toHaveCount(0);

  const hyphenatedLink = assistantReply.locator("p").filter({ hasText: "pricing-guide" });
  await expect(hyphenatedLink.locator('a[href="/docs/finish)/$item"]')).toHaveText("pricing-guide");
  const referenceLink = assistantReply
    .locator('p:has(a[href="/pricing"])')
    .filter({ hasText: "config$version" });
  await expect(referenceLink.locator("a")).toHaveText("config$version");
}

test.describe("Markdown math", () => {
  test.describe.configure({ retries: 1, timeout: 180_000 });

  for (const theme of ["light", "dark"] as const) {
    test(`renders chat formulas, currency, and invalid TeX safely in ${theme} theme`, async ({
      testPage,
      apiClient,
      seedData,
    }, testInfo) => {
      const capture = new PrAssetCapture(testPage, testInfo.file, { captureKey: `chat-${theme}` });
      await testPage.addInitScript((value) => localStorage.setItem("theme", value), theme);
      const session = await openScriptedTask(
        testPage,
        apiClient,
        seedData,
        `Markdown Math Chat ${theme}`,
        [
          "Energy: $E = mc^2$",
          "",
          "$$\\frac{a}{b}$$",
          "",
          "$$",
          "\\frac{a + b}{c + d}",
          "$$",
          "",
          "Cost: $100 and $200",
          "",
          "Cost: $100 and $200. Check $2[x+1]$ for the rate.",
          "",
          "Cost: $100 and $200. The coefficient is about $2[x+1]$.",
          "",
          "Cost: $100 and $200. The ratio tends to $2[x+1]$.",
          "",
          "Cost: $100 and $200, and $2[x+1]$ is the multiplier.",
          "",
          "Cost: $100 and $200, and $2 [x+1]$ is the multiplier.",
          "",
          "Cost: $100 and $200, and $2.5 [x+1]$ is the multiplier.",
          "",
          "Cost: $100 and $200, and $2\\left[x+1\\right]$ is the multiplier.",
          "",
          "Cost: $100 and $200, and $2[0,1)$ is a scaled interval.",
          "",
          "Cost: $100 and $200, and $2\\left[0,1\\right)$ is a scaled interval.",
          "",
          "Cost: $100 and $200, and $2[x+1](y)$ is the multiplier.",
          "",
          "Cost: $100 and $200, and $2 [f](x)$ is the scaled value.",
          "",
          "Cost: $100 and $200, and $2 [0,1](x)$ is the scaled value.",
          "",
          "Cost: $100 and $200, and $2 [f](0,1]$ is the scaled value.",
          "",
          "Cost: ($100 and $200, and $2 [f](0,1]$).",
          "",
          "Cost: ($100 and $200, and $2 [f](0,1]$ ).",
          "",
          "Cost: \\($100 and $200, and $2 [f](0,1]$ ).",
          "",
          "Cost: &#40;$100 and $200, and $2 [f](0,1]$ ).",
          "",
          "Cost: $100 and $200[read `export V=]$HOME`](/pricing).",
          "",
          "Cost: $100 and $200[pricing](/reports/[latest]$).",
          "",
          "Compare the plans ($100 and $200[pricing](/reports/[latest]$)).",
          "",
          "Compare the plans ($100 and $200 [pricing](/reports/[latest]$)).",
          "",
          "Compare the plans ($100 and $200 [pricing](/reports/[latest]$) for details).",
          "",
          "Compare the plans ($100 and $200 [pricing](/reports/[latest]$) ).",
          "",
          "Compare the plans ($100 and $200 [pricing](</reports/[latest]$>) for details).",
          "",
          "Compare the plans ($100 and $200 [pricing](/reports/[latest]$) for details\\).",
          "",
          "Compare the plans ($100 and $200 [pricing](/reports/[latest]$) for R&D).",
          "",
          "Compare the plans ($100 and $200 [pricing](/reports/[latest]$) for R&D ).",
          "",
          "Compare the plans ($100 and $200 [pricing](/reports/[latest]$) for details&#41;.",
          "",
          "Compare the plans ($100 and $200 [pricing](/reports/[latest]$), or $300). Add $400 if needed.",
          "",
          "Compare the plans ($100 and $200 [pricing](/reports/[latest]$), or $ 300). Add $400 if needed.",
          "",
          "",
          "Compare `(` [legacy](</reports/(latest>) with $100 and $200[pricing](/reports/[latest]$).",
          "",
          "Cost: $100 and $200[read `notes](/docs/$item).",
          "",
          "Cost: ($100 and $200, and $2 [f](0,1]$ ). Compare $[0,1)$ for details.",
          "",
          "Cost: ($100 and $200, and $2 [f](0,1]$ ). Compare $f(1)$ for details.",
          "",
          "",
          "Compare $100 to $200 or $2[x+1]$ times the unit cost.",
          "",
          "That leaves **$123.45**, or about **$67/day**, and $2[x+1]$ is the multiplier.",
          "",
          "Cost: $100 and $200. Check $2\\%$ for the rate.",
          "",
          "Estimates: **$15**, **$25**, **$35** ($x^2$ in the model).",
          "",
          "That leaves **$123.45**, or about **$67/day**. Formula: $E = mc^2$.",
          "",
          "Cost: $100 and $200. Read `export V=$HOME` before proceeding.",
          "",
          "Cost: $100 and $200. See [the guide](/docs/$item) before proceeding.",
          "",
          "Cost: $100 and $200 [pricing guide](/docs/$item).",
          "",
          "Cost: $100 and $200 [pricing guide](https://example.test/docs/finish\\)/$item).",
          "",
          "Cost: $100 and $200.50 [pricing guide](https://example.test/docs/finish\\)/$item).",
          "",
          "Cost: $100 and $200 [read `export V=$HOME`](https://example.test/pricing).",
          "",
          "Cost: $100 and $200 [read `export V=]$HOME`](https://example.test/pricing).",
          "",
          "Cost: $100 and $200.50 [read `export V=]$HOME`](https://example.test/decimal-pricing).",
          "",
          "Cost: $100 and $200.50 [pricing-guide](/docs/finish\\)/$item).",
          "",
          "Cost: $100 and $200.50 [pricing guide](</docs/finish)/$item>).",
          "",
          'Cost: $100 and $200.50 [pricing guide](/docs/rates "Rate) version$item").',
          "",
          "Cost: $100 and $200. See <https://example.test/$item>.",
          "",
          "Cost: $100 and $200. Rate ~~$x^2$~~ is measured.",
          "",
          "Cost: $100 and $200. Rate ~$x^2$~ is measured.",
          "",
          "Cost: $100 and $200. Open https://example.test/$item and check $x^2$.",
          "",
          "Price **$20**. Check $2x$\nThis line must still render.",
          "",
          "Before $\\notARealCommand$ after",
          "",
          "Cost: $100 and $200 [config$version][docs].",
          "",
          "[docs]: /pricing",
        ].join("\n"),
      );

      await expect(testPage.locator("html")).toHaveClass(new RegExp(`(^|\\s)${theme}(\\s|$)`));
      const chat = session.activeChat();
      await expect(chat.locator(".katex").first()).toBeVisible();
      await expect(chat.locator(".katex-display")).toHaveCount(2);
      await expect(chat.locator("math").first()).toBeVisible();
      await expect(chat.getByText("Cost: $100 and $200", { exact: true })).toBeVisible();
      const assistantReply = chat
        .locator("[data-agent-message-body][data-message-id]")
        .filter({ hasText: "That leaves" });
      const numericTexAnnotations = assistantReply
        .locator("p")
        .filter({ hasText: "for the rate." })
        .locator('annotation[encoding="application/x-tex"]');
      await expect(numericTexAnnotations).toHaveText(["2[x+1]", "2\\%"]);
      const currencyParagraph = assistantReply
        .locator("p")
        .filter({ hasText: "That leaves" })
        .filter({ hasText: "Formula:" });
      await expect(currencyParagraph).toHaveCount(1);
      await expect(currencyParagraph.locator("strong")).toHaveText(["$123.45", "$67/day"]);
      await expect(currencyParagraph.locator(".katex")).toHaveCount(1);
      await expect(
        currencyParagraph.locator('annotation[encoding="application/x-tex"]'),
      ).toHaveText("E = mc^2");
      await expect(currencyParagraph).toContainText(
        "That leaves $123.45, or about $67/day. Formula:",
      );
      for (const lead of ["The coefficient is about", "The ratio tends to"]) {
        const paragraph = assistantReply.locator("p").filter({ hasText: lead });
        await expect(paragraph.locator('annotation[encoding="application/x-tex"]')).toHaveText(
          "2[x+1]",
        );
      }
      for (const lead of [
        "Compare $100 to $200 or",
        "That leaves $123.45, or about $67/day, and",
      ]) {
        const paragraph = assistantReply.locator("p").filter({ hasText: lead });
        await expect(paragraph.locator('annotation[encoding="application/x-tex"]')).toHaveText(
          "2[x+1]",
        );
      }
      const formattedConnectorParagraph = assistantReply
        .locator("p")
        .filter({ hasText: "That leaves $123.45, or about $67/day, and" });
      await expect(formattedConnectorParagraph.locator("strong")).toHaveText([
        "$123.45",
        "$67/day",
      ]);
      const sizedBracketParagraph = assistantReply
        .locator("p")
        .filter({ hasText: "Cost: $100 and $200, and" })
        .filter({
          hasText: "is the multiplier.",
        })
        .filter({ hasText: "\\left" });
      const connectorMathParagraphs = assistantReply
        .locator("p")
        .filter({ hasText: "Cost: $100 and $200, and" })
        .filter({ hasText: "is the multiplier." });
      await expect(connectorMathParagraphs).toHaveCount(5);
      await expect(
        connectorMathParagraphs.first().locator('annotation[encoding="application/x-tex"]'),
      ).toHaveText("2[x+1]");
      await expect(
        connectorMathParagraphs.nth(1).locator('annotation[encoding="application/x-tex"]'),
      ).toHaveText("2 [x+1]");
      await expect(
        connectorMathParagraphs.nth(2).locator('annotation[encoding="application/x-tex"]'),
      ).toHaveText("2.5 [x+1]");
      await expect(
        connectorMathParagraphs.nth(3).locator('annotation[encoding="application/x-tex"]'),
      ).toHaveText("2\\left[x+1\\right]");
      await expect(
        connectorMathParagraphs.nth(4).locator('annotation[encoding="application/x-tex"]'),
      ).toHaveText("2[x+1](y)");
      await expect(
        sizedBracketParagraph.locator('annotation[encoding="application/x-tex"]'),
      ).toHaveText("2\\left[x+1\\right]");
      await assertIntervalAndLinkBoundaries(assistantReply);
      const commaSeparatedPrices = assistantReply.locator("p").filter({ hasText: "Estimates:" });
      await expect(commaSeparatedPrices.locator("strong")).toHaveText(["$15", "$25", "$35"]);
      await expect(
        commaSeparatedPrices.locator('annotation[encoding="application/x-tex"]'),
      ).toHaveText("x^2");
      const codeParagraph = assistantReply.locator("p").filter({ hasText: "before proceeding." });
      await expect(codeParagraph.locator("code")).toHaveText("export V=$HOME");
      await expect(codeParagraph.locator(".katex")).toHaveCount(0);
      const linkParagraph = assistantReply.locator("p").filter({ hasText: "the guide" });
      await expect(linkParagraph.locator('a[href="/docs/$item"]')).toHaveText("the guide");
      const immediateLinkParagraph = assistantReply
        .locator("p")
        .filter({ hasText: "pricing guide" });
      await expect(immediateLinkParagraph.locator('a[href="/docs/$item"]')).toHaveText(
        "pricing guide",
      );
      const codeLinkParagraphs = assistantReply.locator(
        'p:has(a[href="https://example.test/pricing"])',
      );
      await expect(codeLinkParagraphs).toHaveCount(2);
      await expect(codeLinkParagraphs.nth(0).locator("code")).toHaveText("export V=$HOME");
      await expect(codeLinkParagraphs.nth(0).locator("a")).toHaveText("read export V=$HOME");
      await expect(codeLinkParagraphs.nth(1).locator("code")).toHaveText("export V=]$HOME");
      await expect(codeLinkParagraphs.nth(1).locator("a")).toHaveText("read export V=]$HOME");
      const autoLinkParagraph = assistantReply
        .locator("p")
        .filter({ hasText: "Open https://example.test/$item and check" });
      await expect(autoLinkParagraph.locator('a[href="https://example.test/$item"]')).toHaveText(
        "https://example.test/$item",
      );
      const strikeParagraphs = assistantReply.locator("p:has(del), p:has(s)");
      await expect(strikeParagraphs).toHaveCount(2);
      const strikeParagraph = strikeParagraphs.nth(0);
      await expect(strikeParagraph.locator("del, s")).toContainText("x^2");
      await expect(strikeParagraph.locator("del, s")).toHaveCSS(
        "text-decoration-line",
        "line-through",
      );
      await expect(strikeParagraph.locator(".katex")).toHaveCount(1);
      await expect(strikeParagraph.locator('annotation[encoding="application/x-tex"]')).toHaveText(
        "x^2",
      );
      const singleTildeStrikeParagraph = strikeParagraphs.nth(1);
      await expect(singleTildeStrikeParagraph.locator("del, s")).toContainText("x^2");
      await expect(singleTildeStrikeParagraph.locator(".katex")).toHaveCount(1);
      await expect(
        singleTildeStrikeParagraph.locator('annotation[encoding="application/x-tex"]'),
      ).toHaveText("x^2");
      const bareUrlParagraph = assistantReply
        .locator("p")
        .filter({ hasText: "Open https://example.test/$item" });
      await expect(bareUrlParagraph.locator('a[href="https://example.test/$item"]')).toHaveText(
        "https://example.test/$item",
      );
      await expect(bareUrlParagraph.locator(".katex")).toHaveCount(1);
      await expect(bareUrlParagraph.locator('annotation[encoding="application/x-tex"]')).toHaveText(
        "x^2",
      );
      const softBreakParagraph = assistantReply.locator("p").filter({ hasText: "This line must" });
      await expect(softBreakParagraph.locator("strong")).toHaveText("$20");
      await expect(
        softBreakParagraph.locator('annotation[encoding="application/x-tex"]'),
      ).toHaveText("2x");
      await expect(softBreakParagraph).toContainText("This line must still render.");
      await testInfo.attach(`markdown-currency-${theme}-chat`, {
        body: await currencyParagraph.screenshot(),
        contentType: "image/png",
      });
      await capture.screenshot(`currency-${theme}-chat`, {
        caption: `${theme} theme chat reply with bold currency beside inline math`,
      });
      const invalidFormula = chat.locator(".markdown-body").filter({ hasText: "Before" }).last();
      await expect(invalidFormula).toContainText("Before");
      await expect(invalidFormula).toContainText("after");
      await expect(chat.locator("script")).toHaveCount(0);

      const mathLayout = await chat
        .locator(".katex-display")
        .first()
        .evaluate((element) => {
          const katex = element.querySelector<HTMLElement>(".katex");
          const base = element.querySelector<HTMLElement>(".base");
          return {
            baseDisplay: base ? getComputedStyle(base).display : null,
            basePosition: base ? getComputedStyle(base).position : null,
            baseWhiteSpace: base ? getComputedStyle(base).whiteSpace : null,
            displayOverflow: getComputedStyle(element).overflowX,
            katexFont: katex ? getComputedStyle(katex).fontFamily : null,
          };
        });
      expect(mathLayout).toMatchObject({
        baseDisplay: "inline-block",
        basePosition: "relative",
        baseWhiteSpace: "nowrap",
        displayOverflow: "auto",
      });
      expect(mathLayout.katexFont).toContain("KaTeX_Main");

      const katexFontLoaded = await testPage.evaluate(async () => {
        await document.fonts.ready;
        return Array.from(document.fonts).some(
          (font) => font.family === "KaTeX_Main" && font.status === "loaded",
        );
      });
      expect(katexFontLoaded).toBe(true);
      const composer = await session.composerReady();
      await composer.focus();
      await expect(composer).toBeFocused();
      capture.flush();
    });
  }

  test("renders formulas in a sanitized Markdown file preview", async ({
    testPage,
    apiClient,
    seedData,
    backend,
  }, testInfo) => {
    const capture = new PrAssetCapture(testPage, testInfo.file, { captureKey: "desktop-preview" });
    const fileName = "math-preview.md";
    const repoDir = path.join(backend.tmpDir, "repos", "e2e-repo");
    fs.writeFileSync(
      path.join(repoDir, fileName),
      [
        "# Formula preview",
        "",
        "That leaves **$123.45**, or about **$67/day**. Formula: $E = mc^2$.",
        "",
        "Energy: $E = mc^2$",
        "",
        "$$",
        "\\frac{a}{b}",
        "$$",
        "",
        '[unsafe](javascript:alert("xss"))',
        "",
        "<script>window.markdownMathXss = true</script>",
      ].join("\n"),
    );

    const session = await openScriptedTask(
      testPage,
      apiClient,
      seedData,
      "Markdown Math Preview",
      "Preview formula file",
    );
    await openMarkdownPreview(testPage, session, fileName);

    const preview = testPage.getByTestId("markdown-preview");
    await expect(preview.locator(".katex").first()).toBeVisible();
    await expect(preview.locator(".katex-display")).toBeVisible();
    const currencyParagraph = preview.locator("p").filter({ hasText: "That leaves" });
    await expect(currencyParagraph).toHaveCount(1);
    await expect(currencyParagraph.locator("strong")).toHaveText(["$123.45", "$67/day"]);
    await expect(currencyParagraph.locator(".katex")).toHaveCount(1);
    await testInfo.attach("markdown-currency-desktop-preview", {
      body: await currencyParagraph.screenshot(),
      contentType: "image/png",
    });
    await capture.screenshot("currency-desktop-preview", {
      caption: "Desktop sanitized Markdown preview with bold currency beside inline math",
    });
    await expect(preview.locator('a[href^="javascript:"]')).toHaveCount(0);
    await expect(preview.locator("script")).toHaveCount(0);
    expect(await testPage.evaluate(() => "markdownMathXss" in window)).toBe(false);
    capture.flush();
  });
});
