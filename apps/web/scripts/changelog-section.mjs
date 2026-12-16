export function splitChangelogSection(body) {
  const marker = /^<!-- kandev-commits:([A-Za-z0-9+/=]*) -->$/m;
  const encoded = body.trimStart().startsWith("<!-- kandev-stable-notes:v1 -->")
    ? marker.exec(body)
    : null;
  if (!encoded) return { notes: body.trim() };
  return {
    notes: body
      .replace(/^<!-- kandev-prs:v1:[A-Za-z0-9+/=]+ -->$/m, "")
      .replace(marker, "")
      .replace("<!-- kandev-stable-notes:v1 -->", "")
      .trim(),
    commits: Buffer.from(encoded[1], "base64").toString("utf8"),
  };
}
