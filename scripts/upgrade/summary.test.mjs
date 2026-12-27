import {test} from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import {renderSummary, writeSummary} from './summary.mjs';

const desktop = 'upgrade-desktop';
const mobile = 'upgrade-mobile';
const identity = {
  manifest: {tag: 'v0.97.0', source_commit: 'baseline-sha', archive_sha256: 'verified-digest'},
  candidate: 'candidate-sha',
  engine: 'sqlite',
  project: desktop,
  outcome: 'success',
};
const provenance = 'baseline seed provenance';
const preservation = 'preserves release data and replays startup';
const rollback = 'keeps personal tokens usable across a binary rollback';
const lifecycle = 'executes old and new task lifecycles after upgrade';
const phone = 'phone preserves release history and sends a follow-up after upgrade';
const desktopTitles = [provenance, preservation, rollback, lifecycle];

function report(projectName, resultsByTitle) {
  const specs = Object.entries(resultsByTitle).map(([title, statuses]) => ({
    title,
    tests: [{projectName, results: statuses.map(status => ({status, duration: 1250}))}],
  }));
  return {suites: [{suites: [{specs}]}], errors: []};
}

function assertRow(text, title, status, duration) {
  const row = `| ${title} | ${status} | ${duration} |`;
  assert.ok(text.split('\n').includes(row), row);
}

const mixedResults = {
  [provenance]: ['passed'],
  [preservation]: ['failed'],
  [rollback]: [],
  [lifecycle]: ['skipped'],
};

// @covers AC-PLATFORM-UPGRADE-REGRESSION-003.5
test('summary identifies both revisions and lists all four desktop passes with durations', () => {
  const text = renderSummary({...identity, report: report(desktop, {
    [provenance]: ['passed'],
    [preservation]: ['passed'],
    [rollback]: ['passed'],
    [lifecycle]: ['passed'],
  })});
  for (const value of ['v0.97.0', 'baseline-sha', 'candidate-sha', 'verified-digest', 'sqlite', desktop]) {
    assert.ok(text.includes(value), value);
  }
  assert.match(text, /^4 passed$/m);
  for (const title of desktopTitles) assertRow(text, title, 'passed', '1.25 s');
  assert.match(text, /upgrade-sqlite-upgrade-desktop/);
});

// @covers AC-PLATFORM-UPGRADE-REGRESSION-003.5
test('summary distinguishes failed, skipped, missing and retried tests without claiming acceptance', () => {
  const failed = renderSummary({...identity, outcome: 'failure', report: report(desktop, mixedResults)});
  assert.match(failed, /^1 passed, 1 failed, 1 not run, 1 skipped$/m);
  assert.match(failed, /^Job result: failure$/m);
  assertRow(failed, provenance, 'passed', '1.25 s');
  assertRow(failed, preservation, 'failed', '1.25 s');
  assertRow(failed, rollback, 'not run', '—');
  assertRow(failed, lifecycle, 'skipped', '1.25 s');

  const retried = renderSummary({...identity, outcome: 'failure', report: report(desktop, {
    [provenance]: ['passed'],
    [preservation]: ['passed'],
    [rollback]: ['failed', 'passed'],
    [lifecycle]: ['passed'],
  })});
  assert.match(retried, /^3 passed, 1 retried$/m);
  assertRow(retried, rollback, 'retried', '2.50 s');
  assert.match(retried, /^Job result: failure$/m);

  const missing = renderSummary({...identity, outcome: 'failure'});
  assert.match(missing, /No Playwright report/);
  assert.match(missing, /^4 not run$/m);
  for (const title of desktopTitles) assertRow(missing, title, 'not run', '—');
});

// @covers AC-PLATFORM-UPGRADE-REGRESSION-001.4
test('summary marks rollback as not run when only the other three desktop specs pass', () => {
  const text = renderSummary({...identity, outcome: 'failure', report: report(desktop, {
    [provenance]: ['passed'],
    [preservation]: ['passed'],
    [lifecycle]: ['passed'],
  })});
  assert.match(text, /^3 passed, 1 not run$/m);
  assertRow(text, rollback, 'not run', '—');
});

test('baseline summary includes the planned matrix and escapes unsafe text', () => {
  const text = renderSummary({candidate: 'candidate-sha', outcome: 'failure', notes: ['bad <value>|`\nnext']});
  assert.match(text, /Baseline unavailable/);
  const planned = text.split('\n').filter(line => /^\| (SQLite|PostgreSQL 16) \|/.test(line));
  assert.deepEqual(planned, [
    ...desktopTitles.map(title => `| SQLite | ${desktop} | ${title} |`),
    ...desktopTitles.map(title => `| PostgreSQL 16 | ${desktop} | ${title} |`),
    `| SQLite | ${mobile} | ${phone} |`,
  ]);
  assert.ok(text.includes('&lt;value&gt;'));
  assert.ok(!text.includes('bad <value>'));
});

test('summary reports one passing SQLite mobile scenario', () => {
  const text = renderSummary({...identity, project: mobile, report: report(mobile, {[phone]: ['passed']})});
  assert.match(text, /^1 passed$/m);
  assertRow(text, phone, 'passed', '1.25 s');
});

test('summary entry point appends to the Actions summary even before a report or manifest exists', () => {
  const directory = fs.mkdtempSync(path.join(os.tmpdir(), 'upgrade-summary-'));
  try {
    const output = path.join(directory, 'summary.md');
    const env = {
      GITHUB_STEP_SUMMARY: output,
      GITHUB_SHA: 'candidate-sha',
      UPGRADE_ENGINE: 'sqlite',
      UPGRADE_JOB_OUTCOME: 'failure',
    };
    fs.writeFileSync(output, 'Existing summary\n');
    writeSummary({...env, UPGRADE_PROJECT: mobile}, directory);
    const text = fs.readFileSync(output, 'utf8');
    assert.ok(text.startsWith('Existing summary\n'));
    assert.match(text, /Baseline unavailable/);
    assert.match(text, /^1 not run$/m);
    assertRow(text, phone, 'not run', '—');

    const cache = path.join(directory, '.cache/upgrade/run-one');
    fs.mkdirSync(cache, {recursive: true});
    fs.writeFileSync(path.join(cache, 'playwright.json'), JSON.stringify(report(desktop, mixedResults)));
    fs.writeFileSync(path.join(directory, '.cache/upgrade/manifest.json'), JSON.stringify(identity.manifest));
    writeSummary({
      ...env,
      KANDEV_UPGRADE_MANIFEST: '.cache/upgrade/manifest.json',
      UPGRADE_PROJECT: desktop,
    }, directory);
    const updated = fs.readFileSync(output, 'utf8');
    assert.ok(updated.startsWith(text));
    const appended = updated.slice(text.length);
    assert.match(appended, /v0\.97\.0/);
    assert.match(appended, /^Job result: failure$/m);
    assert.match(appended, /^1 passed, 1 failed, 1 not run, 1 skipped$/m);
    assertRow(appended, rollback, 'not run', '—');
  } finally {
    fs.rmSync(directory, {recursive: true, force: true});
  }
});
