---
status: draft
system: executors
requirements:
  - REQ-EXECUTORS-CLOUDFLARE-001
  - REQ-EXECUTORS-CLOUDFLARE-002
---

# Cloudflare Sandbox provider

The [requirements](../requirements/cloudflare-sandbox.md) extend the
[remote executor design](remote-executor-plugins.md) for a single vendor.
The [provider boundary decision](../../../decisions/2026-09-26-remote-executor-plugin-boundary.md)
keeps the plugin, its Worker and its deployment instructions in
[kdlbs/kandev-plugin-cloudflare](https://github.com/kdlbs/kandev-plugin-cloudflare).
Kandev retains authorization, inventory, runtime selection, workspace setup and agent sessions.

## Installation and profiles

REQ-EXECUTORS-CLOUDFLARE-001 uses the existing binary plugin loader.
Use manifest API 2, ID `kandev-plugin-cloudflare`, provider key `sandbox`,
contract version 1 and state version 1. Declare only the executor provider capability.
Implement all seven operations of
[`pluginsdk.ExecutorProviderPlugin`](../../../../pluginsdk/executor_provider.go).
Remove the demo UI bundle and handlers from the package. A template installation
has an unrelated ID. Leave its data untouched.

One installation targets one operator-controlled [Cloudflare Worker](https://developers.cloudflare.com/sandbox/).
The operator deploys the supplied Worker and Linux image separately.
Use plugin settings `worker_url` and secret `worker_token` via `Host.GetConfig`.
Attach, inspection, connection and destruction requests carry no profile secrets in
[the wire contract](../../../../pluginsdk/proto/kandev/plugin/v1/plugin.proto).
The token authenticates only to this Worker. Use a matching Worker secret.
Give the plugin no Cloudflare account credentials.

Accept only a public HTTPS origin with verified TLS, no credentials, query, fragment or extra path.
Validate resolved addresses at connection time, reject redirects and limit response sizes and deadlines.
Require a fresh token when changing origins to avoid forwarding the previous token.
Bind existing resources to the original deployment. Document credential rotation at the same origin
and require cleanup before switching deployments. Treat mismatches as unavailable.

`ValidateExecutorProfile` verifies the mandatory integer `lifetime_minutes` (1 through 360)
and calls an authenticated Worker compatibility check without starting compute.
Repeat checks before allocation. The proposed six-hour cap limits requested usage.
It is an application policy independent of provider inactivity.
Return field errors for invalid values and sanitized provider errors for setup failures.

Use Settings > Plugins for Worker settings. Use Settings > Executors for profiles.
Reuse `PluginExecutorProfileFields`, the existing name and retention group,
save behavior and task picker. Use provider message references with descriptive fallback
text where supported. Preserve the host's translated availability and error states.
Keep the existing single-column phone settings page, touch picker and status drawer.
See the [delivery previews](../../../plans/cloudflare-sandbox/plan.md#ascii-ui-preview).

## Operation identity and launch

REQ-EXECUTORS-CLOUDFLARE-002 uses the [Durable Object container API](https://developers.cloudflare.com/containers/api/durable-object-container/).
Use a private versioned Worker protocol with a fixed set of operations.
Authenticate before selecting a resource. Do not expose a generic command or proxy endpoint.

1. For `ProvisionExecutorEnvironment`, derive an opaque operation key from the installation,
   provider, environment and original operation ID. Use a canonical encoding and SHA-256.
   Serialize admission in the named Durable Object. Persist the input digest, ownership generation,
   original runtime identity, random resource handle, phase and fixed UTC deadline before starting compute.
   Reject conflicting inputs. Coalesce identical requests without a second start.
2. Schedule expiry before allocation. Start the fixed Linux amd64 image only on first admission.
   Include Git, shell, certificates and supported agent prerequisites. Enable outbound connectivity
   for Kandev, source control and the selected agent. Verify the advertised API endpoint is reachable.
   Return a bounded descriptor with platform `linux-amd64`, handle and RFC 3339 expiry.
   Close the state schema over required string fields `operation_key` and `deployment_id`.
   Advertise terminal, files, Git and reattach. Disable preview and embedded editor.
3. Call `CheckpointExecutorResource` before artifact transfer. Stop on rejection.
   Use the original callback context for all stages. Read `agentctl` through
   `ReadExecutorRuntimeArtifact` and transfer ordered, bounded chunks into a private
   [staging file](https://developers.cloudflare.com/sandbox/files/manage-files/).
   Verify byte count and SHA-256 on both sides before an atomic install. Reject partial data.
4. Start one control server on the supplied `runtime_port` with `AGENTCTL_BOOTSTRAP_NONCE`
   in its process environment. Set `AGENTCTL_PORT` and `AGENTCTL_LISTEN_HOST` for the private container interface. Wait for readiness within the operation deadline.
   Report only supported progress stages via `ReportExecutorProgress`.
   Kandev authenticates the server and creates the session instance. Keep agent credentials
   and repository materialization in that host flow.

Cancellation ends only that caller's transfers and pending waits. Preserve the operation record for other
callers and recovery. An interrupted or uncertain start cannot authorize another start.
Return a known descriptor with any post-allocation failure so the host can roll back.
Preserve only provider operation facts in the Durable Object. Kandev owns cleanup claims and inventory.

## Transport, recovery and deletion

The remaining operations implement REQ-EXECUTORS-CLOUDFLARE-002.
Check the installation, deployment and resource handle against the original record.
Honor host ownership generations and reject stale mutations. Keep the original operation key
across a new execution that reuses the same environment.

- `ResolveExecutorConnection` accepts purpose `agentctl` and the requested control or instance port.
  Return the trusted HTTPS origin and a short-lived signed lease in `X-Kandev-Sandbox-Lease`
  for both HTTP and WebSocket traffic. Bind it to the resource, generation, port and deadline.
  Separate management calls from runtime traffic. Validate and strip the lease at the Worker.
  Preserve host authentication, path, query, streaming bodies and WebSocket upgrades through
  `getTcpPort(port).fetch`. Refresh without allocating. Deny expired access and close streams at expiry.
- `RecoverExecutorOperation` looks up the original operation without a handle.
  Return `found` for known allocations, including incomplete bootstrap. Return `absent` only after
  fencing late starts and confirming absence. Otherwise return `unknown`.
- `InspectExecutorEnvironment` checks the recorded container without starting it.
  `AttachExecutorEnvironment` requires the expected runtime identity, a matching live instance
  and an unexpired record. A timeout leaves the outcome unknown. A stopped container loses its disk.
- `DestroyExecutorEnvironment` requires the host cleanup claim and exact resource.
  Serialize against startup. Mark deletion before destruction, invalidate leases and verify absence
  before returning `confirmed_absent`. Retain a terminal record to reject late starts and make repeats safe.
  At the deadline the Worker independently blocks access and retries destruction until confirmed.

Restore the inactivity timeout after Durable Object restart. Use an alarm before inactivity
can interrupt admitted work, with the next wake no later than the absolute deadline.
Recheck the deadline on every operation. An ordinary agent stop leaves the sandbox billable
until cleanup, loss or expiry. [Cloudflare documents how instance lifetime affects files and processes](https://developers.cloudflare.com/sandbox/concepts/lifetime/).
Never extend the deadline on reconnect. Record stage, outcome and opaque IDs only.
Exclude headers, bootstrap data, raw provider errors and secrets from logs and persisted state.
