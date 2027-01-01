# Shared verbatim entries

On `7769cd3c6`, extending the Russian CLI fixture to use the shared
registry failed. The checker exited 1 for a declared `task_few` even
though the same declaration in the Russian registry passed.

After matching entries to the source for each locale, both declarations
passed. Translating the value made both stale. Removing Russian made the
shared entry unknown. A separate mixed-locale probe confirmed an optional
French `_many` cannot keep an obsolete Russian exception alive.

The [work order checks](../task-01-plural-validation.md#verification)
passed all 40 tests and both catalog commands. The seven shipped locales
had no missing or extra keys. The separate Russian catalog also passed.
