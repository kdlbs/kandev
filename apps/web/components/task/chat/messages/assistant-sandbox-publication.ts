import type { Message } from "@/lib/types/http";
import type { ToolCallMetadata } from "@/components/task/chat/types";
import {
  extractKandevArgs,
  extractKandevStem,
  extractMcpResult,
  hasExplicitMcpError,
} from "./kandev/parse";
import { normalizeToolCallStatus } from "./tool-status";

export type SandboxPublicationEvidence = {
  args: Record<string, unknown>;
  result: unknown;
};

type EnvelopeRecord = Record<string, unknown>;

const RESULT_ENVELOPE_FIELDS = [
  "structuredContent",
  "structured_content",
  "content",
  "result",
  "output",
  "success",
  "error",
  "isError",
  "is_error",
  "_meta",
] as const;

function asRecord(value: unknown): EnvelopeRecord | undefined {
  if (!value || typeof value !== "object" || Array.isArray(value)) return undefined;
  return value as EnvelopeRecord;
}

function hasField(record: EnvelopeRecord, key: string): boolean {
  return Object.hasOwn(record, key);
}

function fieldString(record: EnvelopeRecord, key: string): string | null | undefined {
  if (!hasField(record, key)) return undefined;
  const value = record[key];
  return typeof value === "string" ? value.trim() : null;
}

function hasConflictingProvider(input: unknown): boolean {
  const inputRecord = asRecord(input);
  if (!inputRecord) return false;
  const candidates = [inputRecord, asRecord(inputRecord.raw_input)].filter(
    (record): record is EnvelopeRecord => Boolean(record),
  );
  return candidates.some((record) =>
    ["providerIdentifier", "server"].some((field) => {
      if (!hasField(record, field)) return false;
      const value = fieldString(record, field);
      return value !== "kandev";
    }),
  );
}

function isBuiltInEnvelope(record: EnvelopeRecord): boolean {
  const server = fieldString(record, "server");
  const tool = fieldString(record, "tool");
  if (server !== undefined || tool !== undefined) {
    return (
      server === "kandev" &&
      tool === "show_rich_output_kandev" &&
      asRecord(record.arguments) !== undefined
    );
  }
  const provider = fieldString(record, "providerIdentifier");
  const toolName = fieldString(record, "toolName");
  return (
    provider === "kandev" &&
    toolName === "show_rich_output_kandev" &&
    asRecord(record.args) !== undefined
  );
}

function hasBuiltInEnvelope(input: unknown): boolean {
  const inputRecord = asRecord(input);
  if (!inputRecord) return false;
  return [asRecord(inputRecord.raw_input), inputRecord].some(
    (record) => record !== undefined && isBuiltInEnvelope(record),
  );
}

function hasPositiveBuiltInIdentity(metadata: ToolCallMetadata): boolean {
  const generic = metadata.normalized?.generic;
  if (!generic || generic.publication_echo || hasConflictingProvider(generic.input)) return false;
  const normalizedName = typeof generic.name === "string" ? generic.name.trim() : "";
  if (normalizedName !== "" && normalizedName !== "other") {
    return extractKandevStem(normalizedName) === "show_rich_output";
  }
  return hasBuiltInEnvelope(generic.input);
}

function textBlocksAccepted(content: unknown): boolean {
  if (typeof content === "string") return content.trim().length > 0;
  if (!Array.isArray(content)) return false;
  return content.some((block) => {
    const record = asRecord(block);
    const text = record && fieldString(record, "text");
    return typeof text === "string" && text.length > 0;
  });
}

function nonEmptyPayload(value: unknown): boolean {
  if (value === null || value === undefined) return false;
  if (typeof value === "string") return value.trim().length > 0;
  if (Array.isArray(value)) return value.length > 0;
  if (typeof value === "object") return Object.keys(value).length > 0;
  return false;
}

function hasStructuredEvidence(value: unknown): boolean {
  return (
    value !== null && value !== undefined && !hasExplicitMcpError(value) && nonEmptyPayload(value)
  );
}

function outputEvidence(output: unknown): boolean {
  return typeof output === "string"
    ? output.trim().length > 0
    : hasSuccessfulResultEvidence(output);
}

function hasEnvelopeFieldEvidence(record: EnvelopeRecord): boolean {
  if (hasField(record, "structuredContent") && hasStructuredEvidence(record.structuredContent)) {
    return true;
  }
  if (hasField(record, "structured_content") && hasStructuredEvidence(record.structured_content)) {
    return true;
  }
  if (hasField(record, "content") && textBlocksAccepted(record.content)) return true;
  if (hasField(record, "result") && hasSuccessfulResultEvidence(record.result)) return true;
  return hasField(record, "output") && outputEvidence(record.output);
}

function hasSuccessfulResultEvidence(result: unknown): boolean {
  if (result === null || result === undefined || hasExplicitMcpError(result)) return false;
  if (typeof result === "string") return result.trim().length > 0;
  if (Array.isArray(result)) return textBlocksAccepted(result);
  if (typeof result !== "object") return false;
  const record = result as EnvelopeRecord;
  if (typeof record.success === "boolean") return record.success;
  if (hasEnvelopeFieldEvidence(record)) return true;
  return (
    !RESULT_ENVELOPE_FIELDS.some((field) => hasField(record, field)) && nonEmptyPayload(record)
  );
}

export function sandboxPublicationEvidence(message: Message): SandboxPublicationEvidence | null {
  if (message.type !== "tool_call" || message.author_type !== "agent") return null;
  const metadata = message.metadata as ToolCallMetadata | undefined;
  if (!metadata) return null;
  if (normalizeToolCallStatus(metadata.status) !== "complete") return null;
  if (!hasPositiveBuiltInIdentity(metadata)) return null;
  const generic = metadata.normalized?.generic;
  if (!generic) return null;
  const rawResult = generic.output ?? metadata.result;
  if (!hasSuccessfulResultEvidence(rawResult)) return null;
  const result = extractMcpResult(rawResult);
  if (result === null || result === undefined) return null;
  const args = extractKandevArgs(generic.input) ?? extractKandevArgs(metadata.args);
  if (!args) return null;
  return { args, result };
}
