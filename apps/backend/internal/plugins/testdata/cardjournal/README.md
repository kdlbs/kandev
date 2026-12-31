# Card journal fixtures

These files were written by each old build's own `CardStore` code, run in a
temporary detached git worktree for that commit. A temporary test in the
worktree drove the old store through a fake draft service with made-up author
`fixture-user`, workspace `ws-fixture`, made-up draft ids and titles, a fixed
clock (`2026-01-02T03:04:05Z`) and epoch `fixture-epoch`. After each scenario
the test copied the old `.cards/<owner>/card.json` and its pinned `.js` module
files, unchanged, into the scenario folder below. The worktrees were removed
afterward. No fixture was edited by hand.

- `895359d0cd1f`: released single-card build.
  - `live-with-undo`: two published cards, second live and first as Previous.
  - `pending-apply`: live with Previous plus a pending apply.
  - `after-undo`: Undo restored the previous card and cleared Undo.
  - `removed-first-card`: Undo removed the first card; only `card.json` remains.
- `fb66612900ee`: approval build.
  - The same four scenarios, plus:
  - `waiting-for-approval`: a tasks card pending consent, no approvals yet.
  - `approved`: a tasks card allowed and published, with its approval recorded.
