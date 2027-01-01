# Plural validation checks

Ran the [work order commands](../task-01-plural-validation.md#verification)
on `0ad0e95235` with the working tree changes, Node 24.24.0 and pnpm 9.15.9.

## Regression tests

Before the fix, 35 tests passed and five failed. The checker accepted
missing Russian forms and copied English in `_few`, and rejected the count
needed for 21. The report listed `fr / task: row_many` and the Russian
`row_few` and `row_many` alongside two actual mistakes.

After the fix all 40 tests passed. Oxlint flagged a 118-line test group.
Moving the Russian CLI cases into a separate group kept all 40 tests green
and cleared the warning. Oxlint and focused TypeScript diagnostics found
no issues in the five changed scripts and tests.

## Catalogs

Both commands passed on the seven shipped translations. The report covered
17,720 English keys in 38 namespaces with no missing or extra keys. The
existing 1,277 unreferenced English entries remain advisory.

As an additional local check, the CLI accepted a separate Russian catalog
with 18,840 entries. Removing `prepareFailureTitleSeveral_many` in a copy
made it exit 1 and name the missing key in `ru / task`. The catalog is
outside this change.
