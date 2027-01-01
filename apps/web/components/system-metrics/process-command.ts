import type { SessionResourceProcess } from "@/lib/types/session-resources";

const KEPT_SEGMENTS = 2;
/** Absolute and home paths only, so patterns and relative paths stay as typed. */
const ANCHORED_PATH = /^(?:~|[A-Za-z]:)?[\\/]/;
/** A flag or variable name before `=`; any other `=` belongs to the value. */
const ASSIGNMENT = /^(?:--?[\w.-]+|[A-Za-z_]\w*)=/;
const QUOTED = /^(["']?)(.*?)(["']?)$/;
const LEADING_ROOT = /^(?:~|[A-Za-z]:)/;

function shortenArgument(argument: string) {
  const prefix = argument.match(ASSIGNMENT)?.[0] ?? "";
  const [, open, value, close] = argument.slice(prefix.length).match(QUOTED) ?? [];
  if (value === undefined || !ANCHORED_PATH.test(value)) return argument;
  const separator = value.includes("/") ? "/" : "\\";
  const segments = value.replace(LEADING_ROOT, "").split(/[\\/]/).filter(Boolean);
  if (segments.length <= KEPT_SEGMENTS) return argument;
  const tail = segments.slice(-KEPT_SEGMENTS).join(separator);
  return `${prefix}${open}…${separator}${tail}${close}`;
}

function programName(executable: string) {
  const unquoted = executable.replace(/^["']|["']$/g, "");
  if (ASSIGNMENT.test(unquoted)) return shortenArgument(unquoted);
  return unquoted.split(/[\\/]/).filter(Boolean).pop() ?? unquoted;
}

/** Splits a masked command line into the program and its shortened arguments. */
export function displayProcessCommand(process: Pick<SessionResourceProcess, "name" | "command">) {
  const [executable, ...rest] = (process.command ?? "").split(/\s+/).filter(Boolean);
  if (!executable) return { program: process.name, args: "", full: process.name };
  return {
    program: programName(executable),
    args: rest.map(shortenArgument).join(" "),
    full: process.command as string,
  };
}
