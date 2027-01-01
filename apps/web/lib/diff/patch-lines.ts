/**
 * Return the hunk headers and hunk lines of a one-file unified diff.
 *
 * A changed line keeps its own text behind the marker, so a removed SQL comment
 * reads `--- seed data` and looks like the `--- a/seed.sql` header. Only the
 * position tells them apart: file headers come before the first hunk.
 * `\ No newline at end of file` describes the line above it and is no line of
 * the file, so it is left out as well.
 */
export function patchLines(diff: string): string[] {
  const hasHunk = /^@@/m.test(diff);
  let inHunk = false;
  return diff.split("\n").filter((line) => {
    if (line.startsWith("@@")) inHunk = true;
    else if (line.startsWith("diff ")) inHunk = false;
    if (line.startsWith("\\")) return false;
    // A snippet without any hunk header has no position to go by.
    return hasHunk ? inHunk : !/^(?:diff |index |--- |\+\+\+ )/.test(line);
  });
}

/** Rebuild the old and new side of the lines that a one-file unified diff shows. */
export function patchSides(diff: string): { original: string; modified: string } {
  const originalLines: string[] = [];
  const modifiedLines: string[] = [];
  for (const line of patchLines(diff)) {
    if (line.startsWith("@@")) continue;
    if (line.startsWith("-")) {
      originalLines.push(line.slice(1));
    } else if (line.startsWith("+")) {
      modifiedLines.push(line.slice(1));
    } else {
      const content = line.startsWith(" ") ? line.slice(1) : line;
      originalLines.push(content);
      modifiedLines.push(content);
    }
  }
  return { original: originalLines.join("\n"), modified: modifiedLines.join("\n") };
}
