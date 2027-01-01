#!/usr/bin/env node
/**
 * Report translation-catalog parity: how many `en` keys each real locale is
 * missing, and which keys it still carries that `en` no longer defines.
 *
 * Count English keys, including every key in a missing namespace. Ignore
 * additional plural forms that the target locale can use. The mandatory
 * check handles language-specific completeness, structure and copied text.
 *
 * This report exits zero on findings. Unreadable inputs still fail. A
 * present key can still be stale or mistranslated and needs human review.
 *
 * Usage: node scripts/i18n-parity.mjs [localesDir]
 */
import path from "node:path";

import {
  additionalPluralSource,
  discoverRealLocales,
  readLocaleNamespaces,
} from "./lib/i18n-catalogs.mjs";

const DEFAULT_LOCALES_DIR = path.join(import.meta.dirname, "..", "src", "locales");
const LOCALES_DIR = process.argv[2] ?? DEFAULT_LOCALES_DIR;

const SOURCE_LOCALE = "en";

/**
 * Per-namespace counts for one locale.
 *
 * `missing` counts every English key in an absent namespace.
 */
function localeReport(sourceNamespaces, translatedNamespaces, locale) {
  const missingByNamespace = new Map();
  const extraKeys = [];
  const absentNamespaces = [];

  for (const [namespace, sourceMessages] of sourceNamespaces) {
    const translatedMessages = translatedNamespaces.get(namespace);
    if (!translatedMessages) {
      missingByNamespace.set(namespace, sourceMessages.size);
      absentNamespaces.push(namespace);
      continue;
    }
    let missing = 0;
    for (const key of sourceMessages.keys()) if (!translatedMessages.has(key)) missing += 1;
    missingByNamespace.set(namespace, missing);
    for (const key of translatedMessages.keys()) {
      if (
        !sourceMessages.has(key) &&
        additionalPluralSource(sourceMessages, key, locale) === undefined
      ) {
        extraKeys.push(`${namespace}: ${key}`);
      }
    }
  }

  // A namespace the locale has and `en` does not is extra in its entirety.
  const extraNamespaces = [...translatedNamespaces.keys()].filter(
    (ns) => !sourceNamespaces.has(ns),
  );

  return { missingByNamespace, extraKeys, extraNamespaces, absentNamespaces };
}

function pad(value, width, align = "right") {
  const text = String(value);
  return align === "right" ? text.padStart(width) : text.padEnd(width);
}

function renderTable(sourceNamespaces, locales, reports) {
  const namespaces = [...sourceNamespaces.keys()];
  const rowLabel = (ns) => `${ns}.json`;

  const nameWidth = Math.max("namespace".length, ...namespaces.map((ns) => rowLabel(ns).length), 5);
  const columnWidth = (locale, values) =>
    Math.max(locale.length, ...values.map((v) => String(v).length), 4) + 2;

  const sourceTotal = namespaces.reduce((sum, ns) => sum + sourceNamespaces.get(ns).size, 0);
  const sourceValues = [...namespaces.map((ns) => sourceNamespaces.get(ns).size), sourceTotal];
  const sourceWidth = columnWidth(SOURCE_LOCALE, sourceValues);

  const localeTotals = locales.map((locale) =>
    namespaces.reduce((sum, ns) => sum + reports.get(locale).missingByNamespace.get(ns), 0),
  );
  const localeWidths = locales.map((locale, index) =>
    columnWidth(locale, [
      ...namespaces.map((ns) => reports.get(locale).missingByNamespace.get(ns)),
      localeTotals[index],
    ]),
  );

  const lines = [];
  lines.push(
    pad("namespace", nameWidth, "left") +
      pad(SOURCE_LOCALE, sourceWidth) +
      locales.map((locale, i) => pad(locale, localeWidths[i])).join(""),
  );

  const ruleWidth = nameWidth + sourceWidth + localeWidths.reduce((a, b) => a + b, 0);
  const rule = "-".repeat(ruleWidth);
  lines.push(rule);

  for (const ns of namespaces) {
    lines.push(
      pad(rowLabel(ns), nameWidth, "left") +
        pad(sourceNamespaces.get(ns).size, sourceWidth) +
        locales
          .map((locale, i) => pad(reports.get(locale).missingByNamespace.get(ns), localeWidths[i]))
          .join(""),
    );
  }

  lines.push(rule);
  lines.push(
    pad("TOTAL", nameWidth, "left") +
      pad(sourceTotal, sourceWidth) +
      localeTotals.map((total, i) => pad(total, localeWidths[i])).join(""),
  );
  return lines.join("\n");
}

const sourceNamespaces = readLocaleNamespaces(LOCALES_DIR, SOURCE_LOCALE);
const locales = discoverRealLocales(LOCALES_DIR);
const reports = new Map(
  locales.map((locale) => [
    locale,
    localeReport(sourceNamespaces, readLocaleNamespaces(LOCALES_DIR, locale), locale),
  ]),
);

// Say what was measured over, always. A tool that reports "0 missing" without
// naming its denominator is indistinguishable from one that scanned nothing.
const sourceKeyCount = [...sourceNamespaces.values()].reduce((sum, m) => sum + m.size, 0);
console.log(
  `scanned ${sourceNamespaces.size} namespace(s) / ${sourceKeyCount} ${SOURCE_LOCALE} key(s) ` +
    `across ${locales.length} locale(s) from ${LOCALES_DIR}`,
);

if (sourceNamespaces.size === 0) {
  console.log(`\nNo ${SOURCE_LOCALE} catalog found — nothing to compare against.`);
} else if (locales.length === 0) {
  console.log(`\nNo real locales found (${SOURCE_LOCALE} and pseudo are excluded).`);
} else {
  console.log(`\nMISSING KEYS — the ${SOURCE_LOCALE} column is the denominator, not a finding.\n`);
  console.log(renderTable(sourceNamespaces, locales, reports));

  const absent = locales.flatMap((locale) =>
    reports.get(locale).absentNamespaces.map((ns) => `${locale} / ${ns}: namespace file absent`),
  );
  if (absent.length) {
    console.log(`\nABSENT NAMESPACES — counted above as every key they would hold.\n`);
    for (const line of absent) console.log(`  ${line}`);
  }

  const extras = locales.flatMap((locale) => [
    ...reports.get(locale).extraNamespaces.map((ns) => `${locale} / ${ns}: whole namespace`),
    ...reports.get(locale).extraKeys.map((entry) => `${locale} / ${entry}`),
  ]);
  console.log(
    `\nEXTRA KEYS — present in the locale, absent from ${SOURCE_LOCALE}; ` +
      `a rename or deletion nobody propagated.\n`,
  );
  if (extras.length) {
    for (const line of extras) console.log(`  ${line}`);
    console.log(`\n  ${extras.length} extra entr(ies).`);
  } else {
    console.log("  (none)");
  }
}

// Advisory by design — see the header. Never exit non-zero on a finding.
process.exit(0);
