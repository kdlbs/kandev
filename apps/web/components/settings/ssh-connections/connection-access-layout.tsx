import type { ReactNode } from "react";

export function ConnectionAccessLayout({
  children,
  checks,
  reviewing = false,
}: {
  children: ReactNode;
  checks?: ReactNode;
  reviewing?: boolean;
}) {
  return (
    <div className="min-w-0 space-y-3 divide-y divide-border/70">
      <div className="min-w-0 space-y-3">{children}</div>
      {checks && (
        <fieldset disabled={reviewing} className="min-w-0 pt-3">
          {checks}
        </fieldset>
      )}
    </div>
  );
}
