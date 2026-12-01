import assert from "node:assert/strict";
import { mkdtemp, rm } from "node:fs/promises";
import { join } from "node:path";
import { tmpdir } from "node:os";
import test from "node:test";
import { sha256 } from "../scripts/release/signed-evidence.mjs";
import { PagesJournal } from "./pages-journal.mjs";
import { publishPages } from "./pages-publisher.mjs";

const git = "a".repeat(40);
const receiptSHA256 = "f".repeat(64);
const terminal = (handle, binding) => ({ status: "success", handle, binding });

async function openJournal(t) {
  const root = await mkdtemp(join(tmpdir(), "pages-journal-"));
  const filename = join(root, "journal.sqlite");
  const verifier = async (name, input) => {
    const result = behavior[name];
    if (!result) throw new Error(`no independent ${name} evidence`);
    return {
      receiptSHA256,
      ...(typeof result === "function" ? result(input) : result),
    };
  };
  const behavior = {
    cutover: {
      legacyDenied: true,
      legacyAttemptsReconciled: true,
      providerCorrelationProved: true,
      oldSenderCredentialsFenced: true,
      evidenceJobDenied: true,
    },
    "sender-grant": ({ grant }) => ({ sender: structuredClone(grant) }),
  };
  const open = () => new PagesJournal(filename, verifier);
  let journal = open();
  t.after(async () => {
    journal.close();
    await rm(root, { force: true, recursive: true });
  });
  return {
    behavior,
    get journal() {
      return journal;
    },
    reopen() {
      journal.close();
      journal = open();
    },
    filename,
    verifier,
  };
}

function sender(runAttempt, role = "publisher", recoveryEpoch = null) {
  return {
    id: `writer-${runAttempt}`,
    role,
    recoveryEpoch,
    credentialEpoch: sha256(`deprovision-${role}-${runAttempt}`),
    runID: "42",
    runAttempt: String(runAttempt),
    headSHA: git,
  };
}

function artifact(behavior, grant, artifactID, plugins = []) {
  const indexBytes = Buffer.from(
    JSON.stringify({ schema_version: 1, plugins }),
  );
  const allowlistBytes = Buffer.from("plugins:\n");
  const binding = {
    artifactID,
    runID: grant.runID,
    runAttempt: grant.runAttempt,
    headSHA: grant.headSHA,
    allowlistRevision: git,
    allowlistSHA256: sha256(allowlistBytes),
    indexSHA256: sha256(indexBytes),
  };
  behavior["uploaded-snapshots"] = {
    binding,
    indexBytes,
    allowlistBytes,
    currentAllowlistRevision: binding.allowlistRevision,
    currentAllowlistSHA256: binding.allowlistSHA256,
  };
  behavior["permit-create"] = { admissionCurrent: true, binding };
  return binding;
}

test("same Git SHA and another artifact never clear a reservation or become a baseline", async (t) => {
  const fixture = await openJournal(t);
  const { behavior, journal } = fixture;
  const first = sender(1),
    other = sender(2);
  const bindingA = artifact(behavior, first, "artifact-a", [{ id: "A" }]);
  await journal.open(0);
  await journal.admit(1, first);
  await assert.rejects(journal.reserve(2, other, "artifact-a"), /does not own/);
  await journal.reserve(2, first, "artifact-a");
  await journal.permitCreate(3, first);
  await assert.rejects(journal.permitCreate(4, first), /already consumed/);
  const bindingB = artifact(behavior, other, "artifact-b", [{ id: "B" }]);
  behavior["acknowledged-handle"] = {
    binding: bindingB,
    handle: "other-deploy",
  };
  await assert.rejects(
    journal.acknowledge(4, first, "other-deploy"),
    /reserved artifact/,
  );
  await assert.rejects(journal.admit(4, other), /still holds/);
  await assert.rejects(journal.baseline(), /prevents baseline/);
  behavior["acknowledged-handle"] = { binding: bindingA, handle: "deploy-a" };
  await journal.acknowledge(4, first, "deploy-a");
  assert.equal((await journal.acknowledge(5, first, "deploy-a")).version, 5);
  await assert.rejects(
    journal.acknowledge(5, first, "deploy-b"),
    /conflicting/,
  );
  fixture.reopen();
  behavior["terminal-by-handle"] = terminal("deploy-a", bindingA);
  await fixture.journal.resolve(5, first);
  behavior["sender-fence"] = {
    jobConcluded: true,
    credentialFenced: false,
    credentialEpoch: first.credentialEpoch,
  };
  await assert.rejects(
    fixture.journal.fenceSender(6),
    /still has provider write/,
  );
  await assert.rejects(
    fixture.journal.enterRecovery(6, "recovery"),
    /unfenced/,
  );
  behavior["sender-fence"].credentialFenced = true;
  await fixture.journal.fenceSender(6);
  behavior["served-baseline"] = {
    current: true,
    handle: "other-deploy",
    artifactID: "artifact-b",
  };
  assert.equal(await fixture.journal.baseline(), null);
  behavior["served-baseline"] = {
    current: true,
    handle: "deploy-a",
    artifactID: "artifact-a",
  };
  assert.deepEqual((await fixture.journal.baseline()).document.plugins, [
    { id: "A" },
  ]);
  await assert.rejects(fixture.journal.admit(7, first), /cannot be replayed/);
  await fixture.journal.admit(7, other);
  await fixture.journal.reserve(8, other, "artifact-b");
  await fixture.journal.permitCreate(9, other);
  behavior["acknowledged-handle"] = { binding: bindingB, handle: "deploy-b" };
  await fixture.journal.acknowledge(10, other, "deploy-b");
  behavior["terminal-by-handle"] = terminal("deploy-b", bindingB);
  await fixture.journal.resolve(11, other);
  behavior["sender-fence"] = {
    jobConcluded: true,
    credentialFenced: true,
    credentialEpoch: other.credentialEpoch,
  };
  await fixture.journal.fenceSender(12);
  assert.equal(
    await fixture.journal.baseline(),
    null,
    "valid older receipt is not the successor baseline",
  );
  behavior["served-baseline"] = {
    current: true,
    handle: "deploy-b",
    artifactID: "artifact-b",
  };
  assert.deepEqual((await fixture.journal.baseline()).document.plugins, [
    { id: "B" },
  ]);
});

test("lost create response requires incident evidence and fencing before recovery", async (t) => {
  const { journal, behavior } = await openJournal(t);
  const grant = sender(1),
    recovery = sender(2, "recovery", "operator-epoch");
  const binding = artifact(behavior, grant, "artifact-c");
  await journal.open(0);
  await journal.admit(1, grant);
  await journal.reserve(2, grant, "artifact-c");
  await journal.permitCreate(3, grant);
  const lost = {
    binding,
    status: "not_created",
    credentialFenced: false,
    correlatedWithoutAcknowledgement: true,
  };
  behavior["terminal-without-handle"] = lost;
  await assert.rejects(journal.resolve(4, grant), /requires provider fencing/);
  await assert.rejects(journal.fenceSender(4), /still unresolved/);
  await assert.rejects(journal.enterRecovery(4, "operator"), /unresolved/);
  behavior["resolve-grant"] = {
    recoveryAuthorized: true,
    credentialEpoch: grant.credentialEpoch,
  };
  lost.credentialFenced = true;
  await journal.resolve(4, "independent recovery grant", { recovery: true });
  behavior["sender-fence"] = {
    jobConcluded: true,
    credentialFenced: true,
    credentialEpoch: grant.credentialEpoch,
  };
  await journal.fenceSender(5);
  behavior["begin-recovery"] = {
    admissionClosed: true,
    drained: true,
    recoveryEpoch: "operator-epoch",
  };
  await journal.enterRecovery(6, "operator");
  await assert.rejects(journal.admit(7, grant), /exact privileged role/);
  await journal.admit(7, recovery);
  artifact(behavior, recovery, "manual");
  await journal.reserve(8, recovery, "manual");
  await assert.rejects(
    journal.endRecovery(9, "operator"),
    /unresolved or unfenced/,
  );
  await assert.rejects(journal.admit(8, recovery), /head changed/);
});

test("stale allowlist or attempt cannot consume create permission", async (t) => {
  const { journal, behavior } = await openJournal(t);
  const grant = sender(1);
  const binding = artifact(behavior, grant, "current");
  await journal.open(0);
  await journal.admit(1, grant);
  behavior["uploaded-snapshots"].binding = {
    ...binding,
    runAttempt: "previous-attempt",
  };
  await assert.rejects(
    journal.reserve(2, grant, "current"),
    /current allowlist and exact attempt/,
  );
  behavior["uploaded-snapshots"].binding = binding;
  await journal.reserve(2, grant, "current");
  behavior["permit-create"].binding = {
    ...binding,
    allowlistRevision: "b".repeat(40),
  };
  await assert.rejects(journal.permitCreate(3, grant), /changed before/);
  assert.equal(journal.head().intent.canSend, false);
});

test("publishes mandatory delisting but preserves a served catalog on an ordinary all-failed rebuild", async (t) => {
  const { journal, behavior } = await openJournal(t);
  const revision = git;
  const a = "native-a";
  const b = "native-b";
  const list = (ids) =>
    Buffer.from(
      `plugins:\n${ids.map((id) => `  - id: ${id}\n    repo: example/${id}\n`).join("")}`,
    );
  const good = async ({ id, repo }) => ({
    record: {
      id,
      repo_url: `https://github.com/${repo}`,
      version: "1.0.0",
      package_url: `https://github.com/${repo}/releases/download/v1.0.0/${id}-1.0.0.tar.gz`,
    },
  });
  const failed = async () => ({ error: "provider unavailable" });
  const creates = [];
  let recorded;
  const upload = async ({
    sender: job,
    allowlistRevision,
    indexBytes,
    allowlistBytes,
  }) => {
    const artifactID = `artifact-${job.runAttempt}`;
    recorded = {
      artifactID,
      runID: job.runID,
      runAttempt: job.runAttempt,
      headSHA: job.headSHA,
      allowlistRevision,
      allowlistSHA256: sha256(allowlistBytes),
      indexSHA256: sha256(indexBytes),
    };
    behavior["uploaded-snapshots"] = {
      binding: recorded,
      indexBytes,
      allowlistBytes,
      currentAllowlistRevision: allowlistRevision,
      currentAllowlistSHA256: recorded.allowlistSHA256,
    };
    behavior["permit-create"] = { admissionCurrent: true, binding: recorded };
    return { artifactID };
  };
  const create = async (binding) => {
    assert.deepEqual(binding, recorded);
    const handle = `deployment-${binding.runAttempt}`;
    creates.push({ handle, binding });
    behavior["acknowledged-handle"] = { handle, binding };
    return { handle };
  };
  async function publish(attempt, ids, buildEntryFn) {
    const grant = sender(attempt);
    const result = await publishPages({
      journal,
      grant,
      allowlist: { revision, bytes: list(ids) },
      upload,
      create,
      buildEntryFn,
    });
    if (result.state === "acknowledged") {
      const { handle, binding } = creates.at(-1);
      behavior["terminal-by-handle"] = terminal(handle, binding);
      await journal.resolve(result.version, grant);
      behavior["sender-fence"] = {
        jobConcluded: true,
        credentialFenced: true,
        credentialEpoch: grant.credentialEpoch,
      };
      await journal.fenceSender(result.version + 1);
      behavior["served-baseline"] = {
        current: true,
        handle,
        artifactID: binding.artifactID,
      };
    }
    return result;
  }
  await journal.open(0);
  assert.equal((await publish(1, [a, b], good)).state, "acknowledged");
  assert.deepEqual(
    (await journal.baseline()).document.plugins.map(({ id }) => id),
    [a, b],
  );
  assert.equal((await publish(2, [a, b], failed)).state, "preserved");
  assert.equal(creates.length, 1);
  assert.equal((await publish(3, [b], failed)).state, "acknowledged");
  assert.deepEqual(
    (await journal.baseline()).document.plugins.map(({ id }) => id),
    [b],
  );
  assert.deepEqual((await journal.baseline()).allowlist, list([b]));
  behavior["served-baseline"].current = false;
  assert.equal((await publish(4, [b], failed)).state, "acknowledged");
  assert.deepEqual((await journal.baseline()).document.plugins, []);
});