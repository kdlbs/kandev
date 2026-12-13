---
status: draft
system: platform
requirements:
  - REQ-PLATFORM-PROVIDER-ERROR-RECOVERY-001
created: 2026-09-04
updated: 2026-10-31
owners:
  - Kandev
---
# Provider Error Recovery System Design Part 3

## Purpose and boundaries

[Part 2](provider-error-recovery-02.md) defines the raw ACP replay fixture
matrix and its harness. This part defines the three behaviours those fixtures
assert:

1. the single-authority propagation path for the provider-diagnostic candidate
   marker,
2. the text correlation that separates a transport diagnostic from model prose
   about a transport failure, and
3. the allowlisted structured metadata a generic ACP prompt-error projection
   may carry.

It also carries [Matching ACP diagnostic and error
projection](#matching-acp-diagnostic-and-error-projection), relocated here
verbatim from Part 1 when Part 1 reached its file-size limit; Part 1's
[Replay and effect-safety gate](provider-error-recovery.md#replay-and-effect-safety-gate)
remains the authoritative gate bullet list and cross-references it here.

Structured fields add only allowlisted, namespace-aware classifier mappings.
Only allowlisted hard-quota signatures retain their meaning when a generic HTTP
429 status is also present. Other quota-labeled diagnostics keep HTTP status
precedence. These mappings do not change policy values, retry ownership, or
candidate ordering.

## Requirement mapping

| Requirement | Design section |
| --- | --- |
| `REQ-PLATFORM-PROVIDER-ERROR-RECOVERY-001` | [Matching ACP diagnostic and error projection](#matching-acp-diagnostic-and-error-projection), [Marker propagation](#marker-propagation), [Diagnostic text correlation](#diagnostic-text-correlation), [Allowlisted prompt-error metadata](#allowlisted-prompt-error-metadata), [Failure modes](#failure-modes) |

Acceptance criteria `.20` and `.21` are owned by
[Marker propagation](#marker-propagation). `.23` is owned by
[Diagnostic text correlation](#diagnostic-text-correlation). `.22` and `.32`
are owned by [Allowlisted prompt-error metadata](#allowlisted-prompt-error-metadata).
`.24` is owned by [Failure modes](#failure-modes), which states the exclusion it
observes. `.17` through `.19` are owned by
[Part 2](provider-error-recovery-02.md), whose `## Input inventory` records the
sampled shapes this part reasons from.

## Matching ACP diagnostic and error projection

Some ACP adapters emit a human-readable diagnostic as an
`agent_message_chunk` before the same `session/prompt` call returns a JSON-RPC
provider error. For example, an Anthropic route through a gateway can emit
`API Error: Repeated 529 Overloaded errors` and then return `-32603` with that
same provider diagnostic. Both frames are valid ACP behavior. The message
remains visible in the transcript; it is not by itself model output that makes
the failed attempt effectful.

The ordered streaming observer classifies the diagnostic in the active prompt
generation and records only its high-confidence, fallback-eligible semantic
code. When lifecycle later receives the `session/prompt` failure, it preserves
the actual sanitized error rather than replacing it with a generic initial
prompt-delivery failure. The dynamic and concrete recovery gates may disregard
the recorded diagnostic as output only if the terminal failure classifies to
the identical semantic code and the same generation has no later assistant
output, thought output, partial utility result, or tool activity. A chunk
recorded from text alone must match the terminal failure's structured-aware
classification. When lifecycle imports the diagnostic before the stream chunk
arrives, its structured-aware and text-only classifications must also agree.
An allowlisted hard-quota rule remains `quota_limited` when the terminal error
carries HTTP 429; a 429 without a matching rule remains `rate_limited`. Recovery
must not depend on whether the chunk or the terminal failure is delivered
first.

For a [relative quota notice on normal return](../../agents/system-design/provider-failure-signal-gaps.md#agent-quota-notice),
the ACP adapter assembles one diagnostic from the opening text. It emits the
diagnostic and the terminal error in order after the prompt response and update
drain. The same text correlation and effect check apply to this error.

This is a correlation rule, not broad error-text suppression. A changed code
(for example, a 529 diagnostic followed by a 500 failure), a stale generation,
an unclassified or low-confidence signature, or any later progress leaves the
diagnostic ordinary transcript output and fails recovery closed. The observer
does not identify TeamClaude, Anthropic, or any other gateway; those providers
contribute signatures through the shared catalogue. This permits a future ACP
adapter or gateway to use the same safe projection without a provider-specific
orchestration branch.

## Marker propagation

`ProviderDiagnosticCandidate` is decided exactly once and then only carried.

The decision site is
`acp/adapter_updates.go` `convertMessageChunkWithProtocolID`, which classifies
the chunk text and sets the marker when the verdict is high confidence and
fallback-eligible. For assistant text, the stream predicate first checks for
required literals derived from the classifier rules. The restricted Hangul/Jamo
prose alphabet cannot carry those literals or produce redaction placeholders.
Other supported text is checked both before and after sanitization. Unknown
Unicode, injected rules, and rules without a safe literal check retain the
full classifier. Structured and terminal inputs continue through their
existing paths. Every hop after that reads the field:

| Hop | Carrier |
| --- | --- |
| agentctl boundary | `streams.AgentEvent.provider_diagnostic_candidate` |
| lifecycle evidence publish | `lifecycle.AgentStreamEventData.ProviderDiagnosticCandidate` on unbuffered `message_chunk` events (`events.go`) |
| lifecycle activity | `lifecycle` `recordActivity` (`manager_events.go`) |
| orchestrator stream entry | `event_handlers_streaming.go` `handleAgentStreamEvent`, on original `message_chunk` and `reasoning` events |
| orchestrator progress | original output events update foreground activity; transcript projections do not observe evidence again |
| recovery evidence | `orchestrator/dynamic_evidence.go` `observeProviderDiagnostic` |

The orchestrator reads the carried marker on original output events. It does
not classify transcript projections or use their accumulated text to infer
diagnostic evidence. Foreground activity follows the same original-event
decision as lifecycle `recordActivity`.

**What the marker is, and is not.** The marker is a *candidate* flag, and the
word is load-bearing. No transport-level signal at the ACP boundary separates a
gateway diagnostic from model text: `convertMessageChunkWithProtocolID` receives
a session id, a content block, a role and a protocol message id, and a gateway
diagnostic arrives as an ordinary `agent_message_chunk` — the same frame type
the model's own prose arrives on.
So the marker is necessarily a text classification: moving the decision to the
boundary removes *drift between two classification sites* without adding
*discrimination*. It is necessary evidence, never sufficient. What separates a
transport diagnostic from prose about one is
[Diagnostic text correlation](#diagnostic-text-correlation), which runs where
both texts are known.

**Original-event observation.** Before `handleMessageChunkEvent` or
`handleReasoningEvent` accumulates eligible output, lifecycle publishes an
evidence copy through the existing `EventPublisher.PublishAgentStreamEvent`
carrier. Its type remains `message_chunk` or `reasoning`; it has no transcript
`MessageID`. The copy retains execution, session, owner, attempt and prompt
identity. A supplied prompt generation is preserved; an absent generation is
filled from the active execution at intake, before any delayed publication.
For a reasoning copy, `Text` receives `ReasoningText`. User-role messages and
empty output follow the existing admission rules and produce no evidence.

Original output copies use the same per-session agent-stream subject and ordered
consumer as tools and completion. They are not coalesced. The orchestrator
applies its existing cancellation, terminal-execution and attempt guards before
observing them. A marked assistant copy feeds `observeProviderDiagnostic`; an
unmarked non-empty assistant or reasoning copy feeds `observePromptAttempt`
and restores foreground generation. Each original output event is observed
once. Evidence copies do not create, append or broadcast transcript records.
Office usage consumers continue to ignore these non-usage event types.

**Accumulation.** `.20` applies to the transcript path independently of the
original-event observation path. `handleMessageChunkEvent`, visible-stream
publish helpers and the stream coalescer do not read, store or act on the
marker. Remove `messageBufferDiagnostic`, `flushMessageBufferOnDiagnosticChange`
and the diagnostic key from visible coalescing. `message_streaming` and
`thinking_streaming` are transcript projections only; they must not repeat
output evidence or foreground-activity decisions. The marker remains available
on the original in-flight evidence event, not on the projection or message row.

For ID-less output, newline emission retains `currentMessageID`, and final
flushes preserve the established tool, turn and protocol-ID transition
boundaries. For protocol-ID output, `protocolRecordID` retains its stable
mapping. A classifier match inside a word, code span or paragraph cannot
introduce a transcript boundary. A genuine provider diagnostic stays visible
through this same transcript path. No message-level column, persistence
migration or frontend merge heuristic is added.

This separation preserves original chunk text and ordering for `.21` and `.23`
even when the visible transcript combines several chunks. Flushing on marker
changes while retaining the same message ID would fix the reported cards, but
would keep recovery semantics coupled to accumulation, contrary to `.20`.
Narrowing the network catalogue would also change supported error surfaces
without repairing that coupling.

**Terminal ordering.** A bus publication is not acknowledgement that a remote
consumer observed evidence. Keep the existing immutable lifecycle
`PromptAttemptEvidence` snapshot on terminal events and the orchestrator's
terminal-ordering reconciliation. Test delayed/asynchronous consumption as
well as the synchronous tracking bus; no recovery decision may depend on the
transcript flush being the evidence producer.

**Dynamic streak side effects.** Original ordinary output, reasoning and tool
events still update the current attempt's in-memory safety evidence
synchronously. They may mark a dynamic-route streak clear as pending, but the
raw stream callback does not perform route-state database work. The
orchestrator coalesces the intent and persists it at semantic boundaries; a
failed or unproven reset keeps automatic fallback closed. Transcript
projections neither repeat evidence nor trigger another reset. Identity
fencing, persistence retries and completion ownership are specified in the
[dynamic unclassified fallback design](../../agents/system-design/dynamic-unclassified-fallback.md#streak-lifecycle).

**Absent marker.** An event that arrives without the field is ordinary output.
This is a deliberate behaviour change for a version-skewed remote executor
running an older agentctl: it loses automatic recovery for this specific
correlation and falls back to manual recovery. Two classification sites
disagreeing is the exact drift AC `.20` exists to forbid, and the fail-closed
direction costs an automatic retry, never correctness.

**Concurrency.** Stream handling already serialises per session under
`lockCancelInFlightGuard`, and `promptAttemptEvidence` guards its own
fields with a mutex. Two chunks for the same session therefore apply in
delivery order under one lock; two chunks for different sessions are
independent records. A marked chunk whose execution ID or prompt generation
does not match the recorded attempt is dropped by the existing identity fence
and records nothing.

**Clearing.** The two paths are not symmetric, and the asymmetry is the
existing behaviour rather than a change:

- An unmarked non-empty assistant or thought chunk in the same generation
  clears `providerDiagnosticCode`, through the `output` branch of
  `observePromptAttempt`, and restores the ordinary output fence.
- Tool activity does **not** clear the recorded code. `observePromptAttempt`
  clears only on `output`; `effect` is recorded separately and never clears.
  The attempt is still not pre-result safe, because the effect fence fails it
  independently. This design keeps that behaviour and does not extend clearing
  to `effect`: widening a clearing rule to reach an outcome another fence
  already guarantees would add a second way to be right and to regress.
- A second marked chunk in the same generation does not clear it: the first
  recorded code stands, because letting a later diagnostic overwrite it would
  let a gateway retry its own way into a match.

## Diagnostic text correlation

Code equality is not enough. Two texts classify alike whenever they trip the
same catalogue rule, and `anthropic.overloaded.529.v1` trips on any line
pairing `529` with `overloaded` — including an assistant sentence narrating
that the upstream returned 529. Such a chunk is marked, routed to
`observeProviderDiagnostic`, records the code, then lifts the output fence when
the terminal failure classifies to the same code. That is real assistant output
replayed on a second provider, which
`AC-AGENTS-DYNAMIC-AGENT-ROUTING-ROLLOUT-BLOCKERS-001.1` forbids.

So a recorded diagnostic authorizes pre-result recovery only when **both** hold:

1. the diagnostic and the terminal failure classify to the same high-confidence,
   fallback-eligible code, per [Matching ACP diagnostic and error
   projection](#matching-acp-diagnostic-and-error-projection) above, and
2. the diagnostic's normalized text is **contained in** the terminal failure's
   normalized message.

Normalization trims leading and trailing whitespace and collapses internal
whitespace runs to a single space. Comparison is case-sensitive, because
gateway envelope text is stable and a case-insensitive compare would widen the
match for no observed benefit. Containment is directional: the diagnostic must
be contained in the terminal message, never the reverse. That direction is what
rejects prose, because a sentence that quotes an error and adds narration
around it is longer than the error and is not contained in it.

The rule is grounded in the two shapes recorded in
[Input inventory](provider-error-recovery-02.md#input-inventory): the overloaded
pair is text-identical, and
the gateway 500 pair is a strict substring. Both satisfy containment. The
reported prose case does not.

An empty or whitespace-only normalized diagnostic never satisfies containment,
which matters because the empty string is otherwise contained in everything. No
minimum length is imposed beyond that: a string short enough to be incidentally
contained in an unrelated message would not classify at high confidence, so it
never reaches this rule.

**Where the diagnostic text is kept.** Containment needs both operands at
correlation time, and today only one survives: `promptAttemptEvidence` records
`providerDiagnosticCode` and `observeProviderDiagnostic` drops its `message`
argument after classifying it. So the evidence record gains one field beside the
code — the diagnostic's **normalized** text — with these rules:

- **Written** in `observeProviderDiagnostic`, in the same guarded assignment
  that records `providerDiagnosticCode`, so the two are never separately
  present. Normalization happens at write time for the diagnostic and at compare
  time for the terminal message: the diagnostic is stored once and compared
  many times, the terminal message arrives once, and normalizing the stored copy
  keeps the record small and the comparison total.
- **Cleared** with `providerDiagnosticCode`, on the same `output` branch of
  `observePromptAttempt` and in the same critical section. Clearing one and not
  the other would leave a half-record that either authorizes on a stale text or
  fails containment for a code that was legitimately re-recorded.
- **Not overwritten** by a second marked chunk in the same generation, matching
  the code's own rule above: the first recorded pair stands, so a gateway cannot
  retry its way into a match by emitting a better-shaped diagnostic second.
- **Not persisted and not published.** It is per-attempt evidence with the same
  lifetime as the code, and it never reaches a message row or an event payload.

An empty stored text can therefore only mean "no diagnostic recorded", which is
the same thing the zero code means, and both fail containment for the same
reason.

## Allowlisted prompt-error metadata

`providerErrorFromACPPrompt` projects a sanitised message from a terminal
`acp.RequestError`. Only explicit scalar fields are projected; raw data stays local.

| Field | Source | Rule |
| --- | --- | --- |
| `rpc_code` | `RequestError.Code` | Carried verbatim. JSON-RPC forbids `0`, so `0` means absent. |
| `error_kind` | `RequestError.Data["errorKind"]` | Accepted only when `Data` is a map and the value is a string of at most 64 bytes matching `[A-Za-z0-9_.-]+`. Anything else is dropped. |
| `provider_id` | the adapter's negotiated agent id | Never parsed out of the error text. |
| `model_id` | the session's settled model id | Omitted when no model is settled. |
| `http_status` | `Data["statusCode"]`, when explicitly supplied | Integral HTTP error status, 400 through 599; absent/invalid is omitted. |
| `provider_code` | `Data["errorCode"]`, when explicitly supplied | Same bounded scalar allowlist as `error_kind`; opaque, never inferred from prose or a body. |

**Settled model.** A session's model is settled once the adapter has emitted a
session-configuration or model event carrying a non-empty current model id for
that session — the value produced by `currentModelFromConfig` or by the
session's `CurrentModelID`, whichever the adapter last published. Before that,
and for an agent that never surfaces a model id, no model is settled and
`model_id` is omitted. The definition is observable rather than internal
because an omitted `modelId` in a fixture is an assertion of absence.

**Wire compatibility.** `streams.ProviderError` carries the optional scalar
fields with `omitempty`. `0` means absent for numeric status/RPC code, and an
empty string means absent for kind/provider code. `ProviderError.Valid()` is
unchanged: it requires `Source`, `Message`, and `OccurredAt`. New metadata is
not required for old agentctl versions or message-only errors.

**Contention on the settled model.** A session-configuration or model event can
land while a terminal error is being projected. The rule is last-published-wins,
read once: the projection reads the adapter's current model id under the
adapter's existing lock at the moment it is built, and a model event that
arrives afterwards does not retroactively add `model_id` to an already-built
projection. No new synchronization is introduced and no ordering is imposed
between the two, because `model_id` is descriptive metadata that authorizes
nothing in this version — a projection that misses a model settled in the same
microsecond is a slightly thinner log line, not a wrong decision. This is also
why a fixture's `model_settled` frame is ordered strictly before its
`prompt_error` frame rather than raced against it.

Raw `RequestError.Data` never crosses the boundary. Only the exact scalar
keys `errorKind`, `statusCode`, and `errorCode` are read. These are optional,
adapter-defined metadata, not fields guaranteed by ACP or every OpenCode
version. Headers, bodies, prompts, arbitrary nested data, and credentials are
not inspected or transported. Missing data stays unknown.

**Call site and merge order.** The merge happens in `ProviderErrorFromError`,
which is already the ordered extractor chain: a correlated stderr
`providerPromptError`, then `providerErrorFromACPActionURL`, then
`providerErrorFromACPPrompt`. Today those are three mutually exclusive early
returns; they become compute-then-merge. The allowlisted metadata is derived
once from the terminal `acp.RequestError` and merged onto whichever projection
won, filling only fields that projection left empty, so a richer
provider-specific extractor is never overwritten by the generic one. When the
underlying error is not an `acp.RequestError` at all, there is nothing to
derive and the winning projection is returned unchanged. Because
`provider_id` and `model_id` are adapter state rather than error state, the
merge needs adapter context: `ProviderErrorFromError` takes it as an explicit
argument rather than reaching for a package-level value. The Cursor and Codex
paths in `adapter_prompt.go` return before reaching this chain and are
unchanged; they carry their own provider-specific projections and this design
does not add metadata to them.

**Structured normalization.** Existing normalized `routingerr.Error` values
take precedence without mutation. Otherwise provider HTTP statuses precede
message rules. A valid but unmapped HTTP error remains unknown; prose cannot
relabel it as authentication. ACP's documented authentication-required code
`-32000` is distinct from HTTP status and generic JSON-RPC internal errors.
Known typed kinds are interpreted only in their adapter namespace; generic
`AI_APICallError`, `APIError`, or internal errors carry no authentication
meaning. Opaque provider codes are retained without an unverified mapping.
Absent or non-specific structured signals retain the existing text catalogue.

Kanban, Office, retained-turn and diagnostic-correlation consumers use the same
safe projection and central classifier. The existing retry/fallback policy,
execution/generation fences, diagnostic text matching, and output/effect guards
remain authoritative. Metadata does not bypass them or repair old attempts.

Manual ACP runtime preservation follows the separate
[response-provenance continuity contract](acp-prompt-error-continuity.md).
Structured classification supplies diagnostics and supported automatic-recovery
or capacity-continuation evidence; it does not replace the remote-response,
current-turn, connection, cancellation, or effect gates.

## Failure modes

- Non-specific metadata and an unclassifiable message stay unknown; metadata
  alone does not establish safe replay or authenticate an account.
- The marker is absent from a skewed remote: manual recovery, as above.
- The terminal message classifies to nothing because the signature lives only
  in `RequestError.Data`: the projection carries whatever allowlisted metadata
  it derived, the failure is presented as terminal, and manual recovery is
  exposed. ACP peer-disconnect is the worked example, where `Message` is
  `Internal error` and `peer disconnected before response` appears only in
  `Data`, so `acp.transport_lost.v1` does not fire on this surface. The rule
  itself is unchanged. It still fires on every other surface, and on a generic
  prompt-error projection too whenever the projected `Message` itself carries
  the signature; what this surface loses is only the case where the signature
  never leaves `Data`. Its doc comment records that narrow exclusion rather
  than its pattern changing, and stating it more broadly than that would be
  false. The requirement's `## Out of scope` records this as an accepted
  trade-off rather than a defect, and `.24` is the criterion that observes it.
- A diagnostic classifies to the terminal code but is not contained in the
  terminal message: the fence holds and manual recovery is exposed. This is the
  `prose-matched` case, and it is the one the current code gets wrong.

## Scenarios

- **GIVEN** a TeamClaude session emits `API Error: 500 Internal server error.`
  as an `agent_message_chunk` and then returns `-32603` with
  `data.errorKind = server_error`, **WHEN** no other output or tool activity
  occurred in that generation, **THEN** the transcript keeps the chunk, the
  projection carries `rpc_code -32603` and `error_kind server_error`, the chunk
  text is contained in the terminal message, and the attempt is pre-result safe.
- **GIVEN** the same diagnostic followed by a terminal error classifying to a
  different code, **THEN** the output fence is retained and manual recovery is
  exposed.
- **GIVEN** the same diagnostic followed by ordinary assistant text before the
  terminal error, **THEN** the recorded diagnostic code is cleared and the
  attempt is not pre-result safe.
- **GIVEN** the diagnostic notification is still queued when `session/prompt`
  returns its error, **THEN** the diagnostic chunk still reaches the event
  stream before the terminal failure event.
- **GIVEN** an assistant chunk reading
  `I ran the build and the upstream returned 529 because the provider is
  overloaded; retrying now.` as the generation's first chunk, **AND** a
  terminal failure reading
  `API Error: Repeated 529 Overloaded errors. The API is at capacity.`,
  **WHEN** both classify to `provider_overloaded`, **THEN** the chunk text is
  not contained in the terminal message, the output fence is retained, and the
  attempt is not pre-result safe.
- **GIVEN** that same prose chunk followed by a genuine tool call and then the
  matching terminal failure, **THEN** the effect fence fails the attempt even
  though the recorded diagnostic code was never cleared.
- **GIVEN** a terminal `acp.RequestError` whose `Data` is the string
  `"unavailable"`, **THEN** the projection carries `rpc_code` and no
  `error_kind`, and no part of `Data` appears in the message.
- **GIVEN** a message chunk arrives from an agentctl build that does not send
  `provider_diagnostic_candidate`, **THEN** it counts as ordinary output and
  automatic recovery does not start.
- **GIVEN** a terminal `acp.RequestError` whose `Message` is `Internal error`
  and whose `Data` is the map `{"error": "peer disconnected before response"}`,
  **WHEN** no preceding stderr or message chunk carried that text, **THEN** the
  projection's message is `Internal error`, no part of `Data` appears in it,
  the failure does not classify as transient, no automatic retry starts, and
  manual recovery is exposed. Only the first two outcomes are observable at the
  layers AC `.19` assigns; the recovery outcomes are observed end to end under
  AC `.24`, because the replay matrix's case enumeration in
  [Part 2](provider-error-recovery-02.md#replay-fixture-matrix) is closed and
  has no cell for a terminal error with no preceding diagnostic.

## Out of scope

Carried from the requirement's `## Out of scope` and owned by this part:
interpretation of unrecognized `errorKind` or JSON-RPC codes, tightening the
overloaded signature, UI rendering of the marker, retry policy changes, and the
remaining gateway usage adapters. Fixture and capture exclusions live in
[Part 2](provider-error-recovery-02.md#out-of-scope).

One further exclusion belongs to this part: extending the clearing rule so tool
activity clears the recorded diagnostic code. The effect fence already fails
such an attempt, so the change would alter a mechanism without altering an
outcome; [Marker propagation](#marker-propagation) records why.

## Implementation Plans

The transcript/evidence separation repair is tracked in
[Provider diagnostic message continuity](../../../plans/provider-diagnostic-message-continuity/plan.md).
