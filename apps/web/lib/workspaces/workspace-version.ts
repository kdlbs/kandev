import { parseStrictRfc3339Timestamp } from "@/lib/utils/strict-timestamp";

export function isOlderWorkspaceVersion(incoming?: string, current?: string): boolean {
  const next = parseStrictRfc3339Timestamp(incoming);
  const known = parseStrictRfc3339Timestamp(current);
  return next !== null && known !== null && next < known;
}
