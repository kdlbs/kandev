---
status: current
system: platform
requirements:
  - REQ-PLATFORM-REMOTE-METRICS-001
---

# Remote session metrics design

## Purpose and boundaries

Platform owns the shared sampler and connection interest under [ADR 0017](../../../decisions/0017-resource-metrics-sampling.md). The [selected-task metrics decision](../../../decisions/2026-12-18-selected-task-system-metrics.md) changes the built-in host-only presentation while retaining ADR 0017's sampling and collection contracts. The [status surface](../../ui/system-design/app-status-bar.md) owns responsive rendering and subscription lifetime.

## Requirement mapping

| Requirement | Design section |
| --- | --- |
| REQ-PLATFORM-REMOTE-METRICS-001 | Control flow and failure handling |

## Components and responsibilities

Reuse lifecycleMetricProvider.MetricExecutions, the authenticated agentctl SystemMetrics client and Service.collectExecutions. Sprites qualifies through IsContainerized. The existing global collect_execution flag defaults off. Clarify the Appearance toggle description to mention selected-task display alongside plugins in every locale.

## Data and contracts

Use system.metrics.updated via the existing store. Include the effective collect_execution boolean as an optional snapshot field so clients can distinguish off from waiting. Older snapshots with no flag require positive execution evidence. showInTopbar controls the status bar item only. Match exactly one execution source by task_id, session_id and source id equal to the current agent_execution_id, rejecting conflicting observed runtime. Use an accessible cloud icon alone for remote sources. Never infer identity from a label. Use enabled samples including cpu_percent and memory_percent, respecting their order and availability. The Linux collector reads CPU from /proc/stat and memory from bounded cgroup usage or /proc/meminfo. Describe readings as visible to the remote environment, potentially shared, without claims of quota or process attribution. Treat the first CPU interval as warming up.

## Control flow and failure handling

Keep useSystemMetricsSubscription in StatusSurfaceMetrics with its existing gates. Select the backend for no task or a known host task. Resolve the selected task and its active session from shared context. Reject a lingering session belonging to another task. With unresolved context hide readings until classified. For a remote task render the cloud immediately and reserve metric positions using placeholders. Apply the same source to all icons, meters, tooltips and accessible labels. No provider text or Details action. Leave chat recovery controls independent. Phone Status releases its interest on close.

ExecutorEnvironmentDisclosure shares the selector and snapshot for the selected execution. While open, use the same reference-counted subscription for a remote selection, regardless of the metrics display preference. Do not subscribe for a host selection. Release on close. Preserve a single stream when both surfaces are open. Render enabled CPU, memory and disk as localized labels, percentages and horizontal meters between session facts and machine specifications. Use the remote root filesystem sample (disk_percent for /), without implying a provider quota. Wrap on narrow phones. When collection is off, replace the readings with a notice that links to the resource metrics setting. Missing samples use placeholders with no filled meter. The status bar density limit applies only to the bar.

Invalidate on identity change, disconnect or missing match. Reject out-of-order snapshots and expire after two advertised intervals even without another update. Require fresh data after reconnect. Keep the cloud with dashes for missing, invalid or disabled remote samples. Explain the reason in accessible text and existing tooltips. Preserve valid zero. Sampling never changes recovery state.

## Machine specifications

Extend the authenticated agentctl metrics response with optional machine fields. Read Linux architecture from uname, processor name and family from bounded /proc/cpuinfo fields, and OS display name from /etc/os-release as inert text. Cache static facts only for the helper lifetime. Report effective logical CPUs from process affinity, and label a tighter finite cgroup CPU quota separately in CPU equivalents. Do not infer dedicated physical cores or claim that /proc/stat measures quota saturation. Unknown topology and missing family on ARM are valid. Other operating systems and older agents may return partial or absent fields.

Preserve used and total bytes from the same sample that produces each percentage. Prefer finite applicable cgroup memory limits and current usage, otherwise use MemTotal and MemAvailable as in collector_linux.go. Reuse DiskCapacity for / with the existing timeout. The disk value describes the mounted filesystem. Never infer plan quotas. Send numeric bytes and localize binary units at render time. Preserve percentage-only samples from legacy helpers. Do not derive byte counts from rounded percentages.

Keep processor and OS metadata out of the global metrics broadcast. Expose those fields through the authorized live task environment response for a matching session and execution, reusing the last successful remote sample. Match its identity and freshness before combining with usage. Clear on replacement or expiry. Do not start an executor or add a polling loop. Keep missing data independent of sandbox health. Respect the collection gate.

On desktop and phone, follow the environment header with connectivity and recovery, then resource usage, then processor, architecture and OS. Keep Reset at the bottom. Use three stacked meter rows with capacity beside each label. Keep the compact status item unchanged. Bound popover height to the viewport with a single scrolling region. Preserve the touch sheet safe area, readable labels and reachable actions at zoom.

## Persistence, security and observability

Reuse existing settings and ephemeral snapshots. No persisted history. [Session resources](session-resources.md) owns browser trends and separate scoped reads. Its temporary leases cannot populate disabled status readings. Restrict display to the authorized session and existing subscriber delivery. Never expose raw errors or add IDs as metric labels. Verify subscribe and unsubscribe frames and distinct source values in controlled fixtures.
