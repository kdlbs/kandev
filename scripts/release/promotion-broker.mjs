import { readResponseBytes } from "../../plugin-registry/build-index.mjs";
import { authorizeActionsRelease } from "./actions-release-identity.mjs";
import { publishQualifiedPlugin } from "./plugin-promotion.mjs";
import { pluginQualification } from "./plugin-qualification.mjs";

const repository = "kdlbs/kandev-plugin-oidc";
const maxArchive = 50 * 1024 ** 2;
const rejects = (status, error) => Response.json({ error }, { status });

// The authority process holds the journal and provider adapter. HTTP callers
// can request promotion, but cannot open admission or supply provider facts.
export function promotionBroker({
  journal,
  audience,
  roles,
  repositoryID,
  signingKeys,
  qualification,
  reader,
  writer,
  logError,
}) {
  const qualify = pluginQualification(qualification);
  return async (request) => {
    if (new URL(request.url).pathname !== "/v1/promotion")
      return rejects(404, "not found");
    if (request.method !== "POST") return rejects(405, "method not allowed");
    if (!journal.head().enabled)
      return rejects(503, "release admission closed");
    const token = request.headers
      .get("authorization")
      ?.match(/^Bearer (\S{1,32768})$/)?.[1];
    if (!token) return rejects(401, "protected Actions identity required");
    const type = request.headers.get("content-type");
    if (!type?.startsWith("multipart/form-data;"))
      return rejects(415, "expected multipart promotion request");
    let body, approval, archive;
    try {
      const bytes = await readResponseBytes(request, maxArchive + 128 * 1024);
      const fields = await new Response(bytes, {
        headers: { "content-type": type },
      }).formData();
      const binding = fields.get("binding");
      approval = fields.get("approval");
      archive = fields.get("archive");
      if (
        [...fields.keys()].length !== 3 ||
        typeof binding !== "string" ||
        binding.length > 4096 ||
        !(approval instanceof Blob) ||
        !approval.size ||
        approval.size > 64 * 1024 ||
        !(archive instanceof Blob) ||
        !archive.size ||
        archive.size > maxArchive
      )
        throw new Error("invalid fields");
      body = JSON.parse(binding);
      if (
        body.repository !== repository ||
        !/^v\d+\.\d+\.\d+$/.test(body.destination) ||
        !["tag", "manual"].includes(body.trigger)
      )
        throw new Error("invalid promotion binding");
    } catch {
      return rejects(400, "invalid promotion request");
    }
    let identity;
    try {
      const event = body.trigger === "tag" ? "push" : "workflow_dispatch";
      identity = authorizeActionsRelease({
        token,
        jwks: await signingKeys(),
        audience,
        roles: roles.filter(
          ({ events }) => events.length === 1 && events[0] === event,
        ),
        repositoryID,
        operation: "plugin.promote",
        destination: body.destination,
      });
    } catch {
      return rejects(403, "promotion role not admitted");
    }
    try {
      const approvalJSON = await approval.text();
      const result = await publishQualifiedPlugin({
        journal,
        identity,
        request: { ...body, approval: approvalJSON },
        archive: Buffer.from(await archive.arrayBuffer()),
        qualify,
        reader,
        writer,
      });
      return Response.json(result);
    } catch (reason) {
      logError?.(reason);
      return rejects(
        409,
        "promotion not confirmed; reconcile the protected journal before retrying",
      );
    }
  };
}
