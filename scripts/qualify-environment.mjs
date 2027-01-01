const proxyKeys = ["HTTP_PROXY", "HTTPS_PROXY", "http_proxy", "https_proxy"];

export function proxyHasEmbeddedCredentials(value) {
  const scheme = value.indexOf("://");
  if (scheme <= 0) return false;
  const rest = value.slice(scheme + 3);
  const end = rest.search(/[/?#]/);
  const authority = end === -1 ? rest : rest.slice(0, end);
  return authority.includes("@");
}

// credentialFreeProxyEnvironment forwards transport proxy settings without
// ever passing embedded userinfo to install scripts or agent subprocesses.
export function credentialFreeProxyEnvironment(source = process.env) {
  const env = {};
  for (const key of proxyKeys) {
    const value = source[key];
    if (!value) continue;
    if (proxyHasEmbeddedCredentials(value)) {
      throw new Error(`${key} must not contain embedded credentials`);
    }
    env[key] = value;
  }
  return env;
}
