import type { ProcessOutputEntry, ProcessState } from "./types";

const maxProcessOutputLength = 2 * 1024 * 1024;

/** Orders RFC 3339 UTC timestamps whose fractions can have different lengths. */
function isAfter(left: string, right: string): boolean {
  const key = (value: string) => {
    const [seconds, fraction = ""] = value.replace("Z", "").split(".");
    return `${seconds}.${fraction.padEnd(9, "0")}`;
  };
  return key(left) > key(right);
}

function appendRetained(processes: ProcessState, processId: string, data: string) {
  const next = (processes.outputsByProcessId[processId] || "") + data;
  let trimmed = Math.max(0, next.length - maxProcessOutputLength);
  if (
    trimmed > 0 &&
    trimmed < next.length &&
    next.charCodeAt(trimmed) >= 0xdc00 &&
    next.charCodeAt(trimmed) <= 0xdfff &&
    next.charCodeAt(trimmed - 1) >= 0xd800 &&
    next.charCodeAt(trimmed - 1) <= 0xdbff
  ) {
    trimmed += 1;
  }
  processes.outputsByProcessId[processId] = trimmed ? next.slice(trimmed) : next;
  processes.outputStartByProcessId[processId] =
    (processes.outputStartByProcessId[processId] || 0) + trimmed;
}

/**
 * Empties the retained output. The start moves past everything a panel can have
 * shown, so a panel sees a gap and resets instead of continuing the old stream.
 */
export function clearOutput(processes: ProcessState, processId: string) {
  const length = processes.outputsByProcessId[processId]?.length ?? 0;
  if (length > 0) {
    processes.outputStartByProcessId[processId] =
      (processes.outputStartByProcessId[processId] || 0) + length + 1;
  }
  processes.outputsByProcessId[processId] = "";
}

/** Appends live output, except output that the loaded snapshot already contains. */
export function appendLiveOutput(
  processes: ProcessState,
  processId: string,
  data: string,
  timestamp?: string,
) {
  const sync = processes.outputSyncByProcessId?.[processId];
  if (timestamp && sync?.through && !isAfter(timestamp, sync.through)) return;
  appendRetained(processes, processId, data);
  if (!sync?.pending || !timestamp) return;
  sync.pending.push({ data, timestamp });
  sync.pendingLength = (sync.pendingLength ?? 0) + data.length;
  while (sync.pendingLength > maxProcessOutputLength && sync.pending.length > 1) {
    sync.pendingLength -= sync.pending.shift()!.data.length;
  }
}

/** Starts to remember live output that a requested snapshot may not contain. */
export function beginOutputLoad(processes: ProcessState, processId: string) {
  processes.outputSyncByProcessId ??= {};
  processes.outputSyncByProcessId[processId] = { pending: [] };
}

/** Replaces the output with the snapshot and the live output that is newer. */
export function finishOutputLoad(
  processes: ProcessState,
  processId: string,
  snapshot: { header: string; chunks: ProcessOutputEntry[] } | null,
) {
  const sync = processes.outputSyncByProcessId?.[processId];
  const pending = sync?.pending ?? [];
  if (!snapshot) {
    if (sync) delete processes.outputSyncByProcessId![processId];
    return;
  }
  const through = snapshot.chunks.reduce(
    (latest, chunk) => (!latest || isAfter(chunk.timestamp, latest) ? chunk.timestamp : latest),
    "",
  );
  const newer = pending.filter((chunk) => !through || isAfter(chunk.timestamp, through));
  clearOutput(processes, processId);
  const text = [...snapshot.chunks, ...newer].map((chunk) => chunk.data).join("");
  appendRetained(processes, processId, snapshot.header + text);
  processes.outputSyncByProcessId ??= {};
  processes.outputSyncByProcessId[processId] = { through };
}
