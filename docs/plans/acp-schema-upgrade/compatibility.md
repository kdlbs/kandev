# Compatibility baseline and adoption gates

[Order 18](task-18-compatibility.md) establishes the reference before the first consumer upgrade. [Order 10](task-10-qualification.md) tracks actual provider evidence. Test the fork in place. Do not rebase onto the Coder SDK.

## Corpus

Record the current fork pin `6e5770a2bfe2`, Kandev source revision, provider or synthetic dialect, protocol, schema and fixture IDs. Use deterministic synthetic inputs and reviewed sanitized repository fixtures. The local raw logs observed during this audit only represented Claude, Codex and OpenCode. They may inform shapes. Never copy logs, private prompts, titles, IDs, paths, credentials or account data into fixtures or CI artifacts. Generate oversized frames in memory. CI requires no network agent launch.

- Exercise negotiation through the real launch decision, including new, prepared and promoted sessions, explicit v1 selection, old initialize envelopes, invalid responses and strict v2 success. Cover ineligible runtime, passthrough and authorization paths.
- Include new, load, resume, fork, list, close, delete, config, model and mode requests where supported. Verify unsupported operations remain unsent. Include missing, null, empty, legacy and unknown values.
- Inventory every session update discriminator in the pinned v1 stable, v1 draft and v2 Preview schemas and the SDK dispatchers. Include mixed chunk boundaries, tool references, plan removal, old file plans, nested sessions, replay and unknown variants. New tags need fixtures showing both old and candidate behavior.
- Cover prompt replies, stop reasons, typed errors, result metadata, legacy usage and model fields, permissions, optional elicitation and cancellation, raw callbacks, vendor requests and notifications. Include Auggie top-level models and session/set_model, Cursor cursor/task, auth advisories and Copilot opt-ins.
- Replay through both adapters and scripted stdio processes. Snapshot ordered normalized events, capability decisions, outbound frames, errors and terminal outcomes. Canonicalize maps, times and generated IDs only. Preserve relationships, tag presence, nulls, numeric precision, message order, redaction and request direction. Test ledger effects separately with order 17.

## Recorded baseline

`apps/backend/internal/agentctl/server/adapter/transport/compatibility` replays 22 v1 and 10 v2 scripted sessions through both adapters. It compares outbound frames, events and call results, and uses no SDK types, so the same test runs on any pin.

| Item | Value |
| --- | --- |
| Kandev source | `d21a0236f1` |
| SDK pin | `6e5770a2bfe2` |
| `baseline.json` SHA-256 | `2dca3dde2cf4e5d8597d55b89447e8697711e272bf0ffc9b85a6164e5eb9462d` |
| `corpus.json` SHA-256 | `be1bb89488c0d9907519cde43ea69396ac3b5db8590bc3654b7a543719c04976` |

Only the working directory and error times are replaced before comparison. Never record `baseline.json` again. `approved.json` holds the full new output for each intended difference:

| Fixture | Order | Change |
| --- | --- | --- |
| `v1-messages` | main #6448 | Assistant image blocks are prepared for delivery; the fixture's placeholder bytes are not a decodable image, so the block becomes unavailable. |
| `v1-usage-grok` | 17 | Cached input leaves ordinary input, and reasoning becomes a detail of output. |
| `v1-usage-antigravity` | 17 | Reasoning becomes a detail of output. |
| `v2-session-state` | 02, 09, 11 | The title, context state and cumulative USD cost are now forwarded. |

The corpus covers the adapters. Launch negotiation and the v1 fallback process stay with the lifecycle and process tests.

## Operator controls

Set a variable to `1` in the environment of `agentctl` to disable a feature. A local installation passes the backend environment on. Add an agent suffix to limit it to one agent, for example `_CLAUDE_ACP`. The variables are read from the `agentctl` process itself, so recreate `agentctl` with the new value. Restarting only the agent subprocess changes nothing.

| Variable | Disables |
| --- | --- |
| `KANDEV_DISABLE_ACP_V2_TOKEN_USAGE` | Per-call token reports. Reported USD and context stay. |
| `KANDEV_DISABLE_ACP_NATIVE_TASK_TITLE` | Naming a task from the agent's own title. The title tool stays. |

## Fork checklist

For [03](task-03-v1-generator.md) and [05](task-05-preview-wire.md) report one result per row. Run the SDK suite, generator tests and the group C and H Kandev checks. The numbers follow [FORK.md at the baseline](https://github.com/kdlbs/acp-go-sdk/blob/6e5770a2bfe2/FORK.md). SDK changes to any row must update FORK.md in the same PR.

| Section | Required behavior and regression evidence |
| --- | --- |
| 1 | Cursor cursor/task reaches only the inbound client request handler. Known methods stay typed. Agent-side and ordinary outbound extension validation retain underscore rules. Preserve raw session/update interception before union decoding. |
| 2 | Decode LegacyModels on new, load, resume and fork. Verify legacy session/set_model sends the expected request for Auggie. Keep existing aliases, terminal and message identifiers and delete types. |
| 3 | Force count overflow on both connection roles. Assert ErrNotificationQueueOverflow, prompt failure and bounded shutdown. |
| 4 | Test WithMaxQueuedNotificationBytes in Kandev with a blocked handler. Confirm pause, drain, oversized-alone admission, zero default and close. Check InboundMessageBytes counts encoded params through the client handoff. Count overflow remains independent. |
| 5 | Verify large frames above 10 MiB through the 64 MiB limit, rejection above the limit, and errors.Is with ErrPeerDisconnected at the consumer. Distinguish cancellation and timeout. |
| 6 | IsRemoteResponse is true only for correlated error-only replies. Local, unmatched and contradictory results cannot forge it. Check serialization and Kandev prompt failure classification. |
| 7 | Regeneration preserves known-method dispatch, legacy fields including both usage fields, optional ClientElicitation, deprecated aliases, constructors and request-scoped MCP. Compile old consumers and examples. TestGenerator_ForkCompatibility asserts names, types and JSON tags. |
| 8 | Exercise HandleExtensionNotification through the actual client for underscore methods and exact allowlisted names. Reject unrelated vendor names. Preserve advisory handling, typed dispatch precedence and request versus notification distinction. |
| 9 | Earlier notifications finish before their corresponding reply. Later ones do not delay it. Test nested calls, canonical cancellation IDs, cancellation bounds, ordering and distinct failure classes. |
| 10 | Verify strict v2 response parsing, exact numbers, safe diagnostics, callback cancellation, acknowledgement order, replay and EOF drain. Extend TestLegacyRestart to check errors.As for LegacyPeerError, old-process exit before a fresh v1 launch, new streams and leases, no duplicate prompt, no downgrade on ambiguity or transport failure. |
| 11 | Test bounded extension opt-in, deadline ownership, restore on failure, unsupported writers, synchronous write gate and final owner check. Retry only proven unsent requests. Test partial-write invalidation, late and malformed replies, handle closure and unblocking the reader before drain. Ordinary calls retain prior behavior. |

## Comparing pins

Keep the original goldens immutable. Backend CI must run the same suite on every SDK pin and ordinary adapter PR, including dependency-only changes. Record A and B on the old pin without overrides. Preserve the A manifest digest even when both groups are in the same PR. For local trials use an ephemeral Go workspace pointing to the SDK branch. Run the same compatibility command without GOWORK=off during that trial. Verify the resolved replacement with `go list -m -json github.com/coder/acp-go-sdk` from apps/backend. In C and H run CI against the pinned SDK branch commit without the workspace. Repeat full Kandev CI with GOWORK=off against the final merged revision after the tree check. Introduce a deliberate temporary mismatch once to verify failure. No recorded evidence means no compatibility claim.

The default diff allowance is empty. The following cases are candidates for explicit review, never a global permission to refresh snapshots. Before merge record the fixture ID, old and new result, owner order and review approval in the work order. Each later comparison applies only previously approved differences. Block any extra change, skipped discriminator or missing legacy output.

| Order | Only eligible change for review |
| --- | --- |
| 02 | Partial usage becomes deliverable. Group C may emit explicit clear state and one staged snapshot. Full counts remain equivalent. |
| 17 | Only reproduced Grok cache and Antigravity reasoning overcounts change. Preserve OpenCode zero. |
| 11, 13, 14 | New usage, scoped model provenance and cost display for the specified fixtures. No duplicate spend. |
| 04, 06 and decoder in C | Newly recognized wire fields may round-trip. No unsolicited methods, optional feature activation or missing legacy accounting. |
| 07–09, 15–16 | Only capability-qualified probe, settings, explicit rename, owner title and instruction-routing cases may change. Old peers retain their compatibility path. |

## Schema and API review

For each schema change compare old and new JSON artifacts by definition and discriminator. Follow references and compositions. Include primitive types, enum domains, required properties, nullability, constraints, defaults and object versus array shapes. Review changes even when names survive. Save a concise summary with the generator evidence.

Compare exported Go packages at the prior merged fork revision and candidate with the same Go version and build tags. Use a Go API diff tool or a go/types comparison over both root and experimental/v2. Include constants, aliases, method sets, struct fields, optional interfaces, constructors and generated variant names. Check JSON tags separately. Compile Kandev against both revisions with the corresponding minimal source migration. Document intentional Preview breaks such as Optional counts. Unexplained API losses block merge.
