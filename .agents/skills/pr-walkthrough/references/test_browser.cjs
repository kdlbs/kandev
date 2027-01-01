// Run from the repository root: node .agents/skills/pr-walkthrough/references/test_browser.cjs
// Uses the workspace Playwright installation and the standalone HTML renderer.
const assert = require('node:assert/strict');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const { pathToFileURL } = require('node:url');
const { createRequire } = require('node:module');
const { execFileSync } = require('node:child_process');
const workspaceRequire = createRequire(path.resolve(__dirname, '../../../../apps/web/package.json'));
const { chromium } = workspaceRequire('@playwright/test');

async function main() {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'walkthrough-browser-'));
  const browser = await chromium.launch({ headless: true });
  try {
    const data = JSON.parse(fs.readFileSync(path.join(__dirname, 'example.json'), 'utf8'));
    // Synthetic changes exercise every table without implying facts about a real PR.
    const rows = {
      ux: { surface: 'Settings > Models', before: 'Automatic fallback', after: 'Mismatch error' },
      plugins: { name: 'HostUI.selectModel()', change: 'changed', contract: 'Requires a model ID', compatibility: 'Breaking: pass the configured ID' },
      mcp: { name: 'select_model', context: 'Task MCP', change: 'added', contract: 'Selects a configured model', compatibility: 'Compatible addition' },
      database: { migration: '042 / task database', object: 'tasks.model_id', change: 'Adds nullable TEXT column', upgrade: 'Existing rows retain NULL. Rollback removes the column.' },
    };
    for (const [key, row] of Object.entries(rows)) {
      data.impact[key] = { status: 'changed', items: [{ ...row, file: 'src/model.ts' }] };
    }
    data.impact.breaking = { status: 'changed', items: [{
      audience: 'Existing users', before: 'Automatic fallback', after: 'Mismatch error',
      action: 'Select a matching model', file: 'src/model.ts',
    }] };
    data.feature_flags = {
      coverage: 'partial', summary: 'The picker is gated. The mismatch error ships without a flag.',
      flags: [{ key: 'new_picker', change: 'new', default: 'prod: off; dev: off; e2e: off. Restart required.',
        enabled: 'The new picker opens.', disabled: 'The old picker opens. The settings toggle remains visible.', file: 'src/model.ts' }],
      off_ux: { status: 'changed', items: [{ surface: 'Settings > Feature Toggles', before: 'No picker toggle',
        after: 'The picker toggle appears even with the flag off.', file: 'src/model.ts' }] },
    };
    const input = path.join(dir, 'test.json');
    const output = path.join(dir, 'test.html');
    fs.writeFileSync(input, JSON.stringify(data));
    execFileSync('python3', [path.join(__dirname, 'build.py'), input, output]);
    for (const width of [390, 767, 768, 1023, 1024, 1440]) {
      const page = await browser.newPage({ viewport: { width, height: 900 } });
      await page.goto(pathToFileURL(output).href);
      await page.waitForFunction(() => getComputedStyle(document.querySelector('main')).maxWidth !== 'none');
      const compatibility = page.locator('#compatibility-summary');
      const riskSummary = page.locator('#risk-summary');
      const compatibilityBox = await compatibility.boundingBox();
      const riskBox = await riskSummary.boundingBox();
      assert.ok(compatibilityBox && riskBox);
      if (width < 768) {
        assert.ok(riskBox.y >= compatibilityBox.y + compatibilityBox.height);
      } else {
        assert.equal(riskBox.y, compatibilityBox.y);
        assert.ok(riskBox.x >= compatibilityBox.x + compatibilityBox.width);
      }
      const explanation = page.locator('#why');
      assert.equal(await explanation.getByRole('heading', { name: 'How the change works' }).count(), 1);
      const before = await explanation.getByRole('heading', { name: 'Before', exact: true }).boundingBox();
      const after = await explanation.getByRole('heading', { name: 'After', exact: true }).boundingBox();
      if (width < 768) {
        assert.equal(before.x, after.x);
        assert.ok(after.y > before.y);
      } else {
        assert.equal(before.y, after.y);
        assert.ok(after.x > before.x);
      }
      const diagram = explanation.locator('figure svg');
      await diagram.waitFor({ state: 'visible' });
      assert.match(await diagram.locator('title').textContent(), /Webhook retry decision/);
      assert.match(await diagram.textContent(), /Wait, then retry/);
      assert.ok(await diagram.evaluate(svg => svg.parentElement.scrollWidth <= svg.parentElement.clientWidth));
      for (const dark of [true, false]) {
        if (!dark) {
          const previousStroke = await diagram.locator('.flowchart-link').first().evaluate(el => getComputedStyle(el).stroke);
          await page.locator('#theme-toggle').click();
          await page.waitForFunction((stroke) => {
            const edge = document.querySelector('#architecture svg .flowchart-link');
            return edge && getComputedStyle(edge).stroke !== stroke;
          }, previousStroke);
        }
        assert.match(await compatibility.innerText(), /Will this break existing users\?\s+Yes/);
        assert.match(await compatibility.innerText(), /Select a matching model/);
        assert.match(await riskSummary.innerText(), /Overall risk\s+Medium\s+4\/10/);
        assert.equal(await page.locator('#impact table').count(), 5);
        assert.match(await page.locator('#impact').innerText(), /Breaking changes detected/);
        assert.match(await page.locator('#impact-mcp').innerText(), /net \+1/);
        assert.match(await page.locator('#impact-database').innerText(), /Existing rows retain NULL/);
        assert.match(await page.locator('#feature-flags').innerText(), /Some feature behavior ships without flags/);
        assert.match(await page.locator('#feature-flags').innerText(), /prod: off/);
        assert.match(await page.locator('#feature-flags-off-ux').innerText(), /toggle appears even with the flag off/);
        const geometry = await page.locator('#impact').evaluate((el) => ({
          fits: [...el.querySelectorAll('td')].every(cell => cell.getBoundingClientRect().right <= innerWidth),
          rowDisplay: getComputedStyle(el.querySelector('tr')).display,
          label: getComputedStyle(el.querySelector('td'), '::before').content,
          overflow: document.documentElement.scrollWidth > innerWidth,
        }));
        assert.equal(geometry.fits, true);
        assert.equal(geometry.overflow, false);
        assert.equal(geometry.rowDisplay, width < 768 ? 'block' : 'table-row');
        const flagGeometry = await page.locator('#feature-flags').evaluate((el) => ({
          fits: [...el.querySelectorAll('td')].every(cell => cell.getBoundingClientRect().right <= innerWidth),
          rowDisplay: getComputedStyle(el.querySelector('tr')).display,
          label: getComputedStyle(el.querySelector('td'), '::before').content,
        }));
        assert.equal(flagGeometry.fits, true);
        assert.equal(flagGeometry.rowDisplay, width < 768 ? 'block' : 'table-row');
        if (width < 768) {
          assert.match(geometry.label, /Affected users/);
          assert.ok((await page.locator('#impact-ux a').boundingBox()).height >= 44);
          assert.match(flagGeometry.label, /Flag/);
          assert.ok((await page.locator('#feature-flags a').first().boundingBox()).height >= 44);
        }
      }
      const breakingLink = compatibility.getByRole('link', {name:'View breaking changes'});
      const riskLink = riskSummary.getByRole('link', {name:'View risk details'});
      if (width < 768) {
        assert.ok((await breakingLink.boundingBox()).height >= 44);
        assert.ok((await riskLink.boundingBox()).height >= 44);
      }
      await breakingLink.click();
      assert.equal(new URL(page.url()).hash, '#impact-breaking');
      await riskLink.click();
      assert.equal(new URL(page.url()).hash, '#risk');
      // The shipped menu opens below the shell's desktop navigation breakpoint.
      if (width < 1024) await page.locator('#mobile-nav summary').click();
      const explanationLink = page.getByRole('link', { name: 'How it works', exact: true });
      if (width < 1024) assert.ok((await explanationLink.boundingBox()).height >= 44);
      await explanationLink.click();
      assert.equal(new URL(page.url()).hash, '#why');
      assert.equal(await page.locator('#mobile-nav').getAttribute('open'), null);
      const mobileLink = page.locator('#mobile-nav-impact');
      const desktopLink = page.locator('#nav-impact');
      if (await desktopLink.isVisible()) {
        await desktopLink.click();
      } else {
        await page.locator('#mobile-nav summary').click();
        await mobileLink.click();
      }
      assert.equal(new URL(page.url()).hash, '#impact');
      assert.ok(await page.locator('#impact-ux a').getAttribute('href').then(url => url.includes('/files#diff-')));
      if (await page.locator('#nav-feature-flags').isVisible()) {
        await page.locator('#nav-feature-flags').click();
      } else {
        await page.locator('#mobile-nav summary').click();
        await page.locator('#mobile-nav-feature-flags').click();
        assert.equal(await page.locator('#mobile-nav').getAttribute('open'), null);
      }
      assert.equal(new URL(page.url()).hash, '#feature-flags');
      assert.ok(await page.locator('#feature-flags a').first().getAttribute('href').then(url => url.includes('/files#diff-')));
      await page.close();
      console.log(`PASS ${width}px: compatibility, risk, explanation, impact, flags, themes, and navigation`);
    }
    const fallback = await browser.newPage();
    await fallback.route(/\/npm\/mermaid@/, route => route.abort());
    await fallback.goto(pathToFileURL(output).href);
    assert.ok(await fallback.locator('#architecture pre.mermaid-src').isVisible());
    assert.match(await fallback.locator('#architecture figcaption').innerText(), /failure type and attempt limit/);
    await fallback.close();
  } finally {
    await browser.close();
    fs.rmSync(dir, { recursive: true, force: true });
  }
}

main().catch(error => { console.error(error); process.exitCode = 1; });
