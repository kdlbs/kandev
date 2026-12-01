import { DatabaseSync } from "node:sqlite";
import { isDeepStrictEqual } from "node:util";
import {
  isCommit,
  isDigest,
  sha256,
} from "../scripts/release/signed-evidence.mjs";

function check(ok, message) {
  if (!ok) throw new Error(message);
}

function validID(value) {
  return typeof value === "string" && /^[A-Za-z0-9._:-]{1,128}$/.test(value);
}

const initial = {
  mode: "closed",
  owner: null,
  intent: null,
  baseline: null,
  recoveryEpoch: null,
};
const maxSnapshotBytes = 16 * 1024 ** 2;

// The journal holds no provider mutation credentials. Its verifier establishes
// provider facts with independent read identity before state transitions.
export class PagesJournal {
  #db;
  #verify;
  constructor(path, verifier) {
    this.#verify = verifier;
    this.#db = new DatabaseSync(path);
    this.#db
      .exec(`PRAGMA journal_mode = WAL; PRAGMA synchronous = FULL; PRAGMA busy_timeout = 5000;
      CREATE TABLE IF NOT EXISTS pages_head (id INTEGER PRIMARY KEY CHECK (id = 1), version INTEGER NOT NULL, state TEXT NOT NULL);
      CREATE TABLE IF NOT EXISTS pages_snapshots (digest TEXT PRIMARY KEY, bytes BLOB NOT NULL);
      CREATE TABLE IF NOT EXISTS pages_history (version INTEGER PRIMARY KEY, transition TEXT NOT NULL, evidence TEXT NOT NULL)`);
    this.#db
      .prepare("INSERT INTO pages_head VALUES (1, 0, ?) ON CONFLICT DO NOTHING")
      .run(JSON.stringify(initial));
  }
  close() {
    this.#db.close();
  }

  head() {
    const { version, state } = this.#db
      .prepare("SELECT version, state FROM pages_head WHERE id = 1")
      .get();
    return { version, ...JSON.parse(state) };
  }

  async #fact(name, input) {
    const evidence = await this.#verify(name, input);
    check(
      evidence && isDigest(evidence.receiptSHA256),
      `unverified Pages ${name}`,
    );
    return evidence;
  }

  #at(version) {
    const { version: current, ...state } = this.head();
    check(current === version, "Pages journal head changed");
    return state;
  }

  #commit(version, transition, state, evidence, snapshots = []) {
    this.#db.exec("BEGIN IMMEDIATE");
    try {
      const changed = this.#db
        .prepare(
          "UPDATE pages_head SET version = version + 1, state = ? WHERE id = 1 AND version = ?",
        )
        .run(JSON.stringify(state), version);
      check(changed.changes === 1, "Pages journal head changed");
      const keep = this.#db.prepare(
        "INSERT INTO pages_snapshots VALUES (?, ?) ON CONFLICT DO NOTHING",
      );
      for (const [digest, bytes] of snapshots) keep.run(digest, bytes);
      this.#db
        .prepare("INSERT INTO pages_history VALUES (?, ?, ?)")
        .run(version + 1, transition, JSON.stringify(evidence));
      this.#db.exec("COMMIT");
      return { version: version + 1, ...state };
    } catch (reason) {
      this.#db.exec("ROLLBACK");
      throw reason;
    }
  }

  async open(version) {
    const state = this.#at(version);
    check(
      state.mode === "closed" && !state.owner,
      "Pages cannot open before all writers are fenced",
    );
    const evidence = await this.#fact("cutover", { phase: "open" });
    check(
      evidence.legacyDenied &&
        evidence.legacyAttemptsReconciled &&
        evidence.providerCorrelationProved &&
        evidence.oldSenderCredentialsFenced &&
        evidence.evidenceJobDenied,
      "Pages cutover lacks provider denial, drain, or correlation proof",
    );
    return this.#commit(version, "open", { ...state, mode: "open" }, evidence);
  }

  async admit(version, grant) {
    const state = this.#at(version);
    const role = state.mode === "open" ? "publisher" : "recovery";
    check(
      (state.mode === "open" || state.mode === "recovery") &&
        !state.owner &&
        !state.intent,
      "previous Pages sender or attempt still holds the journal",
    );
    const evidence = await this.#fact("sender-grant", {
      grant,
      role,
      recoveryEpoch: state.recoveryEpoch,
    });
    const sender = evidence.sender;
    check(
      sender?.role === role &&
        sender.recoveryEpoch === state.recoveryEpoch &&
        validID(sender.id) &&
        isDigest(sender.credentialEpoch) &&
        validID(sender.runID) &&
        validID(sender.runAttempt) &&
        isCommit(sender.headSHA),
      "Pages sender grant does not bind the exact privileged role",
    );
    check(
      !this.#db
        .prepare(
          "SELECT 1 FROM pages_history WHERE transition = 'admit' AND json_extract(evidence, '$.sender.credentialEpoch') = ?",
        )
        .get(sender.credentialEpoch),
      "Pages sender epoch cannot be replayed",
    );
    return this.#commit(
      version,
      "admit",
      { ...state, owner: sender },
      evidence,
    );
  }

  async reserve(version, grant, artifactID) {
    const state = this.#at(version);
    await this.#requireOwner(state, grant);
    check(
      !state.intent && validID(artifactID),
      "Pages sender is already reserved or the artifact is invalid",
    );
    const evidence = await this.#fact("uploaded-snapshots", {
      sender: state.owner,
      artifactID,
    });
    const { binding, indexBytes, allowlistBytes } = evidence;
    check(
      binding?.artifactID === artifactID &&
        binding.runID === state.owner.runID &&
        binding.runAttempt === state.owner.runAttempt &&
        binding.headSHA === state.owner.headSHA &&
        isCommit(binding.allowlistRevision) &&
        evidence.currentAllowlistRevision === binding.allowlistRevision &&
        evidence.currentAllowlistSHA256 === binding.allowlistSHA256,
      "Pages staged artifact does not bind the current allowlist and exact attempt",
    );
    const snapshots = snapshotBytes(binding, indexBytes, allowlistBytes);
    return this.#commit(
      version,
      "reserve",
      {
        ...state,
        intent: { binding, canSend: false, handle: null, terminal: null },
      },
      { ...evidence, indexBytes: undefined, allowlistBytes: undefined },
      snapshots,
    );
  }

  async permitCreate(version, grant) {
    const state = this.#at(version);
    await this.#requireOwner(state, grant);
    const intent = state.intent;
    check(
      intent && !intent.canSend && !intent.terminal,
      "Pages create permission was already consumed or no intent is reserved",
    );
    const evidence = await this.#fact("permit-create", {
      sender: state.owner,
      binding: intent.binding,
    });
    check(
      evidence.admissionCurrent === true &&
        isDeepStrictEqual(evidence.binding, intent.binding),
      "Pages artifact, run, attempt or allowlist changed before the create",
    );
    return this.#commit(
      version,
      "permit-create",
      { ...state, intent: { ...intent, canSend: true } },
      evidence,
    );
  }

  async acknowledge(version, grant, handle) {
    const state = this.#at(version);
    await this.#requireOwner(state, grant);
    const intent = state.intent;
    check(
      intent?.canSend && !intent.terminal && validID(handle),
      "Pages acknowledgement has no pending reservation",
    );
    check(
      !intent.handle || intent.handle === handle,
      "conflicting Pages deployment handle",
    );
    if (intent.handle) return { version, ...this.#at(version) };
    const evidence = await this.#fact("acknowledged-handle", {
      sender: state.owner,
      binding: intent.binding,
      handle,
    });
    check(
      evidence.handle === handle &&
        isDeepStrictEqual(evidence.binding, intent.binding),
      "Pages acknowledgement does not bind the reserved artifact",
    );
    return this.#commit(
      version,
      "acknowledge",
      { ...state, intent: { ...intent, handle } },
      evidence,
    );
  }

  async resolve(version, grant, { recovery = false } = {}) {
    const state = this.#at(version);
    if (recovery) {
      check(state.owner, "no Pages owner to reconcile");
      const authority = await this.#fact("resolve-grant", {
        grant,
        sender: state.owner,
      });
      check(
        authority.recoveryAuthorized === true &&
          authority.credentialEpoch === state.owner.credentialEpoch,
        "Pages recovery grant does not bind this sender",
      );
    } else {
      await this.#requireOwner(state, grant);
    }
    const intent = state.intent;
    check(intent && !intent.terminal, "no unresolved Pages operation");
    const evidence = await this.#fact(
      intent.handle ? "terminal-by-handle" : "terminal-without-handle",
      { sender: state.owner, intent },
    );
    check(
      isDeepStrictEqual(evidence.binding, intent.binding) &&
        ["success", "failure", "not_created"].includes(evidence.status),
      "Pages terminal evidence is not attempt- and artifact-specific",
    );
    if (intent.handle) {
      check(
        evidence.handle === intent.handle && evidence.status !== "not_created",
        "acknowledged Pages deployment must resolve its original handle",
      );
    } else {
      check(
        evidence.credentialFenced === true &&
          evidence.correlatedWithoutAcknowledgement === true &&
          (evidence.status === "not_created" || validID(evidence.handle)),
        "lost Pages acknowledgement requires provider fencing and incident evidence",
      );
    }
    const terminal = {
      status: evidence.status,
      handle: evidence.handle ?? null,
      evidenceSHA256: evidence.receiptSHA256,
    };
    const baseline =
      evidence.status === "success"
        ? { ...intent.binding, ...terminal }
        : state.baseline;
    return this.#commit(
      version,
      "resolve",
      { ...state, baseline, intent: { ...intent, terminal } },
      evidence,
    );
  }

  async fenceSender(version) {
    const state = this.#at(version);
    check(
      state.owner && (!state.intent || state.intent.terminal),
      "Pages attempt is still unresolved",
    );
    const evidence = await this.#fact("sender-fence", { sender: state.owner });
    check(
      evidence.jobConcluded === true &&
        evidence.credentialFenced === true &&
        evidence.credentialEpoch === state.owner.credentialEpoch,
      "former Pages sender still has provider write access",
    );
    return this.#commit(
      version,
      "fence",
      { ...state, owner: null, intent: null },
      evidence,
    );
  }

  async enterRecovery(version, grant) {
    const state = this.#at(version);
    check(
      state.mode !== "recovery" && !state.owner && !state.intent,
      "previous Pages sender is unresolved or unfenced",
    );
    const evidence = await this.#fact("begin-recovery", { grant });
    check(
      evidence.admissionClosed === true &&
        evidence.drained === true &&
        validID(evidence.recoveryEpoch),
      "Pages manual recovery lacks closed admission and verified drain",
    );
    return this.#commit(
      version,
      "recover",
      {
        ...state,
        mode: "recovery",
        baseline: null,
        recoveryEpoch: evidence.recoveryEpoch,
      },
      evidence,
    );
  }

  async endRecovery(version, grant) {
    const state = this.#at(version);
    check(
      state.mode === "recovery" && !state.owner && !state.intent,
      "Pages recovery sender is unresolved or unfenced",
    );
    const evidence = await this.#fact("end-recovery", {
      grant,
      recoveryEpoch: state.recoveryEpoch,
    });
    check(
      evidence.recoveryEpoch === state.recoveryEpoch &&
        evidence.providerRecoveryClosed === true,
      "Pages recovery authority remains admitted",
    );
    return this.#commit(
      version,
      "end-recovery",
      { ...state, mode: "closed", recoveryEpoch: null },
      evidence,
    );
  }

  async baseline() {
    const { version, owner, intent, baseline } = this.head();
    check(
      !owner && !intent,
      "unresolved or unfenced Pages writer prevents baseline reuse",
    );
    if (!baseline) return null;
    const evidence = await this.#fact("served-baseline", { receipt: baseline });
    this.#at(version);
    if (
      evidence.current !== true ||
      evidence.handle !== baseline.handle ||
      evidence.artifactID !== baseline.artifactID
    )
      return null;
    const get = this.#db.prepare(
      "SELECT bytes FROM pages_snapshots WHERE digest = ?",
    );
    return {
      receipt: baseline,
      document: JSON.parse(
        Buffer.from(get.get(baseline.indexSHA256).bytes).toString("utf8"),
      ),
      allowlist: Buffer.from(get.get(baseline.allowlistSHA256).bytes),
    };
  }

  async #requireOwner(state, grant) {
    check(state.owner, "no admitted Pages sender");
    const evidence = await this.#fact("sender-grant", {
      grant,
      role: state.owner.role,
      recoveryEpoch: state.recoveryEpoch,
    });
    check(
      isDeepStrictEqual(evidence.sender, state.owner),
      "Pages sender does not own this intent",
    );
  }
}

function snapshotBytes(binding, indexBytes, allowlistBytes) {
  return [
    [binding.indexSHA256, indexBytes],
    [binding.allowlistSHA256, allowlistBytes],
  ].map(([digest, bytes]) => {
    check(
      Buffer.isBuffer(bytes) &&
        bytes.length <= maxSnapshotBytes &&
        digest === sha256(bytes),
      "Pages snapshot digest or size mismatch",
    );
    return [digest, bytes];
  });
}