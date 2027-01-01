---
id: "01-plural-validation"
specification_version: 1
title: "Validate Russian plural forms"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-I18N-001
acceptance_criteria:
  - AC-PLATFORM-I18N-001.11
system_design:
  - ../../specs/platform/system-design/i18n.md
---

# Validate Russian plural forms

## Scope

Share category recognition between the catalog check and parity report.
Cover required Russian keys, quantity placeholders, tags and copied text.
Keep existing languages, product catalogs, the picker and Go unchanged.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/package.json",
    "apps/pnpm-lock.yaml",
    "apps/web/package.json",
    "apps/web/eslint.i18n.options.mjs",
    "apps/web/scripts/check-i18n-keys.mjs",
    "apps/web/scripts/check-i18n-keys.test.ts",
    "apps/web/scripts/i18n-parity.mjs",
    "apps/web/scripts/i18n-parity.test.ts",
    "apps/web/scripts/lib/i18n-catalogs.mjs",
    "apps/web/scripts/lib/i18n-catalogs.test.ts",
    "apps/web/scripts/lib/looks-like-copy.mjs",
    "apps/web/src/locales/en/task.json",
    "apps/web/vitest.config.ts",
    "docs/i18n.md",
    "docs/public/web-development.md",
    "mise.toml"
  ],
  "scenarios": [
    {
      "id": "catalog",
      "owner": "01-plural-validation",
      "ac": ["AC-PLATFORM-I18N-001.11"],
      "setup": "An English pair and a Russian translation with only one and other.",
      "action": "Check both missing forms, complete the pair, then introduce a wrong category, a copied value or a broken argument or tag.",
      "expected": "The gate identifies the offending keys, preserves count at 21 and accepts complete families and unit labels.",
      "check": "Catalog library and check-i18n-keys CLI fixtures.",
      "surfaces": []
    },
    {
      "id": "report",
      "owner": "01-plural-validation",
      "ac": ["AC-PLATFORM-I18N-001.11"],
      "setup": "French and Russian extra forms plus an unsupported suffix and an unknown base.",
      "action": "Run the report fixture and both commands on the shipped catalogs.",
      "expected": "Only stray keys appear as extras. Findings remain advisory and the shipped catalogs pass.",
      "check": "Parity CLI fixtures and repository commands.",
      "surfaces": []
    }
  ]
}
```

## Verification

In a fresh checkout, install the workspace dependencies first. Run the
focused tests before and after the fix, then check the shipped catalogs.

```sh
pnpm --dir apps install --frozen-lockfile
pnpm --dir apps/web exec vitest run scripts/lib/i18n-catalogs.test.ts scripts/i18n-parity.test.ts scripts/check-i18n-keys.test.ts
pnpm --dir apps/web run i18n:check
pnpm --dir apps/web run i18n:parity
```

## Results

```json
[
  {
    "id": "catalog",
    "attempt": 1,
    "observed": "Missing forms and copied English passed. The count for 21 failed.",
    "verdict": "fail",
    "revision": "0ad0e95235f01d7f3ffc77c15ed03203b6f4f939",
    "digest": "0304af12e8c7ec58faccd40acd39be611e246b0d39fe60790014eee7b2a0f1b7",
    "evidence": [
      "docs/plans/russian-plural-validation/evidence/checks.md"
    ],
    "sha256": {
      "docs/plans/russian-plural-validation/evidence/checks.md": "5152e8e4ee3edea69e11d2bb88b5985d9651c36ae1b5818580d423486dabe467"
    }
  },
  {
    "id": "catalog",
    "attempt": 2,
    "observed": "All 40 tests passed. Oxlint rejected a test group longer than 100 lines.",
    "resolution": "Check each required form against its English reference, including the count on singulars.",
    "verdict": "fail",
    "revision": "0ad0e95235f01d7f3ffc77c15ed03203b6f4f939",
    "digest": "cf641b9655c084bae948d2e68597de810e974b2418d5454f79d46cdd3bdb11e9",
    "evidence": [
      "docs/plans/russian-plural-validation/evidence/checks.md"
    ],
    "sha256": {
      "docs/plans/russian-plural-validation/evidence/checks.md": "5152e8e4ee3edea69e11d2bb88b5985d9651c36ae1b5818580d423486dabe467"
    }
  },
  {
    "id": "catalog",
    "attempt": 3,
    "observed": "All 40 tests and the focused lint passed. The CLI named the deleted Russian key and exited 1.",
    "resolution": "Separate the Russian CLI fixtures into their own test group.",
    "verdict": "pass",
    "revision": "0ad0e95235f01d7f3ffc77c15ed03203b6f4f939",
    "digest": "f4b933dd5f6e554e669e5196b54e8418e41b96e97dfdb6800bd47035836ac0a1",
    "evidence": [
      "docs/plans/russian-plural-validation/evidence/checks.md"
    ],
    "sha256": {
      "docs/plans/russian-plural-validation/evidence/checks.md": "5152e8e4ee3edea69e11d2bb88b5985d9651c36ae1b5818580d423486dabe467"
    }
  },
  {
    "id": "report",
    "attempt": 1,
    "observed": "The report included three legitimate extra forms alongside two stray keys.",
    "verdict": "fail",
    "revision": "0ad0e95235f01d7f3ffc77c15ed03203b6f4f939",
    "digest": "0304af12e8c7ec58faccd40acd39be611e246b0d39fe60790014eee7b2a0f1b7",
    "evidence": [
      "docs/plans/russian-plural-validation/evidence/checks.md"
    ],
    "sha256": {
      "docs/plans/russian-plural-validation/evidence/checks.md": "5152e8e4ee3edea69e11d2bb88b5985d9651c36ae1b5818580d423486dabe467"
    }
  },
  {
    "id": "report",
    "attempt": 2,
    "observed": "Only row_two and old_few remained. Both commands passed on the shipped catalogs.",
    "resolution": "Reuse the catalog checker's category and source lookup.",
    "verdict": "pass",
    "revision": "0ad0e95235f01d7f3ffc77c15ed03203b6f4f939",
    "digest": "f4b933dd5f6e554e669e5196b54e8418e41b96e97dfdb6800bd47035836ac0a1",
    "evidence": [
      "docs/plans/russian-plural-validation/evidence/checks.md"
    ],
    "sha256": {
      "docs/plans/russian-plural-validation/evidence/checks.md": "5152e8e4ee3edea69e11d2bb88b5985d9651c36ae1b5818580d423486dabe467"
    }
  },
  {
    "id": "catalog",
    "attempt": 4,
    "observed": "The CLI rejected the shared task_few entry with exit code 1.",
    "resolution": "Extend the fixture to exercise the same declaration in the shared registry.",
    "verdict": "fail",
    "revision": "7769cd3c621b5dba304b0e35107f252b8f31647c",
    "digest": "3dcc7d9ca9ab9061bb64cd34549c2ee3d0489ac25a737534cc5eb2f705518a80",
    "evidence": [
      "docs/plans/russian-plural-validation/evidence/verbatim.md"
    ],
    "sha256": {
      "docs/plans/russian-plural-validation/evidence/verbatim.md": "7d5ebf02093ebde33926fe379a7c2415b84ec1516d376c2bcc49927d7c43114c"
    }
  },
  {
    "id": "catalog",
    "attempt": 5,
    "observed": "Both declarations passed, became stale after translation and the shared entry became unknown without Russian.",
    "resolution": "Match each verbatim declaration against the required messages for the locales in its scope.",
    "verdict": "pass",
    "revision": "7769cd3c621b5dba304b0e35107f252b8f31647c",
    "digest": "264c5f74c7ca70fe87e932f98ae458292343a9eec1a36d2562b09420bcfb60d7",
    "evidence": [
      "docs/plans/russian-plural-validation/evidence/verbatim.md"
    ],
    "sha256": {
      "docs/plans/russian-plural-validation/evidence/verbatim.md": "7d5ebf02093ebde33926fe379a7c2415b84ec1516d376c2bcc49927d7c43114c"
    }
  },
  {
    "id": "report",
    "attempt": 3,
    "observed": "The report fixtures passed. All seven shipped catalogs had zero missing and zero extra keys.",
    "resolution": "Recheck advisory output after the shared registry fix.",
    "verdict": "pass",
    "revision": "7769cd3c621b5dba304b0e35107f252b8f31647c",
    "digest": "264c5f74c7ca70fe87e932f98ae458292343a9eec1a36d2562b09420bcfb60d7",
    "evidence": [
      "docs/plans/russian-plural-validation/evidence/verbatim.md"
    ],
    "sha256": {
      "docs/plans/russian-plural-validation/evidence/verbatim.md": "7d5ebf02093ebde33926fe379a7c2415b84ec1516d376c2bcc49927d7c43114c"
    }
  }
]
```
