// isValidGitCloneUrl reports whether a value is a credential-free git clone
// URL: https://, ssh://, or scp-style (host:path). It mirrors the backend's
// reposync validation so inline feedback matches the 400 the API returns.
export function isValidGitCloneUrl(value: string): boolean {
  const url = value.trim();
  if (!url || /\s/.test(url)) return false;
  if (url.startsWith("https://")) return validHttpsCloneUrl(url);
  if (url.startsWith("ssh://")) return validSshCloneUrl(url);
  if (url.includes("://")) return false;
  return validScpStyleCloneUrl(url);
}

// authorityOf returns the authority segment of an already scheme-prefixed URL.
function authorityOf(url: string): string {
  const afterScheme = url.slice(url.indexOf("://") + 3);
  return afterScheme.split(/[/?#]/, 1)[0] ?? "";
}

function validHttpsCloneUrl(url: string): boolean {
  let parsed: URL;
  try {
    parsed = new URL(url);
  } catch {
    return false;
  }
  // HTTPS carries no userinfo: the write-only credential fields are the only
  // way to authenticate, and a URL-embedded one would leak into status text.
  return parsed.hostname !== "" && !authorityOf(url).includes("@");
}

function validSshCloneUrl(url: string): boolean {
  let parsed: URL;
  try {
    parsed = new URL(url);
  } catch {
    return false;
  }
  if (parsed.hostname === "" || parsed.pathname === "") return false;
  // A username is fine (ssh://git@host/path); a password is not: the
  // credential belongs in the write-only fields, never in the URL.
  const userinfo = authorityOf(url).split("@")[0] ?? "";
  const colon = userinfo.indexOf(":");
  return !(colon >= 0 && userinfo.slice(colon + 1) !== "");
}

// validScpStyleCloneUrl accepts "git@host:path" and "host:path". Mirrors the
// backend: the host is the part before the first ":" minus a "user@" prefix,
// and must not contain "/".
function validScpStyleCloneUrl(url: string): boolean {
  const colon = url.indexOf(":");
  if (colon < 0) return false;
  const hostPart = url.slice(0, colon);
  const pathPart = url.slice(colon + 1);
  const at = hostPart.indexOf("@");
  const host = at >= 0 ? hostPart.slice(at + 1) : hostPart;
  return host !== "" && !host.includes("/") && pathPart !== "";
}
