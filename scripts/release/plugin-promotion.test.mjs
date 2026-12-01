import assert from "node:assert/strict";
import { generateKeyPairSync, sign } from "node:crypto";
import { mkdtemp, rm } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import test from "node:test";
import { publishQualifiedPlugin } from "./plugin-promotion.mjs";
import { promotionBroker } from "./promotion-broker.mjs";
import { ReleaseOperationJournal } from "./release-operation-journal.mjs";
import { sha256 } from "./signed-evidence.mjs";

const repository = "kdlbs/kandev-plugin-oidc";
const commit = "a".repeat(40);
const receiptSHA256 = sha256("independent observation");
const archived = Buffer.from("disposable staged OIDC package bytes");
const preflightSHA256 = sha256("maintainer-authorized preflight");
const archiveSHA256 = sha256(archived);
const operations = [
  "plugin.promote",
  "plugin.create-draft",
  "plugin.upload-archive",
  "plugin.finalize-draft",
];

async function fixture(t, event) {
  const root = await mkdtemp(join(tmpdir(), "sso-promotion-journal-"));
  const calls = [];
  const provider = new Map();
  const mode = {
    lost: undefined,
    drift: undefined,
    after: undefined,
    fenced: false,
    finalized: false,
  };
  const file = join(root, "journal.sqlite");
  const observer = async (
    name,
    { binding, handle, intent, identity, requested, writer },
  ) => {
    let evidence;
    switch (name) {
      case "post-lock":
        evidence = {
          preflightSHA256,
          legacyDenied: true,
          drained: true,
          exclusiveGrant: true,
          policyReadSeparate: true,
        };
        break;
      case "writer-admission":
        evidence = {
          identity,
          operations: requested,
          exclusiveGrant: true,
          credentialEpoch: sha256(identity.requestID),
        };
        break;
      case "pre-send":
        evidence = { binding, providerAuthorityCurrent: true, exclusive: true };
        break;
      case "acknowledgement":
        evidence = {
          binding: provider.get(intent.binding.operation)?.binding,
          handle: provider.get(intent.binding.operation)?.handle,
        };
        break;
      case "terminal":
        evidence = {
          ...provider.get(intent.binding.operation),
          status: "success",
          authorized: true,
          independentCorrelation: true,
          credentialFenced: mode.fenced,
        };
        break;
      case "credential-fence":
        evidence = {
          jobConcluded: true,
          credentialFenced: mode.fenced,
          credentialEpoch: writer.credentialEpoch,
        };
        break;
      default:
        throw new Error(`unexpected observer action ${name}: ${handle}`);
    }
    return { receiptSHA256, ...evidence };
  };
  let journal = new ReleaseOperationJournal(file, observer);
  t.after(async () => {
    journal.close();
    await rm(root, { recursive: true, force: true });
  });
  const archiveName = "kandev-linux-x64.tar.gz";
  const hosts = {},
    releases = {};
  for (const [slot, version, id] of [
    ["v2", "1.2.0", 10],
    ["pre-v2", "1.1.0", 20],
  ]) {
    const tag = `v${version}`;
    const archive = {
      name: archiveName,
      id,
      size: 31,
      sha256: sha256(`${tag} archive`),
    };
    const checksum = {
      name: `${archiveName}.sha256`,
      id: id + 1,
      size: 91,
      sha256: sha256(`${tag} checksum`),
    };
    hosts[slot] = {
      tag,
      stamp: tag,
      commit,
      releaseID: id,
      archive,
      checksum,
      executableSHA256: sha256(`${tag} binary`),
    };
    releases[tag] = {
      id,
      tag_name: tag,
      draft: false,
      prerelease: false,
      published_at: "2026-11-28T15:00:00Z",
      assets: [archive, checksum].map(({ sha256: digest, ...asset }) => ({
        ...asset,
        digest: `sha256:${digest}`,
        browser_download_url: `https://github.com/kdlbs/kandev/releases/download/${tag}/${asset.name}`,
      })),
    };
  }
  const request = {
    destination: "v0.1.0",
    tagCommit: commit,
    artifactID: "42",
  };
  const qualification = {
    repository,
    minimum: "1.2.0",
    predecessor: "1.1.0",
    version: "0.1.0",
    tag: request.destination,
    tagCommit: commit,
    sourceCommit: commit,
    archiveSHA256,
    artifactID: "42",
    floorSHA256: sha256("floor"),
    hostManifestSHA256: sha256("manifest"),
    v2Smoke: { provenanceSHA256: sha256("verified v2 receipt") },
    preV2Smoke: { provenanceSHA256: sha256("verified pre-v2 receipt") },
    authentikSmoke: { receiptSHA256: sha256("verified Authentik receipt") },
  };
  const manifests = {
    hosts: {
      repository: "kdlbs/kandev",
      floor: qualification.minimum,
      predecessor: qualification.predecessor,
      plannedFloorSHA256: qualification.floorSHA256,
      hosts,
    },
    hostManifestSHA256: qualification.hostManifestSHA256,
    stagedFloor: {
      minimum: qualification.minimum,
      sha256: qualification.floorSHA256,
    },
    package: {
      version: qualification.version,
      minimum: qualification.minimum,
      repository,
      sha256: qualification.archiveSHA256,
    },
    smoke: {
      v2: {
        sha256: qualification.v2Smoke.provenanceSHA256,
        archiveSHA256,
        outcome: "signed-in",
        stamp: hosts.v2.stamp,
        launcherSHA256: hosts.v2.executableSHA256,
        hostManifestSHA256: qualification.hostManifestSHA256,
      },
      "pre-v2": {
        sha256: qualification.preV2Smoke.provenanceSHA256,
        archiveSHA256,
        outcome: "version-rejected",
        stamp: hosts["pre-v2"].stamp,
        launcherSHA256: hosts["pre-v2"].executableSHA256,
        hostManifestSHA256: qualification.hostManifestSHA256,
      },
      authentik: {
        sha256: qualification.authentikSmoke.receiptSHA256,
        archiveSHA256,
        outcome: "signed-in",
      },
    },
  };
  const identity = {
    repositoryID: "21",
    runID: "7",
    runAttempt: "1",
    requestID: event,
    operation: "plugin.promote",
    destination: request.destination,
  };
  const draftID = "100",
    assetID = "200";
  const reader = {
    policy: () => ({
      immutableReleases: mode.drift !== "policy",
      tagUpdateDenied: true,
      tagDeletionDenied: true,
      publisherCannotCreateTag: true,
      publisherCannotOverridePolicy: true,
      exclusiveHeld: true,
      policyHeld: true,
      policyReadSeparate: true,
    }),
    tag: (tag) => ({
      tag,
      commit: mode.drift === "tag" ? null : commit,
      signatureVerified: true,
    }),
    hostTag: () => ({ commit, signatureVerified: true }),
    hostRelease: (tag) => {
      const release = structuredClone(releases[tag]);
      if (mode.drift === "withdraw") return null;
      if (mode.drift === "prerelease") release.prerelease = true;
      if (mode.drift === "asset") release.assets[0].id += 100;
      return release;
    },
    draft: () => ({
      id: draftID,
      tag: request.destination,
      commit,
      draft: true,
      asset: {
        id: mode.drift === "draft" ? "399" : assetID,
        sha256: archiveSHA256,
      },
    }),
    immutableRelease: () => ({
      immutable: mode.finalized,
      repository,
      tag: request.destination,
      tagCommit: commit,
      archiveSHA256,
      draftID,
      assetID,
    }),
  };
  async function send(binding, hold, handle) {
    assert.equal(journal.head().writer.credentialEpoch, hold);
    provider.set(binding.operation, { binding, handle });
    calls.push(binding.operation);
    await mode.after?.(binding.operation);
    if (mode.lost === binding.operation)
      throw new Error("entire provider response discarded");
    return handle;
  }
  const writer = {
    createDraft: (binding, hold) => send(binding, hold, draftID),
    uploadArchive: (binding, hold, bytes) => {
      assert.deepEqual(bytes, archived);
      return send(binding, hold, assetID);
    },
    async finalizeDraft(binding, hold) {
      mode.finalized = true;
      return send(binding, hold, draftID);
    },
  };
  return {
    calls,
    mode,
    provider,
    identity,
    request,
    manifests,
    qualification,
    reader,
    writer,
    get journal() {
      return journal;
    },
    reopen() {
      journal.close();
      journal = new ReleaseOperationJournal(file, observer);
    },
    publish: (override = {}) =>
      publishQualifiedPlugin({
        journal,
        identity,
        request,
        archive: archived,
        qualify: () => ({ qualification, manifests }),
        reader,
        writer,
        ...override,
      }),
  };
}

for (const trigger of ["tag", "manual"]) {
  test(`${trigger} publishes unchanged qualified bytes and fences competing host and recovery mutations`, async (t) => {
    const f = await fixture(t, trigger);
    await assert.rejects(f.publish(), /admission is closed/);
    await f.journal.enable(0, preflightSHA256);
    f.mode.after = async (operation) => {
      if (operation !== "plugin.finalize-draft") return;
      for (const competing of [
        "host.withdraw",
        "host.replace-asset",
        "host.reclassify",
        "recovery.promote",
      ]) {
        await assert.rejects(
          f.journal.admit(
            f.journal.head().version,
            { ...f.identity, operation: competing },
            [competing],
          ),
          /still holds/,
        );
      }
    };
    const result = await f.publish();
    assert.equal(result.immutable, true);
    assert.deepEqual(f.calls, operations.slice(1));
    const next = f.journal.head().version;
    await assert.rejects(f.journal.fence(next), /still has provider authority/);
    f.mode.fenced = true;
    await f.journal.fence(next);
    await assert.rejects(
      f.journal.admit(next + 1, f.identity, operations),
      /already been used/,
    );
  });

  test(`${trigger} refuses changed live host bytes, release class, tag protection or inexact draft`, async (t) => {
    for (const drift of [
      "asset",
      "withdraw",
      "prerelease",
      "tag",
      "policy",
      "draft",
    ]) {
      for (const beforeUpload of [true, false]) {
        if (beforeUpload && drift === "draft") continue;
        const f = await fixture(t, trigger);
        await f.journal.enable(0, preflightSHA256);
        const after = beforeUpload
          ? "plugin.create-draft"
          : "plugin.upload-archive";
        f.mode.after = async (operation) => {
          if (operation === after) f.mode.drift = drift;
        };
        await assert.rejects(f.publish(), /changed|absent|differs|unavailable/);
        assert.equal(f.mode.finalized, false);
        assert.equal(f.calls.includes("plugin.upload-archive"), !beforeUpload);
      }
    }
  });
}

test("total response loss keeps the writer across restart and requires independent exact correlation plus fencing", async (t) => {
  for (const operation of operations.slice(1)) {
    const f = await fixture(t, "tag");
    await f.journal.enable(0, preflightSHA256);
    f.mode.lost = operation;
    await assert.rejects(f.publish(), /entire provider response discarded/);
    f.reopen();
    const { version, operation: intent } = f.journal.head();
    assert.equal(intent.handle, null);
    await assert.rejects(
      f.journal.admit(
        version,
        { ...f.identity, requestID: "manual" },
        operations,
      ),
      /still holds/,
    );
    await assert.rejects(
      f.journal.resolve(version, "recovery-role"),
      /requires independent correlation/,
    );
    f.mode.fenced = true;
    const original = f.provider.get(operation);
    f.provider.set(operation, {
      ...original,
      binding: {
        ...original.binding,
        artifactID: "same-digest-different-artifact",
      },
    });
    await assert.rejects(
      f.journal.resolve(version, "recovery-role"),
      /remains ambiguous/,
    );
    f.provider.set(operation, original);
    const healed = await f.journal.resolve(version, "recovery-role");
    assert.equal(healed.receipts.at(-1).handle, original.handle);
    await assert.rejects(
      f.journal.reserve(
        healed.version,
        healed.writer.credentialEpoch,
        intent.binding,
      ),
      /admitted scope/,
    );
    await f.journal.fence(healed.version);
    assert.equal(f.journal.head().writer, null);
  }
});

for (const trigger of ["tag", "manual"]) {
  test(`HTTP ${trigger} validates the reusable role and signed qualification before any provider mutation`, async (t) => {
    const f = await fixture(t, trigger);
    const { privateKey, publicKey } = generateKeyPairSync("rsa", {
      modulusLength: 2048,
    });
    const team = generateKeyPairSync("ed25519");
    const smoke = generateKeyPairSync("ed25519");
    const event = trigger === "tag" ? "push" : "workflow_dispatch";
    const ref =
      trigger === "tag"
        ? `refs/tags/${f.request.destination}`
        : "refs/heads/main";
    const audience = "disposable-authority";
    const role = {
      name: "oidc-publisher",
      callerRepositoryID: "21",
      repositoryID: "21",
      callerRef: `${repository}/.github/workflows/release.yml@${ref}`,
      callerSHA: "b".repeat(40),
      roleRef: `fixture/control/.github/workflows/release.yml@${"c".repeat(40)}`,
      roleSHA: "c".repeat(40),
      target: trigger === "tag" ? "stable-tag" : "branch",
      protectedRef: ref,
      events: [event],
      operations: ["plugin.promote"],
    };
    const now = Math.floor(Date.now() / 1000);
    const claims = {
      iss: "https://token.actions.githubusercontent.com",
      aud: audience,
      iat: now - 60,
      nbf: now - 60,
      exp: now + 240,
      jti: "promotion-http-test",
      repository_id: "21",
      actor_id: "100",
      event_name: event,
      ref,
      run_id: "7",
      run_attempt: "2",
      workflow_ref: role.callerRef,
      workflow_sha: role.callerSHA,
      job_workflow_ref: role.roleRef,
      job_workflow_sha: role.roleSHA,
    };
    function token(fields) {
      const input = `${Buffer.from(JSON.stringify({ alg: "RS256", kid: "local-rsa" })).toString("base64url")}.${Buffer.from(JSON.stringify({ ...claims, ...fields })).toString("base64url")}`;
      return `${input}.${sign("RSA-SHA256", Buffer.from(input), privateKey).toString("base64url")}`;
    }
    function evidence(kind, fields, signer) {
      const payload = Buffer.from(
        JSON.stringify({ ...fields, kind, schema: 1 }),
      );
      return {
        digest: sha256(payload),
        document: JSON.stringify({
          payload: payload.toString("base64"),
          signature: sign(null, payload, signer).toString("base64"),
        }),
      };
    }
    const { qualification: record, manifests } = f;
    const floorBytes = Buffer.from(
      JSON.stringify({
        schema: 1,
        id: "disposable",
        firstStableVersion: record.minimum,
      }),
    );
    record.floorSHA256 = sha256(floorBytes);
    manifests.hosts.plannedFloorSHA256 = record.floorSHA256;
    const hostEnvelope = evidence(
      "sso-smoke-hosts",
      manifests.hosts,
      team.privateKey,
    );
    record.hostManifestSHA256 = hostEnvelope.digest;
    const smokeEnvelopes = Object.fromEntries(
      Object.entries(manifests.smoke).map(([slot, row]) => [
        slot,
        evidence(
          "sso-browser-smoke",
          {
            ...row,
            hostManifestSHA256: hostEnvelope.digest,
            slot,
            artifactID: record.artifactID,
            sourceCommit: commit,
            destination: f.request.destination,
          },
          smoke.privateKey,
        ),
      ]),
    );
    record.v2Smoke.provenanceSHA256 = smokeEnvelopes.v2.digest;
    record.preV2Smoke.provenanceSHA256 = smokeEnvelopes["pre-v2"].digest;
    record.authentikSmoke.receiptSHA256 = smokeEnvelopes.authentik.digest;
    record.expiresAt = new Date(Date.now() + 120_000).toISOString();
    const approval = evidence("oidc-release-approval", record, team.privateKey);
    const staged = {
      artifactID: record.artifactID,
      sourceCommit: commit,
      archive: archived,
      floorBytes,
      floorSignature: sign(null, floorBytes, team.privateKey),
      receipt: {
        repository,
        artifactID: record.artifactID,
        sourceCommit: commit,
        archiveSHA256,
        floor: {
          id: "disposable",
          minimum: record.minimum,
          sha256: record.floorSHA256,
        },
      },
      hostEnvelope: hostEnvelope.document,
      smokeEnvelopes: Object.fromEntries(
        Object.entries(smokeEnvelopes).map(([slot, row]) => [
          slot,
          row.document,
        ]),
      ),
    };
    const send = promotionBroker({
      journal: f.journal,
      audience,
      roles: [role],
      repositoryID: "21",
      reader: f.reader,
      writer: f.writer,
      signingKeys: () => ({
        keys: [
          {
            ...publicKey.export({ format: "jwk" }),
            kid: "local-rsa",
            use: "sig",
          },
        ],
      }),
      qualification: {
        releaseTeam: team.publicKey,
        smokeOperator: smoke.publicKey,
        readStaged: () => staged,
        verifyPackage: () => manifests.package,
      },
    });
    function submit(fields, signedApproval = approval.document) {
      const body = new FormData();
      body.set(
        "binding",
        JSON.stringify({ ...f.request, trigger, repository }),
      );
      body.set("approval", new Blob([signedApproval]), "approval.json");
      body.set("archive", new Blob([archived]), "candidate.tar.gz");
      return send(
        new Request("https://disposable-authority.invalid/v1/promotion", {
          method: "POST",
          headers: { authorization: `Bearer ${token(fields)}` },
          body,
        }),
      );
    }
    assert.equal((await submit({})).status, 503);
    await f.journal.enable(0, preflightSHA256);
    assert.equal(
      (
        await submit({
          job_workflow_ref:
            "fixture/control/.github/workflows/build.yml@refs/heads/main",
        })
      ).status,
      403,
    );
    assert.equal(
      (
        await submit(
          {},
          approval.document.replace(/"signature":"./, '"signature":"?'),
        )
      ).status,
      409,
    );
    assert.deepEqual(f.calls, []);
    const result = await submit({});
    assert.equal(result.status, 200);
    assert.equal((await result.json()).archiveSHA256, archiveSHA256);
    assert.deepEqual(f.calls, operations.slice(1));
  });
}
