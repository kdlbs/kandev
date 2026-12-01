import { execFileSync } from "node:child_process";
import { createHash, generateKeyPairSync, randomUUID, sign } from "node:crypto";
import { readFileSync } from "node:fs";
import { type IncomingMessage, type ServerResponse, request } from "node:http";
import { createServer, type Server } from "node:https";
import type { AddressInfo } from "node:net";
import { join } from "node:path";

export const smokeEmail = "official-smoke@example.test";
export const clientID = "release-smoke";
export const clientSecret = "disposable-release-smoke-secret";

export function newTLS(root: string) {
  const certPath = join(root, "ca.pem");
  const keyPath = join(root, "ca.key");
  execFileSync(
    "openssl",
    [
      "req",
      "-x509",
      "-newkey",
      "rsa:2048",
      "-nodes",
      "-days",
      "1",
      "-subj",
      "/CN=localhost",
      "-addext",
      "subjectAltName=DNS:localhost,IP:127.0.0.1",
      "-keyout",
      keyPath,
      "-out",
      certPath,
    ],
    { stdio: "ignore", timeout: 10_000 },
  );
  return { certPath, cert: readFileSync(certPath), key: readFileSync(keyPath) };
}

async function listen(server: Server) {
  await new Promise<void>((ready, reject) => {
    server.once("error", reject);
    server.listen(0, "127.0.0.1", ready);
  });
  return (server.address() as AddressInfo).port;
}

export function closeTLS(server: Server) {
  server.closeAllConnections();
  return new Promise<void>((ready) => server.close(() => ready()));
}

export async function startTLSProxy(tls: ReturnType<typeof newTLS>, backendPort: number) {
  const server = createServer(tls, (req, res) => {
    const upstream = request(
      {
        hostname: "127.0.0.1",
        port: backendPort,
        path: req.url,
        method: req.method,
        headers: { ...req.headers, "X-Forwarded-Proto": "https" },
      },
      (response) => {
        res.writeHead(response.statusCode ?? 502, response.headers);
        response.pipe(res);
      },
    );
    upstream.on("error", () => {
      if (!res.headersSent) res.writeHead(502);
      res.end();
    });
    req.pipe(upstream);
  });
  return { server, origin: `https://127.0.0.1:${await listen(server)}` };
}

function json(response: ServerResponse, value: Record<string, unknown>, status = 200) {
  response.writeHead(status, { "content-type": "application/json", "cache-control": "no-store" });
  response.end(JSON.stringify(value));
}

const base64 = (value: Record<string, unknown>) =>
  Buffer.from(JSON.stringify(value)).toString("base64url");
const clientAuthorization = `Basic ${Buffer.from(`${clientID}:${clientSecret}`).toString("base64")}`;

type Code = { callback: string; challenge: string; nonce: string };
export async function startOIDC(tls: ReturnType<typeof newTLS>, callback: string) {
  const { privateKey, publicKey } = generateKeyPairSync("rsa", { modulusLength: 2048 });
  const kid = "disposable-oidc-key";
  const jwk = { ...publicKey.export({ format: "jwk" }), kid, use: "sig", alg: "RS256" };
  const pending = new Map<string, Code>();
  let exchanges = 0;
  const profile = {
    sub: "disposable-oidc-user",
    email: smokeEmail,
    email_verified: true,
    name: "Release Smoke",
  };

  function authorize(params: URLSearchParams, res: ServerResponse) {
    const state = params.get("state"),
      nonce = params.get("nonce"),
      challenge = params.get("code_challenge");
    if (
      !state ||
      !nonce ||
      !challenge ||
      params.get("code_challenge_method") !== "S256" ||
      params.get("client_id") !== clientID ||
      params.get("redirect_uri") !== callback ||
      params.get("response_type") !== "code"
    ) {
      return json(res, { error: "invalid_request" }, 400);
    }
    const code = randomUUID();
    pending.set(code, { callback, nonce, challenge });
    const redirect = new URL(callback);
    redirect.search = new URLSearchParams({ state, code }).toString();
    res.writeHead(303, { Location: redirect.href });
    res.end();
  }

  async function exchange(req: IncomingMessage, res: ServerResponse) {
    let body = "";
    for await (const chunk of req) {
      body += String(chunk);
      if (body.length > 8192) return json(res, { error: "invalid_request" }, 400);
    }
    const params = new URLSearchParams(body);
    const credentials =
      req.headers.authorization === clientAuthorization ||
      (params.get("client_id") === clientID && params.get("client_secret") === clientSecret);
    const code = params.get("code") ?? "";
    const saved = pending.get(code);
    if (
      !credentials ||
      !saved ||
      params.get("grant_type") !== "authorization_code" ||
      params.get("redirect_uri") !== saved.callback ||
      createHash("sha256")
        .update(params.get("code_verifier") ?? "")
        .digest("base64url") !== saved.challenge
    ) {
      return json(res, { error: "invalid_grant" }, 400);
    }
    pending.delete(code);
    exchanges++;
    const now = Math.floor(Date.now() / 1000);
    const header = base64({ alg: "RS256", kid, typ: "JWT" });
    const payload = base64({
      ...profile,
      iss: issuer,
      aud: clientID,
      nonce: saved.nonce,
      iat: now,
      exp: now + 60,
    });
    const signature = sign("RSA-SHA256", Buffer.from(`${header}.${payload}`), privateKey).toString(
      "base64url",
    );
    json(res, {
      access_token: randomUUID(),
      id_token: `${header}.${payload}.${signature}`,
      token_type: "Bearer",
      expires_in: 60,
    });
  }

  const handler = async (req: IncomingMessage, res: ServerResponse) => {
    const url = new URL(req.url ?? "/", issuer);
    if (url.pathname === "/.well-known/openid-configuration" && req.method === "GET") {
      return json(res, {
        issuer,
        authorization_endpoint: `${issuer}/authorize`,
        token_endpoint: `${issuer}/token`,
        jwks_uri: `${issuer}/keys`,
        id_token_signing_alg_values_supported: ["RS256"],
      });
    }
    if (url.pathname === "/keys" && req.method === "GET") return json(res, { keys: [jwk] });
    if (url.pathname === "/authorize" && req.method === "GET")
      return authorize(url.searchParams, res);
    if (url.pathname === "/token" && req.method === "POST") return exchange(req, res);
    return json(res, { error: "not_found" }, 404);
  };
  const server = createServer(tls, (req, res) => {
    void handler(req, res).catch(() => {
      if (!res.headersSent) json(res, { error: "server_error" }, 500);
    });
  });
  const issuer = `https://localhost:${await listen(server)}`;
  return {
    issuer,
    server,
    get exchanges() {
      return exchanges;
    },
  };
}
