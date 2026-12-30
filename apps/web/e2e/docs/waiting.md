# Waiting in E2E tests

## Waiting: name the cause, don't budget for the effect

The suite's dominant flake shape is an assertion on a rendered consequence with
a hand-picked budget:

```ts
await expect(button).toBeEnabled({ timeout: 30_000 }); // why 30s? nobody knows
```

The element renders fine. It never leaves its pending state inside the budget
because the backend round trip that would flip it was late. Raising the number
buys time, it does not remove the race, and when it does fail it tells you
nothing about what was missing. Three of the four flakes measured in one recent
green CI run were exactly this, with budgets of 5s, 10s and 30s.

A mock turn that must remain active across a restart can use
`e2e:await_file("/absolute/release-marker")` between its started and completed
messages. Put the unique marker under the worker's `backend.tmpDir`, write it
only after the in-flight assertions, and also release it in `finally`. The
wait honors prompt cancellation; the worker's temp-directory cleanup owns the
marker. The survival restart specs demonstrate this controlled completion.

`helpers/causal-waits.ts` has one primitive per transport the app actually uses.
Arm the wait **before** the action, await it after, then assert the UI with its
default timeout:

```ts
import { waitForHttp, watchWs } from "../../helpers/causal-waits";

// HTTP: the branch chip cannot enable until this read returns.
const branchesLoaded = waitForHttp(page, "GET", /^\/api\/v1\/workspaces\/[^/]+\/branches$/);
await createRepositoryButton.click();
await branchesLoaded;
await expect(branchSelector).toBeEnabled(); // no budget: only a render is left

// WS notification (server push).
const ws = watchWs(page); // MUST be called before page.goto()
const processed = ws.waitForEvent("office.run.processed", {
  where: (payload) => payload.task_id === task.id,
});
await apiClient.updateRunStatus(runId, { status: "cancelled" });
await processed;

// WS request/response round trip, correlated by frame id.
const stamped = ws.waitForResponse("task.plan.implementation_started");
await implementButton.tap();
expect((await stamped).payload.implementation_started_session_id).toBe(sessionId);
```

A fourth case, "the backend has reached state X", needs no primitive:
`expect.poll(() => apiClient.getX(id))` already reads the backend directly
instead of through the DOM.

Four things that are easy to get wrong:

- **`watchWs(page)` must be called before the first `page.goto()`.** Playwright
  only reports sockets opened after the listener is attached, so a watcher
  created once the app is running observes nothing and every wait times out.
  It survives `page.reload()`.
- **Arming early is necessary but not sufficient: the page's socket has to be
  subscribed before the frame is published.** The gateway broadcaster
  (`internal/gateway/websocket/task_notifications.go`) is a live fan-out of the
  event bus with **no replay on subscribe**, so a notification published while
  the page is still booting is not delivered late, it is gone. The symptom is a
  correctly-armed wait that never resolves, and it bites whenever the trigger
  precedes the navigation, most often a task seeded with `createTaskWithAgent`
  (the turn starts server-side at creation) whose early-turn frames land before
  the page subscribes. Under load the arm can pass, which makes it a flake
  rather than an honest failure. When the cause fires before the page exists,
  wait on the resulting **state** instead of the frame: `expect.poll` against
  `helpers/api-client.ts`, or a store helper such as
  `waitForActiveSessionForegroundActivity`. This is the one-transport version of
  the bullet below: there, two transports mean no single frame is authoritative;
  here there is only one and you still cannot observe it.
- **Confirm the causal chain, don't infer it from the code.** Attach a throwaway
  `page.on("response")` / `page.on("websocket")` logger and run the spec once.
  Two of the three chains behind this section's example specs were not what a
  careful reading of the components predicted: the branch list comes from the
  _workspace_-scoped route, not the repository-scoped one, and a plan panel that
  already received `task.plan.created` over WS never fetches on mount at all.
- **When two transports can deliver the same fact, there is no single frame to
  wait for.** Wait on the _data_ precondition instead (assert the plan content
  is rendered before asserting the button that depends on it) rather than
  picking one transport and hoping it wins the race.

Use `predicate` when several requests share a route and you need the one
carrying a specific payload. That is strictly better than route matching,
because an unrelated refetch landing first cannot satisfy it:

```ts
const cancelledDelivered = waitForHttp(page, "GET", COMMENTS_PATH, {
  predicate: async (response) =>
    ((await response.json()) as CommentsBody).comments.some((c) => c.runStatus === "cancelled"),
});
```

Converted examples to copy from: `tests/task/create-task-new-local-repository.spec.ts`
(HTTP), `tests/task/mobile-plan-toolbar-implement.spec.ts` (both WS waits), and
`tests/office/comment-run-status.spec.ts` (HTTP with a body predicate).

### `dwell` — the only sanctioned wall-clock wait

Some delays genuinely cannot be replaced by an event. For those, and **only**
for those, use `dwell(page, ms, category, reason)`:

```ts
await dwell(page, 300, "negative-assertion", "asserting the tooltip never opens");
await dwell(page, 300, "library-timer", "Radix open delay publishes no event");
```

Backend fixtures, the API client's retry loops, docker probing and the office
routing helpers have no `Page` in scope at all. They use the **page-less form**,
same name, one greppable token either way:

```ts
await dwell(500, "poll-interval", "backend health poll; no page exists yet");
```

The two forms are told apart by the type of the first argument, since a `Page`
is never a number. **Pass the page whenever one is in scope** — the wait then
delegates to `page.waitForTimeout` and dies with the page instead of hanging
past it. The page-less form is a plain timer with nothing to cancel it.

Raw `page.waitForTimeout()` and hand-rolled promise sleeps are not sanctioned.
They are indistinguishable, at a glance and to a grep, from someone who could
not find the right event and reached for a number instead. `dwell` is greppable
by name, its category is a closed `DwellCategory` union, its reason is mandatory
rather than optional, and the whole population is countable.

> **The category is validated at runtime, not only by the type.**
> `apps/web/tsconfig.json` excludes `e2e`, and Playwright and vitest both strip
> types without checking them, so **nothing in CI typechecks a spec file**. The
> union gives you editor-time safety and self-documentation; the runtime check
> is what actually stops a typo'd category from silently escaping the closed
> set. Keep that in mind more broadly: a type error in `e2e/**` will not fail
> any gate, so lean on tests for anything load-bearing here.

| Category             | What it means                                                                                                                                                                                               |
| -------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `negative-assertion` | The assertion is that something **never** happens. There is no event for a non-event, so the only way to give the regression room to occur is to outlast the window in which it would. Permanent, not debt. |
| `product-timer`      | A `setTimeout` or debounce in our own code that publishes nothing observable. Fixable in principle: make it publish.                                                                                        |
| `library-timer`      | A third-party timer we do not control — a Radix open delay, dnd-kit sensor arming that needs React to commit a pointerdown first.                                                                           |
| `clock-separation`   | Forcing two writes apart so their timestamps or ordering stay distinguishable. Not waiting for a timer at all.                                                                                              |
| `poll-interval`      | Waiting out a polling loop. Usually the best candidate for conversion to `waitForHttp` on the request the poll makes.                                                                                       |
| `browser-chrome`     | Browser-level chrome the page cannot observe: native dialogs, focus transitions, print.                                                                                                                     |
| `unverified`         | Pre-existing spacing that could not be tied to any timer. Debt, flagged honestly rather than dressed up as intent.                                                                                          |

**Choosing between them.** Several can look applicable at once, so categorize by
_what makes the delay unavoidable_, first match wins:

1. Is the assertion that something **never** happens? → `negative-assertion`.
   You always know this from the test itself, and it outranks whatever timer
   happens to sit nearby.
2. Otherwise you are waiting out a timer. Can you **name** it? → the matching
   one of `product-timer`, `library-timer`, `clock-separation`, `poll-interval`,
   `browser-chrome`.
3. Cannot name it? → `unverified`. Do not guess a plausible-looking timer; an
   honest debt marker is worth more than a confident wrong label.

`unverified` is a **debt marker to be driven down, not a resting place** — it is
the one category that should trend toward zero. `negative-assertion` is the
opposite: it is permanent and legitimate, and a PR that "fixes" one by deleting
the wait has removed the regression's room to happen.

The `reason` must say **why no event exists**, not what the code is doing.
"Radix opens after 300ms and publishes nothing" is a reason; "wait for the
tooltip" is not — that is a `waitForHttp` or `watchWs` wait you have not found
yet. Reaching for `dwell` to avoid looking is the misuse this helper exists to
make visible, and an empty reason throws rather than passing silently.

`dwell` takes no options and has no defaults, on purpose. All of its value is in
the name, the closed category set, and the required reason; keep it that way.

### `injectLatency` — slowing a mocked response on purpose

A sleep inside a `page.route()` handler is not a wait. It slows the _system
under test_ so a pending or loading state becomes observable, and shortening or
removing it destroys the scenario:

```ts
await page.route("**/runs?*", async (route) => {
  await injectLatency(800, "make the in-flight spinner observable");
  await route.continue();
});
```

**This is a sibling of `dwell`, not a `dwell` category**, for two reasons:

- `dwell`'s `reason` is contractually an answer to "why can I not wait for an
  event here?". A latency-injection site has no such answer, so folding it in
  would mean weakening that contract for all seven categories to accommodate the
  one case that does not fit.
- Every `dwell` category is a compromise, from "permanent" to "fixable in
  principle". This one is correct by construction and must **never** be
  converted to an event wait.

Keeping them apart also keeps the numbers honest: counting fixture configuration
as sleep debt would inflate the population a ratchet is trying to drive down.

A ratchet banning raw sleeps needs to allow **both** tokens, `dwell(` and
`injectLatency(`. Do not try to exempt route handlers by scope detection
instead — a proximity heuristic misfires, and a wrong exemption silently
unguards real sleeps.

### How this is enforced

**The sanctioned forms are only sanctioned when they are actually imported.**
`dwell` and `injectLatency` must resolve to a binding from
`e2e/helpers/causal-waits`; a call to an unimported (or differently imported)
identifier of that name is reported like a raw sleep. It is not pedantry: the
repo turns `no-undef` off, nothing typechecks `e2e/`, and an import that
silently fails to apply leaves a call site that lints clean and throws
`dwell is not defined` at runtime, inside whichever retry path only executes on
a loaded shard. That has already happened once.

Two checks, scoped differently. They were scoped differently out of necessity —
~153 raw sleeps predated them, and `pnpm lint` is `eslint --max-warnings 0`, so a
repo-wide rule at _any_ severity would have broken every unrelated PR until the
conversion finished. The conversion has finished, so both now cover the tree.

**1. The eslint rule** (`eslint-rules/no-unsanctioned-sleep.mjs`) is an **error**
across all of `e2e/` via `e2eSleepGuardFiles`, so `pnpm lint` fails on a new
sleep. It began as an allowlist of seven directories measured at zero and
**graduated** once `pnpm run lint:e2e-sleeps e2e` reported zero across the tree.

The guard **only ever widens**. **Never narrow it to make a build pass**: a
narrowing means a sleep was added and the guard deleted instead of the sleep.
`scripts/lib/e2e-sleep-wiring.test.ts` asserts coverage through ESLint's own
config resolution rather than by grepping the config text, so it fails on a
narrowing however the globs are rewritten — and it fails if the CI step or the
pre-commit hook disappears, because a gate nobody calls reports a clean tree
forever.

**2. The new-code ratchet** (`scripts/check-new-e2e-sleeps.mjs`) runs in CI and
pre-commit and judges the **change**, not the file:

- a file the change **added** must be clean outright;
- a file the change **modified** is judged only on the lines it touched.

So editing a line next to somebody else's `waitForTimeout` never becomes your
problem, and there is no migration treadmill. Same model as
`golangci-lint --new-from-rev` and the i18n ratchet. Now that the rule covers the
tree this is the second line of defence rather than the only one, and it is still
worth keeping: it catches a sleep added under any path a future `ignores` entry
carves out, and it attributes a finding to the line the change added rather than
to the file it happens to live in.

Two commands:

```bash
pnpm run e2e:waits              # debt report: raw sleeps, dwell by category
pnpm run lint:e2e-sleeps <path> # preview the rule on a path not yet guarded
```

`e2e:waits` reports three numbers that must not be added together. Raw sleeps are
what the conversion drives to zero. **Dwell debt excludes `negative-assertion`,
which is permanent** — a test asserting something never happens has no event to
wait for, and deleting its wait removes the window the regression needs in order
to appear. `injectLatency` is counted apart from both, so deliberate fixture
configuration cannot inflate a number that is supposed to be shrinking. Inside
the debt, `unverified` is the sub-total to attack first.

**What the rule does not flag, and why.** It is an AST rule rather than a grep
because `e2e/` holds ~700 `test.setTimeout(60_000)` calls — Playwright's per-test
timeout setter, unrelated to sleeping. It also leaves alone two shapes that look
almost identical to a sleep:

- a **race guard**, where the timer is one of several resolution paths
  (`socket.onopen = …; setTimeout(() => resolve(false), 3000)`);
- a **cancellable timer**, where the handle is kept for a later `clearTimeout`.
  A sleep never keeps the handle.

The same reasoning leaves `requestAnimationFrame(() => setTimeout(resolve, 0))`
alone: that promise resolves on the **frame**, and the `setTimeout(…, 0)` only
hops out of the rAF callback so a measurement reflects painted geometry. It is
not a duration wait. This falls out of the rule's shape rather than from a
carve-out — a blanket "any `setTimeout(…, 0)` is fine" exemption would have been
a loophole.

## Verifying a converted wait

Replacing a sleep with a causal wait is easy to do wrongly in a way that still
passes. These four checks are ordered by how often they actually catch
something.

### 1. Verify against observed traffic, never a name that looks right

Reading the components and picking the action that sounds correct is the single
most common way a conversion goes wrong. Attach a throwaway logger, run the spec
once, and read what actually arrived:

```ts
page.on("response", (r) => console.log(r.request().method(), new URL(r.url()).pathname));
page.on("websocket", (ws) =>
  ws.on("framereceived", (f) => console.log(String(f.payload).slice(0, 200))),
);
```

Three conversions in this suite were wrong despite careful code-reading: a spec
named after `kanban.update` whose path only ever delivers `task.updated`; a
branch list fetched on the workspace-scoped route rather than the
repository-scoped one the client's shape implies; and a `task.plan.get` that
never fires on first panel open at all. Each looked right in the source.

### 2. Rule out the silent burn

A wait that resolves on timeout instead of throwing converts a hard failure into
a slow pass — the test still goes green, having asserted nothing about timing.
Every armed wait must be awaited, and must reject rather than resolve when it
expires (the primitives in `helpers/causal-waits.ts` do).

Then compare **runtime against the budget**. A spec carrying two 15s waits that
finishes in 6.3s cannot be burning either of them; one that finishes in 30.1s is
burning both. One fixed conversion here went from a 15s burn to 6.8s, and that
delta is what exposed it — not any assertion.

### 3. Run it enough times to mean something

```sh
pnpm run build:e2e                       # specs run against the prebuilt dist
pnpm e2e:raw tests/<area>/<spec>.spec.ts --repeat-each=10
```

Read the **spread**, not the pass count. `1.4s-11.4s` across ten runs with zero
failures is evidence the wait absorbs load; a single green 1.4s run is evidence
of nothing. A component edit is invisible until `build:e2e` re-runs, so a spec
that "passes after the fix" without a rebuild has told you nothing.

### 4. Mutate what you rely on

Break the thing the test depends on, confirm the intended test fails, restore,
confirm the tree is byte-identical. Assert the expected number of tests was
**collected and executed** — a mutant that fails to compile makes the runner
report zero collected, which at a glance is indistinguishable from a clean run.

### Two traps

**Wrong Playwright project.** `mobile-*.spec.ts` exists only under
`mobile-chrome`, `tests/auth/**` under `auth`, `office-routing-*` under
`routing`, and `tests/{docker,ssh,kubernetes}/**` under `containers`. Selecting one under
`chromium` matches nothing, prints `No tests found`, and **exits non-zero** — so
the failure is real. What hides it is the idiom: `playwright test … | tail`
reports `tail`'s exit status, not Playwright's. **Never pipe a gate.** Derive the
expected test count before the run and compare it to Playwright's first line;
checking afterwards is a habit, deriving first is a check.

**Nothing typechecks `e2e/**`.** `apps/web/tsconfig.json`excludes it, there is
no`e2e/tsconfig.json`, and eslint runs no type-aware rules here — a file
containing `const x: number = "string"`passes both`pnpm run typecheck`and`pnpm lint`. Anything load-bearing needs a runtime check or a test. `dwell`
validates its category at runtime for exactly this reason.

### Why this matters

**A sleep is where a test goes to stop asserting.** Converting them has already
found two specs that had quietly stopped testing anything. The clearest was a
test pressing a keybinding that is `UNBOUND_SHORTCUT` by default: the keypress
was a no-op, and the 250ms sleep after it made the test look like it was waiting
for a result it could never receive.
