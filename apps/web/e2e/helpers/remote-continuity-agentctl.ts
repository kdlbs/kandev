import { randomUUID } from "node:crypto";
import { once } from "node:events";
import fs from "node:fs";
import http from "node:http";
import path from "node:path";
import { WebSocketServer } from "ws";
import { LUNA_ATTACHMENT } from "./remote-continuity-restart-fixture";
import type { BackendContext } from "../fixtures/backend";
import type {
  ContinuityRestartFixture,
  ContinuitySessionFixture,
} from "./remote-continuity-restart-fixture";

type Receipt = { sessionId: string; content: string };

function handleAgentRequest(
  session: ContinuitySessionFixture,
  request: http.IncomingMessage,
  response: http.ServerResponse,
  proofReads: string[],
) {
  const identity = {
    session_id: session.id,
    incarnation_id: session.incarnationId,
    harness_generation: session.harnessGeneration,
  };
  const route = request.url?.split("?")[0];
  response.setHeader("Content-Type", "application/json");
  switch (route) {
    case "/api/v1/status":
      return response.end(
        JSON.stringify({ agent_status: "running", delivery_health: { state: "healthy" } }),
      );
    case "/api/v1/agent/session":
      return response.end(
        JSON.stringify({
          ...identity,
          instance_id: session.instanceId,
          native_session_id: session.nativeId,
          agent_status: "running",
        }),
      );
    case "/api/v1/agent/delivery":
      proofReads.push(session.id);
      return response.end(
        JSON.stringify({
          ...identity,
          version: 2,
          durable: true,
          stream_id: session.streamId,
          stream: {
            ...identity,
            stream_id: session.streamId,
            high_water: session.highWater,
            first_retained: 1,
          },
        }),
      );
    case "/api/v1/agent/delivery/stream/ack":
    case "/api/v1/workspace/poll-mode":
    case "/api/v1/mcp/refresh-catalog":
    case "/api/v1/stop":
      return response.end('{"success":true}');
  }
  response.writeHead(404).end();
}

export async function startContinuityProvider(
  backend: BackendContext,
  fixture: ContinuityRestartFixture,
) {
  const root = fs.mkdtempSync(path.join(backend.tmpDir, "continuity-"));
  const receipts: Receipt[] = [];
  const proofReads: string[] = [];
  const servers: http.Server[] = [];
  const sockets: WebSocketServer[] = [];
  const close = async () => {
    for (const ws of sockets) {
      for (const client of ws.clients) client.terminate();
      ws.close();
    }
    await Promise.all(
      servers.map(
        (server) =>
          new Promise<void>((resolve) => {
            server.close(() => resolve());
            server.closeAllConnections();
          }),
      ),
    );
    fs.rmSync(root, { recursive: true, force: true });
  };
  try {
    for (const session of [fixture.opus, fixture.luna]) {
      const token = randomUUID();
      const server = http.createServer(async (request, response) => {
        if (request.headers.authorization !== "Bearer " + token) {
          response.writeHead(401).end();
          return;
        }
        if (request.url === "/api/v1/attachments/materialize") {
          const chunks: Buffer[] = [];
          for await (const chunk of request) chunks.push(chunk);
          const form = await new Response(Buffer.concat(chunks), {
            headers: { "content-type": request.headers["content-type"] ?? "" },
          }).formData();
          const file = form.get("file");
          if (
            form.get("session_id") !== session.nativeId ||
            !file ||
            typeof file === "string" ||
            file.name !== LUNA_ATTACHMENT ||
            (await file.text()) !== "preserved attachment bytes\n"
          ) {
            response.writeHead(400).end();
            return;
          }
          const target = path.join(fixture.workspacePath, LUNA_ATTACHMENT);
          fs.writeFileSync(target, Buffer.from(await file.arrayBuffer()));
          response.end(
            JSON.stringify({ name: LUNA_ATTACHMENT, path: target, size_bytes: file.size }),
          );
          return;
        }
        handleAgentRequest(session, request, response, proofReads);
      });
      servers.push(server);
      const ws = new WebSocketServer({
        server,
        verifyClient: ({ req }: { req: http.IncomingMessage }) =>
          req.headers.authorization === "Bearer " + token,
      });
      sockets.push(ws);
      ws.on("connection", (client) => {
        client.on("message", (data) => {
          const message = JSON.parse(data.toString());
          if (message.type !== "request") return;
          if (message.action === "agent.prompt") {
            receipts.push({ sessionId: session.id, content: message.payload.text });
          }
          client.send(
            JSON.stringify({
              id: message.id,
              type: "response",
              action: message.action,
              payload: { success: true, submission_id: message.payload?.delivery_submission_id },
            }),
          );
        });
      });
      server.listen(0, "127.0.0.1");
      await once(server, "listening");
      const address = server.address();
      if (!address || typeof address === "string") throw new Error("Missing controller address");
      fs.writeFileSync(
        path.join(root, session.id + ".json"),
        JSON.stringify({
          port: address.port,
          token,
          workspace: fixture.workspacePath,
          execution_id: session.executionId,
          task_id: fixture.taskId,
          session_id: session.id,
          environment_id: fixture.environmentId,
          executor_id: fixture.executorId,
          profile_id: session.agentProfileId,
          sprite_name: fixture.spriteName,
          sprite_backend: "sprites_1",
          hold_recovery: session.id === fixture.luna.id,
          instance_id: session.instanceId,
          stream_id: session.streamId,
          incarnation_id: session.incarnationId,
          native_id: session.nativeId,
          harness_generation: session.harnessGeneration,
          high_water: session.highWater,
        }),
        { mode: 0o600 },
      );
    }
    const mark = (name: string) => fs.writeFileSync(path.join(root, name), "");
    return {
      env: { KANDEV_E2E_CONTINUITY_DIR: root },
      proofReads,
      receipts,
      close,
      releaseFirst: () => mark("first-release"),
      holdProof: () => mark("luna-hold"),
      releaseProof: () => mark("luna-release"),
      wakeCount: () => {
        const log = path.join(root, "wake.log");
        return fs.existsSync(log)
          ? fs.readFileSync(log, "utf8").trim().split(/\r?\n/).filter(Boolean).length
          : 0;
      },
    };
  } catch (error) {
    await close();
    throw error;
  }
}
