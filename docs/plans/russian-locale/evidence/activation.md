# Russian locale verification

The candidate used the reviewed web catalogs and the registration,
server and test changes in this order. The [PR screenshots](https://github.com/kdlbs/kandev/pull/6606)
show the language selector, task board and live restart dialog with
synthetic data. The managed runner keeps the full captures outside Git.

## Runtime and fallback

- Vitest passed 303 tests in 19 files. The browser title originally
  showed a fixed plural with a parenthesized number. It now shows
  `2 обновления`, `11 обновлений` and `21 обновление`.
- An earlier startup format test changed the active language without
  loading its catalog. Awaiting `preloadLocale("ru")` in the test
  exercises the actual Russian formatter.
- All 33 selected top-level Go tests passed across six packages.
  These included request precedence, unsupported language fallback, a
  missing shell, sidebar validation, plural forms, server progress,
  share output and grouped notifications. Changed Go packages and
  web sources passed focused lint.

## Browser checks

The first desktop run stopped before the tests. A cached plugin
archive predated the source files. After rebuilding it with
`make -C apps/backend e2e-plugin-package`, all four desktop and five
phone cases passed. The desktop used 1440 × 900 in light mode and
mobile Chrome used 390 × 844 CSS pixels in dark mode.

- Keyboard and touch switched to Russian and back. A reload kept the
  cookie and selected language. The board, sidebar and API retained
  one task with its original mixed-language title, ID and workflow step.
- English startup skipped the Russian bundle. A cold Russian load
  matched the shell. Blocking the download left usable English labels
  and the saved Russian choice. Restoring the download recovered Russian.
- Startup progress changed from **21 сообщение** to **22 сообщения**
  and **22 / 25 сообщений**. The phone restart dialog reached 88%
  and its last timing row was reachable without losing live progress.

## Build and documentation

A production build launched with an isolated database and a Russian
browser preference. It listed nine languages, hid the QA locale and
kept Russian after restart. The selector remained reachable at 568 × 320
and returned focus after rotation. English could be restored by keyboard.

The public docs suite passed 63 tests. The published pages, documentation
catalog and specification checks passed. Catalog results are in the
[translation checks](catalogs.md).
