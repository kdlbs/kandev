import { DatabaseSync } from "node:sqlite";
import { isDeepStrictEqual } from "node:util";
import { isDigest, sha256 } from "./signed-evidence.mjs";

function check(ok, message) {
  if (!ok) throw new Error(message);
}

const initial = { enabled: false, writer: null, operation: null, receipts: [] };
const idPattern = /^[A-Za-z0-9._:-]{1,128}$/;

// One authority domain covers mutations to both the host release and plugin.
// A provider acknowledgement does not release the writer's credential fence.
export class ReleaseOperationJournal {
  #db;
  #observer;
  constructor(file, observer) {
    this.#observer = observer;
    this.#db = new DatabaseSync(file);
    this.#db
      .exec(`PRAGMA journal_mode = WAL; PRAGMA synchronous = FULL; PRAGMA busy_timeout = 5000;
      CREATE TABLE IF NOT EXISTS release_state (id INTEGER PRIMARY KEY CHECK(id = 1), version INTEGER NOT NULL, state TEXT NOT NULL);
      CREATE TABLE IF NOT EXISTS release_history (version INTEGER PRIMARY KEY, code TEXT NOT NULL, evidence TEXT NOT NULL);
      CREATE TABLE IF NOT EXISTS release_seen (identity TEXT PRIMARY KEY, credential_epoch TEXT NOT NULL UNIQUE)`);
    this.#db
      .prepare(
        "INSERT INTO release_state VALUES (1, 0, ?) ON CONFLICT DO NOTHING",
      )
      .run(JSON.stringify(initial));
  }
  close() {
    this.#db.close();
  }

  head() {
    const { version, state } = this.#db
      .prepare("SELECT version, state FROM release_state WHERE id = 1")
      .get();
    return { version, ...JSON.parse(state) };
  }

  #at(version, writer) {
    const { version: current, ...state } = this.head();
    check(current === version, "release journal head changed");
    if (writer !== undefined)
      check(
        state.writer?.credentialEpoch === writer,
        "another release writer owns the authority",
      );
    return state;
  }

  async #fact(name, binding) {
    const observed = await this.#observer(name, binding);
    check(
      isDigest(observed?.receiptSHA256),
      `unverified release observer fact: ${name}`,
    );
    return observed;
  }

  #update(version, state, code, evidence, admission) {
    this.#db.exec("BEGIN IMMEDIATE");
    try {
      const changed = this.#db
        .prepare(
          "UPDATE release_state SET version = version + 1, state = ? WHERE id = 1 AND version = ?",
        )
        .run(JSON.stringify(state), version);
      check(changed.changes === 1, "release journal head changed");
      if (admission) {
        const accepted = this.#db
          .prepare(
            "INSERT INTO release_seen VALUES (?, ?) ON CONFLICT DO NOTHING",
          )
          .run(admission.identitySHA256, admission.credentialEpoch);
        check(
          accepted.changes === 1,
          "release request or credential epoch has already been used",
        );
      }
      this.#db
        .prepare("INSERT INTO release_history VALUES (?, ?, ?)")
        .run(version + 1, code, JSON.stringify(evidence));
      this.#db.exec("COMMIT");
      return { version: version + 1, ...state };
    } catch (reason) {
      this.#db.exec("ROLLBACK");
      throw reason;
    }
  }

  async enable(version, receipt) {
    const state = this.#at(version);
    check(
      !state.enabled && !state.writer && isDigest(receipt),
      "release authority cannot be opened",
    );
    const fact = await this.#fact("post-lock", { receipt });
    check(
      fact.preflightSHA256 === receipt &&
        fact.legacyDenied &&
        fact.drained &&
        fact.exclusiveGrant &&
        fact.policyReadSeparate,
      "provider has not established release denial, drain and exclusive authority",
    );
    return this.#update(version, { ...state, enabled: true }, "enable", fact);
  }

  async admit(version, identity, requested) {
    const state = this.#at(version);
    check(
      state.enabled && !state.writer,
      "release admission closed or writer still holds authority",
    );
    check(
      identity &&
        idPattern.test(identity.requestID) &&
        Array.isArray(requested) &&
        requested.length &&
        requested.includes(identity.operation),
      "invalid release operation request",
    );
    const fact = await this.#fact("writer-admission", { identity, requested });
    check(
      isDeepStrictEqual(fact.identity, identity) &&
        isDigest(fact.credentialEpoch) &&
        fact.exclusiveGrant === true &&
        isDeepStrictEqual(fact.operations, requested),
      "provider grant does not bind exact release request",
    );
    const identitySHA256 = sha256(
      JSON.stringify([
        identity.repositoryID,
        identity.runID,
        identity.runAttempt,
        identity.requestID,
      ]),
    );
    const writer = {
      ...identity,
      identitySHA256,
      credentialEpoch: fact.credentialEpoch,
      operations: requested,
    };
    return this.#update(
      version,
      { ...state, writer, receipts: [] },
      "admit",
      fact,
      writer,
    );
  }

  async reserve(version, epoch, binding) {
    const state = this.#at(version, epoch);
    check(
      !state.operation &&
        state.writer?.operations.includes(binding?.operation) &&
        binding.repositoryID === state.writer.repositoryID &&
        binding.destination === state.writer.destination,
      "release operation is not in this writer's admitted scope",
    );
    const fact = await this.#fact("pre-send", {
      writer: state.writer,
      binding,
      receipts: state.receipts,
    });
    check(
      fact.providerAuthorityCurrent === true &&
        fact.exclusive === true &&
        isDeepStrictEqual(fact.binding, binding),
      "release authority or pre-send binding is no longer current",
    );
    const intent = {
      binding: structuredClone(binding),
      handle: null,
      evidenceSHA256: fact.receiptSHA256,
    };
    return this.#update(
      version,
      { ...state, operation: intent },
      "reserve",
      fact,
    );
  }

  async acknowledge(version, epoch, handle) {
    const state = this.#at(version, epoch);
    const intent = state.operation;
    check(
      intent &&
        !intent.handle &&
        typeof handle === "string" &&
        idPattern.test(handle),
      "no unresolved release mutation for acknowledgement",
    );
    const fact = await this.#fact("acknowledgement", {
      writer: state.writer,
      intent,
      handle,
    });
    check(
      fact.handle === handle && isDeepStrictEqual(fact.binding, intent.binding),
      "release acknowledgement does not bind the operation",
    );
    return this.#update(
      version,
      { ...state, operation: { ...intent, handle } },
      "acknowledge",
      fact,
    );
  }

  async resolve(version, authorization) {
    const state = this.#at(version);
    const intent = state.operation;
    check(intent && state.writer, "no unresolved release operation");
    const fact = await this.#fact("terminal", {
      writer: state.writer,
      intent,
      authorization,
    });
    check(
      fact.authorized === true &&
        ["success", "failure", "not_created"].includes(fact.status) &&
        isDeepStrictEqual(fact.binding, intent.binding),
      "release operation remains ambiguous",
    );
    if (intent.handle) {
      check(
        fact.handle === intent.handle && fact.status !== "not_created",
        "release operation differs from its acknowledged handle",
      );
    } else {
      check(
        fact.credentialFenced === true &&
          fact.independentCorrelation === true &&
          (fact.status === "not_created" ||
            (typeof fact.handle === "string" && idPattern.test(fact.handle))),
        "lost release response requires independent correlation and provider fencing",
      );
    }
    const receipt = {
      binding: intent.binding,
      handle: fact.handle ?? null,
      status: fact.status,
      evidenceSHA256: fact.receiptSHA256,
    };
    const writer = !intent.handle
      ? { ...state.writer, operations: [] }
      : state.writer;
    return this.#update(
      version,
      {
        ...state,
        writer,
        operation: null,
        receipts: [...state.receipts, receipt],
      },
      "resolve",
      fact,
    );
  }

  async fence(version) {
    const state = this.#at(version);
    check(
      state.writer && !state.operation,
      "release writer or mutation remains unresolved",
    );
    const fact = await this.#fact("credential-fence", {
      writer: state.writer,
      receipts: state.receipts,
    });
    check(
      fact.credentialEpoch === state.writer.credentialEpoch &&
        fact.jobConcluded === true &&
        fact.credentialFenced === true,
      "former release writer still has provider authority",
    );
    return this.#update(version, { ...state, writer: null }, "fence", fact);
  }
}
