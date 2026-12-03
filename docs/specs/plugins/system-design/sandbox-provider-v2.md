---
status: draft
system: plugins
created: 2026-10-30
requirements:
  - REQ-PLUGINS-SANDBOX-001
  - REQ-PLUGINS-SANDBOX-002
---

# Sandbox provider wire contract

## SDK boundary

The optional `SandboxProviderPlugin` adds six RPCs for provider description,
policy compilation, approval normalization, status normalization, report
reading, and revision proposals. Existing plugin implementations inherit the
unimplemented replies through the SDK. Agents owns launch and operator decisions.

Plugin authors use the standalone `github.com/kdlbs/kandev/pluginsdk` module.
The SDK release, managed manifest API, sandbox protocol major, policy schema,
and runtime version are separate compatibility axes.

## Wire compatibility

Both protocol majors use the same service and RPC names. Major 1 uses the
original field shapes. Major 2 adds typed operations, evidence, and report
fields without changing legacy field numbers. A host must select the declared
protocol major and reject incompatible payloads. Version 2 of the protocol can
carry a schema 1 policy with its original semantics.

The wire messages carry versioned data. The host owns authentication, checks
policy and process identity, and decides whether to dispatch an operation.
No provider reply grants authority or establishes current confinement on its
own. Support for a message shape does not enable its corresponding operation.

## Host dispatch

A manifest declares a sandbox provider identity and protocol major under the
optional sandbox capability. Core admits provider calls only when sandbox
dispatch is enabled. It pins the admitted installation and protocol to the
operation. Disable, removal, upgrade, and restart cancel in-flight calls.

Validate bounded messages and relative artifact descriptors before handing
responses to the runtime. Load executable bytes only from the verified plugin
package and match the requested digest. Host dispatch can be tested using two
fixture identities without running a production sandbox.

## Verification

Regenerate bindings from the checked-in schemas. Test legacy plugin replies,
major 2 field identities, and service declarations. Build the packaged SDK in
an isolated consumer without a backend dependency.
