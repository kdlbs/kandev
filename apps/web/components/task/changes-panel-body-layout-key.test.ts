import { expect, it } from "vitest";
import { changesBeforeLayoutKey } from "./changes-panel-body";
import type { ChangesPanelBodyProps } from "./changes-panel-data";
import { panelProps } from "./changes-panel-body-test-helpers";

function key(hasAnything: boolean, membershipReady: boolean) {
  const base = panelProps();
  const props = {
    ...base,
    hasAnything,
    gitStatus: { ...base.gitStatus, membershipReady, showEmpty: membershipReady },
  } as ChangesPanelBodyProps;
  return changesBeforeLayoutKey(props, false);
}

// Each git status update re-reads membership (ready, loading, ready). The key re-runs the
// working tree's layout measurement, so it changes only where membership changes the layout.
it.each([
  { listed: true, changes: false },
  { listed: false, changes: true },
])("membership changes the layout key: $changes, files listed: $listed", ({ listed, changes }) => {
  expect(key(listed, true) !== key(listed, false)).toBe(changes);
});
