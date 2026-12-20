const prIndex = /^<!-- kandev-prs:v1:([A-Za-z0-9+/=]+) -->$/m;
const prLink = /\(\[#(\d+)\]\(https:\/\/github\.com\/kdlbs\/kandev\/pull\/\1\)\)$/;
const releaseLink =
  / \[Release\]\(https:\/\/github\.com\/kdlbs\/kandev\/releases\/tag\/v\d+\.\d+(?:\.\d+)?\)(?= \(\[#)/;
const credit = / by @([A-Za-z0-9][A-Za-z0-9-]{0,38}(?:\[bot\])?)$/;

function formatEntries(markdown, authors = new Map()) {
  return markdown.replace(/^- .+$/gm, (line) => {
    const author = credit.exec(line)?.[1] ?? authors.get(prLink.exec(line)?.[1]);
    const text = line.replace(releaseLink, "");
    if (!author) return text;
    const label = author.replace("[bot]", "\\[bot\\]");
    const profile = author.endsWith("[bot]") ? `apps/${author.slice(0, -5)}` : author;
    return `${text.replace(credit, "")} by [@${label}](https://github.com/${profile})`;
  });
}

function readAuthors(body) {
  const index = prIndex.exec(body)?.[1];
  const authors = new Map();
  if (!index) return authors;
  for (const row of Buffer.from(index, "base64").toString("utf8").split("\n")) {
    const number = prLink.exec(row.replace(credit, ""))?.[1];
    const author = credit.exec(row)?.[1];
    if (number && author) authors.set(number, author);
  }
  return authors;
}

export function splitChangelogSection(body) {
  const marker = /^<!-- kandev-commits:([A-Za-z0-9+/=]*) -->$/m;
  const encoded = body.trimStart().startsWith("<!-- kandev-stable-notes:v1 -->")
    ? marker.exec(body)
    : null;
  if (!encoded) return { notes: formatEntries(body.trim()) };
  const authors = readAuthors(body);
  const notes = body
    .replace(prIndex, "")
    .replace(marker, "")
    .replace("<!-- kandev-stable-notes:v1 -->", "")
    .trim();
  return {
    notes: formatEntries(notes, authors),
    commits: formatEntries(Buffer.from(encoded[1], "base64").toString("utf8"), authors),
  };
}
