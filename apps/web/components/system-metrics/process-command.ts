import type { SessionResourceProcess } from "@/lib/types/session-resources";

const KEPT_SEGMENTS = 2;
/** Absolute and home paths only, so patterns and relative paths stay as typed. */
const ANCHORED_PATH = /^(?:~|[A-Za-z]:)?[\\/]/;
/** Drive, UNC and home-relative backslash paths. Every other path uses "/" only. */
const WINDOWS_PATH = /^(?:[A-Za-z]:|\\\\|~\\)/;
/** A flag or variable name before `=`; any other `=` belongs to the value. */
const ASSIGNMENT = /^(?:--?[\w.-]+|[A-Za-z_]\w*)=/;
const QUOTED = /^(["']?)(.*?)(["']?)$/;
const LEADING_ROOT = /^(?:~|[A-Za-z]:)/;

function splitPath(path: string) {
  return path.split(WINDOWS_PATH.test(path) ? /[\\/]/ : "/");
}

function shortenArgument(argument: string) {
  const prefix = argument.match(ASSIGNMENT)?.[0] ?? "";
  const [, open, value, close] = argument.slice(prefix.length).match(QUOTED) ?? [];
  if (value === undefined || !ANCHORED_PATH.test(value)) return argument;
  // The path style comes from the whole value; the drive or home root is not a directory.
  const windows = WINDOWS_PATH.test(value);
  const root = value.match(LEADING_ROOT)?.[0] ?? "";
  const segments = value
    .slice(root.length)
    .split(windows ? /[\\/]/ : "/")
    .filter(Boolean);
  if (segments.length <= KEPT_SEGMENTS) return argument;
  const separator = windows ? "\\" : "/";
  const tail = segments.slice(-KEPT_SEGMENTS).join(separator);
  return `${prefix}${open}…${separator}${tail}${close}`;
}

function shortenArguments(text: string) {
  return text.split(/\s+/).filter(Boolean).map(shortenArgument).join(" ");
}

function programName(executable: string) {
  const unquoted = executable.replace(/^["']|["']$/g, "");
  if (ASSIGNMENT.test(unquoted)) return shortenArgument(unquoted);
  return splitPath(unquoted).filter(Boolean).pop() ?? unquoted;
}

/**
 * Shows the program first and its shortened arguments after it. A backend
 * that sends `program` has already split argv, so a path with spaces keeps its
 * file name. Older frames fall back to splitting the command text.
 */
export function displayProcessCommand(
  process: Pick<SessionResourceProcess, "name" | "command" | "program" | "arguments">,
) {
  if (process.program) {
    return {
      program: process.program,
      args: shortenArguments(process.arguments ?? ""),
      full: process.command || process.program,
    };
  }
  const command = process.command ?? "";
  const [executable, ...rest] = command.split(/\s+/).filter(Boolean);
  if (!executable) return { program: process.name, args: "", full: process.name };
  return {
    program: programName(executable),
    args: shortenArguments(rest.join(" ")),
    full: command,
  };
}
