---
status: current
system: agents
requirements:
  - REQ-AGENTS-PI-REMOTE-AUTH-001
  - REQ-AGENTS-PI-REMOTE-AUTH-002
---

# Pi remote credentials system design

## Purpose and boundaries

`agents.PiACP` declares what Pi needs remotely through the existing
`RemoteAuth` and `PortableConfig` capabilities. Catalog building, the
Remote Credentials card, file transfer, JSON merging, secret resolution and
bundle upload are shared code used by every agent; this change adds no new
mechanism.

## Declarations

| Capability | Entry | Target |
|---|---|---|
| `RemoteAuth` files method | `.pi/agent/auth.json`, `merge_json_object` | `.pi/agent` |
| `RemoteAuth` env methods | `ANTHROPIC_API_KEY`, `OPENAI_API_KEY`, `GEMINI_API_KEY`, `OPENROUTER_API_KEY` | agent environment |
| `PortableConfig` bundle `pi.config` | `.pi/agent/settings.json`, `.pi/agent/models.json` | same paths |

The paths are the same on darwin, linux and windows because Pi resolves its
agent directory as `<home>/.pi/agent`. `PI_CODING_AGENT_DIR`, which moves that
directory, is not read: the host side and the remote side both use the
default.

The files method sets no label, so the card renders its translated
`executors:copyAuthFiles`. The bundle label is mapped by ID in
`portable-config-bundles.tsx` to `executors:portableConfigBundlePiConfig`.

## Container session directory

`PiACP.Runtime()` pairs `SessionDirTemplate` `{home}/.pi` with
`SessionDirTarget` `/root/.pi`, like every other agent that declares a
portable configuration bundle. Local Docker seeds `auth.json` and the selected
`pi.config` files into the per-instance session root and delivers them only
through the bind mount at that target. Remote Docker resolves the home from
the same target, creates the directory, and seeds credentials in managed mode.
In managed mode, both Docker executors copy credential files only when the
authorized profile selects them: disabling **Copy auth files**, including an
environment-secret-only selection, delivers only the selected bundle. A legacy
implicit-managed profile keeps automatic seeding. Executor mode on both Docker
executors delivers only the selected bundle.

## Credential precedence

Pi uses a stored `auth.json` credential before a provider's environment
variable, so a copied auth file wins over a selected secret for the same
provider. `models.json` can hold inline `apiKey` values; the bundle copies the
file as it is.

## Bundle lifecycle

Fresh provisioning and environment reset copy the `pi.config` files selected
for the launch. Remote Docker reads that selection from the authorized
executor profile config; the other remote executors read the resolved launch
metadata. On reconnect, Remote Docker refreshes only the helper binaries: it
does not re-seed credential files and does not refresh an existing instance's
environment. Kubernetes refreshes credentials and session environment values,
but it does not upload the bundle again. The session home can outlive an
agentctl instance, so a missing instance does not prove that the home is
fresh. This keeps remote edits to Pi settings and models across reconnects.

## SSH forwarding

The SSH executor forwards only `sshRemoteAgentCredentialEnvKeys` from the
resolved request environment, so a Pi env method works over SSH only when its
variable is in that list. `OPENROUTER_API_KEY` is added; the other three were
already present.

## Verification

`pi_acp_test.go` pins the declarations, the merge policy, the missing label
and the bundle's exclusion of `auth.json`.
`executor_ssh_pi_env_test.go` derives Pi's env variables from its declaration
and checks that SSH forwards each one. Kubernetes lifecycle tests cover fresh
bundle copy, warm-resume preservation, and credential merging through the
Kubernetes file uploader.
