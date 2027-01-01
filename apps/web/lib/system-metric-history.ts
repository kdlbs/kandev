import type { ResourceHistory } from "@/lib/types/session-resources";
import type { SystemMetricsSnapshot, SystemMetricsSource } from "@/lib/types/system";
import { parseStrictRfc3339Timestamp } from "@/lib/utils/strict-timestamp";

const RETENTION_MS = 15 * 60_000;
const CAPACITY = 900;
const SOURCE_LIMIT = 10;
const channels = { cpu: 0, memory: 1, read: 2, write: 3 } as const;

type Point = { time: number; value: number | null };

export type SampleValues = { cpu?: number; memory?: number; read?: number; write?: number };

/** `interval` is the delay until the next sample; a much later one is a gap. */
export type MetricsSample = SampleValues & { time: number; interval: number };
type StoredPoint = MetricsSample & { existing: boolean; gap: boolean };

function readHistory(history: ResourceHistory) {
  if (!history || !Array.isArray(history.samples)) return null;
  const points = history.samples
    .filter(
      (sample) =>
        sample &&
        typeof sample.time === "number" &&
        Number.isFinite(sample.time) &&
        sample.time > 0,
    )
    .map((sample) => ({
      time: sample.time,
      cpu: sample.cpu,
      memory: sample.memory,
      read: sample.read,
      write: sample.write,
    }));
  if (points.length === 0) return null;
  return {
    points,
    interval: Math.max(1, Number(history.interval_seconds) || 5) * 1000,
  };
}

/** Neighbors that were already stored keep the gap decided when they arrived. */
function isGap(previous: StoredPoint, point: StoredPoint) {
  if (previous.existing && point.existing) return point.gap;
  return point.time - previous.time > Math.max(previous.interval, point.interval) * 2;
}

class Samples {
  readonly times: Float64Array;
  readonly values: Float32Array;
  next = 0;
  count = 0;
  latest = Number.NEGATIVE_INFINITY;
  /** The delay the latest sample announced before the next one. */
  interval = 0;
  interrupted = false;

  constructor(readonly capacity = CAPACITY) {
    this.times = new Float64Array(capacity);
    this.values = new Float32Array(capacity * 4);
  }

  append({ time, interval, cpu, memory, read, write }: MetricsSample) {
    if (!Number.isFinite(time) || time <= 0 || time <= this.latest) return false;
    const gap = this.interrupted || time - this.latest > this.interval * 2;
    this.write(time, interval, { cpu, memory, read, write }, gap && this.count > 0);
    return true;
  }

  /** Adds older history without discarding live samples that arrived first. */
  mergeHistory(history: Array<{ time: number } & SampleValues>, interval: number) {
    const byTime = new Map<number, StoredPoint>();
    this.eachStored((point) => byTime.set(point.time, point));
    for (const sample of [...history].sort((a, b) => a.time - b.time)) {
      if (Number.isFinite(sample.time) && sample.time > 0 && !byTime.has(sample.time)) {
        byTime.set(sample.time, { ...sample, interval, existing: false, gap: false });
      }
    }
    const combined = [...byTime.values()].sort((a, b) => a.time - b.time);
    const kept = combined.length > this.capacity ? combined.slice(-this.capacity) : combined;
    this.reset();
    let previous: StoredPoint | undefined;
    for (const point of kept) {
      this.write(
        point.time,
        point.interval,
        point,
        previous !== undefined && isGap(previous, point),
      );
      previous = point;
    }
  }

  private write(time: number, interval: number, values: SampleValues, gap: boolean) {
    const index = this.next;
    this.times[index] = gap ? -time : time;
    const offset = index * 4;
    this.values[offset] = values.cpu ?? NaN;
    this.values[offset + 1] = values.memory ?? NaN;
    this.values[offset + 2] = values.read ?? NaN;
    this.values[offset + 3] = values.write ?? NaN;
    this.next = (this.next + 1) % this.capacity;
    this.count = Math.min(this.count + 1, this.capacity);
    this.latest = time;
    this.interval = interval;
    this.interrupted = false;
  }

  private eachStored(visit: (point: StoredPoint) => void) {
    for (let i = 0; i < this.count; i++) {
      const index = (this.next - this.count + i + this.capacity) % this.capacity;
      const recordedTime = this.times[index];
      const offset = index * 4;
      visit({
        time: Math.abs(recordedTime),
        interval: this.interval,
        existing: true,
        gap: recordedTime < 0,
        cpu: this.values[offset],
        memory: this.values[offset + 1],
        read: this.values[offset + 2],
        write: this.values[offset + 3],
      });
    }
  }

  private reset() {
    this.next = 0;
    this.count = 0;
    this.latest = Number.NEGATIVE_INFINITY;
    this.interval = 0;
    this.interrupted = false;
  }
}

export class MetricsHistory {
  private host?: Samples;
  private readonly sources = new Map<string, Samples>();
  private readonly sessionSources = new Map<string, Samples>();
  private readonly sessionExecutions = new Map<string, Set<string>>();

  private readonly details = new Map<string, Samples>();

  get allocatedBytes() {
    return (
      ((this.sources.size + this.sessionSources.size + Number(this.host !== undefined)) * CAPACITY +
        this.details.size * 60) *
      24
    );
  }

  append(source: string | null, sample: MetricsSample) {
    if (source === null) {
      this.host ??= new Samples();
      this.host.append(sample);
      return;
    }
    this.appendSource(this.sources, { limit: SOURCE_LIMIT, capacity: CAPACITY }, source, sample);
  }

  appendDetail(source: string, sample: MetricsSample) {
    this.appendSource(this.details, { limit: 2, capacity: 60 }, source, sample);
  }

  /** Seeds retained host readings before live samples; duplicates drop by time. */
  seedHost(history: ResourceHistory) {
    const parsed = readHistory(history);
    if (!parsed) return;
    this.host ??= new Samples();
    this.host.mergeHistory(parsed.points, parsed.interval);
  }

  /** Seeds retained session readings under their execution identity. */
  seedSession(sessionId: string, executionId: string, history: ResourceHistory) {
    const parsed = readHistory(history);
    if (!parsed) return;
    const key = sessionHistoryKey(sessionId, executionId);
    const samples = this.sessionSources.get(key) ?? new Samples();
    samples.mergeHistory(parsed.points, parsed.interval);
    this.sessionSources.set(key, samples);
    this.trackSessionExecution(sessionId, executionId);
  }

  /** Appends live readings and drops prior executions for that session. */
  appendSession(sessionId: string, executionId: string, sample: MetricsSample) {
    const key = sessionHistoryKey(sessionId, executionId);
    const samples = this.sessionSources.get(key) ?? new Samples();
    if (!samples.append(sample)) return;
    this.forgetOtherSessionExecutions(sessionId, executionId);
    this.sessionSources.set(key, samples);
    this.trackSessionExecution(sessionId, executionId);
  }

  private trackSessionExecution(sessionId: string, executionId: string) {
    const executions = this.sessionExecutions.get(sessionId) ?? new Set<string>();
    executions.add(executionId);
    this.sessionExecutions.set(sessionId, executions);
  }

  private forgetOtherSessionExecutions(sessionId: string, keepExecutionId: string) {
    const executions = this.sessionExecutions.get(sessionId);
    if (!executions) return;
    for (const executionId of executions) {
      if (executionId === keepExecutionId) continue;
      this.sessionSources.delete(sessionHistoryKey(sessionId, executionId));
      executions.delete(executionId);
    }
    if (executions.size === 0) this.sessionExecutions.delete(sessionId);
  }

  clearDetails() {
    this.details.clear();
  }

  private appendSource(
    target: Map<string, Samples>,
    { limit, capacity }: { limit: number; capacity: number },
    source: string,
    sample: MetricsSample,
  ) {
    const samples = target.get(source) ?? new Samples(capacity);
    if (!samples.append(sample)) return;
    target.delete(source);
    target.set(source, samples);
    if (target.size > limit) {
      const oldest = target.keys().next();
      if (!oldest.done) target.delete(oldest.value);
    }
  }

  recordMachine(snapshot: SystemMetricsSnapshot, selectedExecutionKey?: string) {
    for (const source of snapshot.sources) {
      const time = sampleTimestampMs(source, snapshot.timestamp);
      if (time === null) continue;
      const isHost = source.kind === "backend";
      let key: string | null = null;
      if (!isHost) {
        if (source.kind !== "execution" || !source.task_id || !source.session_id || !source.id)
          continue;
        key = machineHistoryKey(source.task_id, source.session_id, source.id);
        if (key !== selectedExecutionKey || snapshot.collect_execution === false) continue;
      }
      const value = (id: string) =>
        source.metrics.find((metric) => metric.id === id && metric.available)?.value;
      this.append(key, {
        time,
        interval: snapshot.interval_seconds * 1000,
        cpu: value("cpu_percent"),
        memory: value("memory_percent"),
      });
    }
  }

  disconnect() {
    if (this.host) this.host.interrupted = true;
    for (const samples of this.sources.values()) samples.interrupted = true;
    for (const samples of this.sessionSources.values()) samples.interrupted = true;
    for (const samples of this.details.values()) samples.interrupted = true;
  }

  forgetSession(sessionId: string) {
    const executions = this.sessionExecutions.get(sessionId);
    if (!executions) return;
    for (const executionId of executions) {
      this.sessionSources.delete(sessionHistoryKey(sessionId, executionId));
    }
    this.sessionExecutions.delete(sessionId);
  }

  clear() {
    this.host = undefined;
    this.sources.clear();
    this.sessionSources.clear();
    this.sessionExecutions.clear();
    this.clearDetails();
  }

  series(
    source: string | null,
    channel: keyof typeof channels,
    now: number,
    window: number,
    pixels: number,
  ): Point[] {
    const samples =
      source === null ? this.host : (this.sources.get(source) ?? this.sessionSources.get(source));
    return readSeries(samples, channel, now, window, pixels);
  }

  detailSeries(
    source: string,
    channel: keyof typeof channels,
    now: number,
    window: number,
    pixels: number,
  ): Point[] {
    return readSeries(this.details.get(source), channel, now, window, pixels);
  }
}

/** Keeps each pixel bucket's extremes and marks breaks in the line with null. */
class Downsampler {
  private readonly output: Point[] = [];
  private min?: Point;
  private max?: Point;
  private bucket = -1;

  add(time: number, value: number, bucket: number, startsGap: boolean) {
    const measured = Number.isFinite(value);
    const breaks = startsGap || !measured;
    if (bucket !== this.bucket || breaks) this.flush();
    this.bucket = bucket;
    if (breaks) this.markGap(time);
    if (!measured) return;
    if (!this.min || value < (this.min.value ?? Infinity)) this.min = { time, value };
    if (!this.max || value > (this.max.value ?? -Infinity)) this.max = { time, value };
  }

  finish() {
    this.flush();
    return this.output;
  }

  private markGap(time: number) {
    const last = this.output.at(-1);
    if (last && last.value !== null) this.output.push({ time, value: null });
  }

  private flush() {
    const { min, max } = this;
    if (!min || !max) return;
    if (min.time < max.time) this.output.push(min, max);
    else if (min.time > max.time) this.output.push(max, min);
    else this.output.push(min);
    this.min = this.max = undefined;
  }
}

function readSeries(
  samples: Samples | undefined,
  channel: keyof typeof channels,
  now: number,
  window: number,
  pixels: number,
): Point[] {
  if (!samples || window <= 0) return [];
  const start = now - Math.min(window, RETENTION_MS);
  const bucketWidth = (now - start) / Math.max(1, pixels);
  const sampler = new Downsampler();
  for (let i = 0; i < samples.count; i++) {
    const index = (samples.next - samples.count + i + samples.capacity) % samples.capacity;
    const recordedTime = samples.times[index];
    const time = Math.abs(recordedTime);
    if (time < start || time > now) continue;
    const value = samples.values[index * 4 + channels[channel]];
    sampler.add(time, value, Math.floor((time - start) / bucketWidth), recordedTime < 0);
  }
  return sampler.finish();
}

/** A zero or missing sample time belongs to the snapshot that carried it. */
function sampleTimestampMs(source: SystemMetricsSource, snapshotTimestamp: string) {
  const observed = parseStrictRfc3339Timestamp(source.observed_at);
  const zero = BigInt(0);
  const nanos =
    observed !== null && observed > zero
      ? observed
      : parseStrictRfc3339Timestamp(snapshotTimestamp);
  if (nanos === null || nanos <= zero) return null;
  return Number(nanos / BigInt(1_000_000));
}

export function machineHistoryKey(taskId: string, sessionId: string, executionId: string) {
  return JSON.stringify(["machine", taskId, sessionId, executionId]);
}

const histories = new WeakMap<object, MetricsHistory>();

export function sessionHistoryKey(sessionId: string, executionId: string) {
  return JSON.stringify(["session", sessionId, executionId]);
}

export function getMetricsHistory(owner: object): MetricsHistory {
  let history = histories.get(owner);
  if (!history) {
    history = new MetricsHistory();
    histories.set(owner, history);
  }
  return history;
}
