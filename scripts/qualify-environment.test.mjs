import assert from "node:assert/strict";
import test from "node:test";

import {
  credentialFreeProxyEnvironment,
  proxyHasEmbeddedCredentials,
} from "./qualify-environment.mjs";

test("proxy detection accepts credential-free URLs", () => {
  assert.equal(proxyHasEmbeddedCredentials("http://proxy.example:8080"), false);
  assert.equal(proxyHasEmbeddedCredentials("https://[::1]:8443"), false);
  assert.equal(proxyHasEmbeddedCredentials("proxy.example:8080"), false);
});

test("proxy detection finds userinfo in the authority only", () => {
  assert.equal(proxyHasEmbeddedCredentials("http://user:pass@proxy.example:8080"), true);
  assert.equal(proxyHasEmbeddedCredentials("http://user@proxy.example:8080"), true);
  assert.equal(proxyHasEmbeddedCredentials("http://proxy.example:8080/path@segment"), false);
});

test("credential-free proxy environment rejects embedded credentials", () => {
  assert.throws(
    () => credentialFreeProxyEnvironment({ HTTPS_PROXY: "http://user:pass@proxy.example:8080" }),
    /HTTPS_PROXY must not contain embedded credentials/,
  );
  assert.throws(
    () => credentialFreeProxyEnvironment({ http_proxy: "http://user@proxy.example:8080" }),
    /http_proxy must not contain embedded credentials/,
  );
});

test("credential-free proxy environment keeps clean proxy settings", () => {
  assert.deepEqual(
    credentialFreeProxyEnvironment({
      HTTP_PROXY: "http://proxy.example:8080",
      https_proxy: "https://secure-proxy.example:8443",
      NO_PROXY: "localhost,127.0.0.1",
    }),
    {
      HTTP_PROXY: "http://proxy.example:8080",
      https_proxy: "https://secure-proxy.example:8443",
    },
  );
});
