import { StatValue } from "./stat-value";
import { formatStatCount } from "./stats-format";

export function LinesChanged({ insertions, deletions }: { insertions: number; deletions: number }) {
  return (
    <span className="inline-flex gap-1.5 whitespace-nowrap tabular-nums">
      <span className="text-emerald-600 dark:text-emerald-400">
        +<StatValue value={formatStatCount(insertions)} />
      </span>
      <span className="text-red-600 dark:text-red-400">
        −<StatValue value={formatStatCount(deletions)} />
      </span>
    </span>
  );
}
