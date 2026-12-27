# Contributing to Kandev

Contributions are welcome! This document covers the basics.

## Community

Join our [Discord](https://discord.gg/gWdCPGcFCD) to ask questions, discuss ideas, or get help with your contribution before opening a PR.

## Important

You must understand the code you submit. You're welcome to use AI tools to help write code, but every PR will be reviewed by a human maintainer and the feature you're contributing should be manually tested. If you can't explain what your code does and why, it's not ready to submit.

## Contribution language

Use English for issues, PRs, documentation, specifications, plans, code
comments, and review discussion. Product localization values can use their
target language. Keep the surrounding explanation in English.

## Before opening a PR

Discuss a large architectural change in an issue before implementation or PR
creation. A large change includes a new subsystem, a public API or protocol
change, a persistence or data-model change, a new execution boundary, an
authentication or permission-model change, or a cross-cutting change across
subsystems.

Describe the problem, proposed direction, affected boundaries, alternatives,
and migration or compatibility risks in the issue. Wait until maintainers have
discussed the direction before opening the PR. Link the issue from the PR. If
an agent is preparing the change, it must stop and report missing discussion
instead of opening the PR.

### Documentation coverage

When implementing a feature or fix, update the relevant requirements, system
design, plan, and work-order files. CI runs a linter to check PR documentation
coverage.

## How to Contribute

1. **Fork and branch.** Create a feature branch from `main`.
2. **Keep PRs small and focused.** Keep one logical change per PR. Split
   unrelated cleanup, refactoring, and feature work. Smaller PRs reduce the
   risk surface, make review easier, and reduce maintainer burden.
3. **Update public docs when behavior changes.** User-facing docs live in `docs/public/**`. If your change affects CLI commands, config keys, install/deploy flows, workflows, executors, APIs, screenshots, or user-facing terminology, update the relevant public docs in the same PR. See the [public docs contribution guide](docs/public/README.md) when editing navigation or adding a page.
4. **Test your changes.** Follow [focused verification](VERIFICATION.md).
   Format changed files, batch affected regressions and verify the integrated
   outcome. PR CI runs backend lint. For local diagnostics use
   `pre-commit run --hook-stage manual go-lint --files <backend-go-paths>`.
   Open complete contributions ready for review unless a draft is needed. UI candidate PRs
   must include a fresh screenshot as an HTTPS Markdown image with descriptive
   alt text under `## Screenshots`; this rule also applies to fork PRs. The
   check verifies presence. Reviewers assess freshness, visibility, relevance,
   and viewport coverage. Ask a maintainer to apply `no-screenshots-allow` only
   for a nonvisual path match or an explained capture limitation. **If your
   change affects UI behavior, add or update Playwright e2e coverage in
   `apps/web/e2e/`.** Run the affected journeys with the managed runner. See [docs/test_e2e_web.md](docs/test_e2e_web.md) for
   patterns and fixtures.

### Requesting full PR verification

When maintainers enable review-first CI for the repository, open and update
events continue to run quick checks. After review is complete for the current
PR head, a maintainer adds the `run-full-ci` label to request the full backend,
frontend, E2E, and applicable SSO suites. Contributors without label
permission should ask a maintainer on the PR. A fork run that GitHub holds for
approval remains held until an authorized maintainer approves it.

The label stays active. Each later commit gets the full suites once its six
quick checks pass, without adding the label again. Remove the label to stop
this, for example while a change still needs review. A completed successful set
for the same head is not started again, and a failed set needs targeted
recovery. Until maintainers enable review-first CI, the existing automatic
checks continue to run.

Movement of `main` alone does not require a branch update, rebase or another CI
run while the PR head, the tested merge SHA and the successful checks for that
SHA are unchanged. GitHub's `BLOCKED` merge state can mean an outstanding check
or review; it is not by itself a conflict.

If GitHub regenerates the test merge SHA, earlier results do not count for the
new SHA, and `Full CI Gate` stays pending and names the check. Let running jobs
for the new SHA finish and retry only a diagnosed failed one. A rerun keeps its
original SHA, so if nothing ran for the new SHA, update the PR branch.


## Bug Reports

Search [existing issues](https://github.com/kdlbs/kandev/issues) first. If your bug isn't already reported, open one with:

- Steps to reproduce
- Expected vs actual behavior
- Environment details (OS, browser, agent type)

## Feature Ideas

Open an issue describing the feature and the problem it solves. Keep it concise.

## Code Quality

New code must pass the existing linters and tests:

```bash
make fmt        # Format Go and web code
make typecheck  # TypeScript type checking
make test       # Backend + web tests
make lint       # Backend + web linters
```

## License

By contributing, you agree that your contributions will be licensed under the [AGPL-3.0](LICENSE) license.
