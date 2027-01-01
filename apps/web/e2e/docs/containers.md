# Container and Kubernetes projects

### `containers` — **Docker required**

**This is the "real-infra heavyweight" project.** Despite the name, it covers **more than just the Docker executor** — it's where any test that needs Docker on the host as a runtime lives:

- **Docker executor tests** (`tests/docker/*.spec.ts`) — verify kandev launches real `kandev-agent:e2e` containers, recovers them across backend restarts, cleans them up on archive/delete, etc.
- **SSH executor tests** (`tests/ssh/*.spec.ts`) — verify kandev SSHes into a real `kandev-sshd:e2e` container, uploads agentctl, runs an agent end-to-end, recovers across backend restarts, etc. The SSH executor's _remote target_ is a Docker container in tests, even though the SSH connection itself is a real SSH connection.
- **Kubernetes executor tests** (`tests/kubernetes/*.spec.ts`) — create a disposable Kind cluster, launch real agent Pods through kubeconfig and in-cluster authentication, and exercise reconnect, restart, storage, ownership, and causal failure behavior.

This project:

- **Skips entirely** when no Docker daemon is reachable. Contributors without Docker can still run `chromium` + `mobile-chrome`.
- **Builds container images on demand.** First run builds `kandev-agent:e2e` (slim Node base + git), `kandev-sshd:e2e` (Alpine + openssh-server + git + pre-baked mock-agent), and a Kubernetes runtime/backend image derived from its pinned CI runtime base. Subsequent runs hit Docker's layer cache.
- **Has a longer per-test timeout** (180s vs 60s) because container starts + agent setup are slow.

How to run it locally (requires Docker running):

```sh
KANDEV_E2E_CONTAINERS=1 pnpm e2e:raw --project=containers
```

Or a single spec:

```sh
KANDEV_E2E_CONTAINERS=1 pnpm e2e:raw --project=containers tests/ssh/launch-task.spec.ts
```

Run the Kind coverage through the managed runner so backend/web artifacts and
Linux helpers are built before the cluster starts:

```sh
KANDEV_E2E_CONTAINERS=1 pnpm e2e:run --host --project containers tests/kubernetes
```

Host mode is required because Kind creates sibling Docker containers through
the host daemon; the E2E runner's own Docker mode does not expose that daemon.

The full lifecycle fixture pins Kind `v0.32.0`, kubectl/Kubernetes `v1.36.1`, and
`kindest/node:v1.36.1@sha256:3489c7674813ba5d8b1a9977baea8a6e553784dab7b84759d1014dbd78f7ebd5`.
On Linux x64 it downloads Kind and kubectl into the worker's disposable
temporary directory and verifies their SHA-256 checksums. To use already
verified binaries, set `KANDEV_E2E_KIND_BIN` and `KANDEV_E2E_KUBECTL_BIN` to
absolute paths. `KANDEV_E2E_KIND_CLUSTER_NAME` may set an exact cluster name;
otherwise every worker generates a unique one.

Cleanup is deliberately narrow: each worker deletes only its named Kind
cluster, and per-test cleanup operates only inside that cluster's dedicated
`kandev-e2e-workloads` namespace. The fixture performs cleanup on success,
failure, and setup errors; CI repeats the exact-name `kind delete cluster` in
an `always()` step. It never sweeps unrelated host clusters or namespaces.

Until timing history exists for a new Kubernetes test, the duration-aware
shard planner budgets 180 seconds per test (instead of the generic 20-second
container fallback) so the Kind file lands on an appropriately sized shard.

### `kubernetes-compat` — **Docker required, API-only**

This separate project runs one small real-cluster smoke rather than duplicating
the 12-case browser lifecycle suite. It proves Kubernetes discovery, Pod-template
admission, exec and port-forward transport, a real task launch, and an agentctl
message round-trip. It does not request Playwright's Page or browser fixtures.

CI runs it against the supported boundary matrix with Kind `v0.32.0`:

- Kubernetes/kubectl `v1.34.8`, node
  `kindest/node:v1.34.8@sha256:02722c2dedddcfc00febf5d27fbeb9b7b2c14294c82109ff4a85d89ac9ba3256`,
  kubectl amd64 SHA-256
  `f6249132865c13abe3c9dd5038f5da65849cb86eee1608c001831504e481aa8c`.
- Kubernetes/kubectl `v1.36.1`, node
  `kindest/node:v1.36.1@sha256:3489c7674813ba5d8b1a9977baea8a6e553784dab7b84759d1014dbd78f7ebd5`,
  kubectl amd64 SHA-256
  `629d3f410e09bf49b64ae7079f7f0bda1191efed311f7d37fdbab0ad5b0ec2b7`.

Select the server pin with `KANDEV_E2E_KUBERNETES_VERSION` and pass the matching
verified kubectl binary. For example:

```sh
KANDEV_E2E_KUBERNETES_VERSION=v1.34.8 \
KANDEV_E2E_KUBECTL_BIN=/path/to/kubectl-v1.34.8 \
KANDEV_E2E_CONTAINERS=1 \
pnpm e2e:run --host --project kubernetes-compat tests/kubernetes-compat
```

The fixture application image uses the immutable `KUBERNETES_E2E_BASE_IMAGE`
pin from `kubernetes-pins.ts`. CI pre-pulls this prebuilt GHCR runtime image
with bounded retries. The per-run image build only copies the current backend
and web artifacts, so it does not contact an Ubuntu package mirror.

The compatibility fixture uses the same exact-name ownership marker, narrow
teardown, foreign-image refusal, and credential-redacted diagnostics as the full
suite. Unsupported version selectors fail before provisioning.

The compatibility runtime image is the immutable `kandev-ci:runtime-latest`
image used by CI. It includes the lifecycle tools required by the backend, so
the fixture does not resolve Ubuntu packages during every matrix job.

### Remote-executor fixture contracts

Host-only `file://` fixtures are not reachable from an SSH or Docker target. Use a disposable provider-shaped HTTP Git fixture with a target-side URL rewrite; if the spec also uses host-local `GitHelper` or LSP paths, materialize a local clone at the expected temporary path. Verify both the remote checkout and every host-local fixture consumer.

### Why "containers" instead of "docker"?

This project used to be named `docker`. It was renamed to `containers` once SSH e2e tests joined it — calling it `docker` was misleading because SSH tests have nothing to do with the Docker _executor_; they just happen to use Docker as the runtime that hosts the sshd target.

`KANDEV_E2E_DOCKER=1` is still honored as a deprecated alias for `KANDEV_E2E_CONTAINERS=1` for one release. Local scripts and stale CI configs won't break, but new code should use the new name.
