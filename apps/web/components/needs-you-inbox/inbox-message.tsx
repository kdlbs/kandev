import type { ReactNode } from "react";

/** The single centred line a tab shows when it has nothing to list. */
export function InboxMessage({ testId, children }: { testId: string; children: ReactNode }) {
  return (
    <p className="px-4 py-12 text-center text-sm text-muted-foreground" data-testid={testId}>
      {children}
    </p>
  );
}
