import type { TFunction } from "i18next";
import { describe, expect, it } from "vitest";
import type { SessionRecoveryBlockProjection } from "@/lib/types/http";
import type { AgentDeliveryRecovery } from "@/lib/session-agent-delivery-recovery";
import {
  canResumeDeliveryBlock,
  deliveryRecoveryRequestIdentity,
  persistedDeliveryRecoveryNotice,
} from "./session-delivery-recovery-view";

const block: SessionRecoveryBlockProjection = {
  id: "current-block",
  incarnation_id: "incarnation",
  expected_generation: 1,
  reason: "unresolved_durable_work",
  consumer_reference: "agent_delivery",
  delivery_submission_id: "",
  delivery_stream_id: "",
  updated_at: "2026-10-12T12:00:00Z",
};
const restored: AgentDeliveryRecovery = {
  phase: "restored",
  revision: 2,
  sessionId: "session",
  agentExecutionId: "old-execution",
  submissionId: "old-submission",
  streamId: "old-stream",
  incarnationId: "incarnation",
  harnessGeneration: 1,
  promptGeneration: 1,
};

// @covers AC-PLATFORM-DURABLE-RESTART-RECONCILIATION-003.3
describe("legacy delivery Resume availability", () => {
  it("offers Resume with absent or historical restored metadata", () => {
    expect(canResumeDeliveryBlock(null, block)).toBe(true);
    expect(canResumeDeliveryBlock(restored, block)).toBe(true);
  });
  it("keeps Resume available while the previous outcome is uncertain", () => {
    expect(canResumeDeliveryBlock({ ...restored, phase: "uncertain" }, block)).toBe(true);
  });
  it("hides Resume only while reconnecting", () => {
    expect(canResumeDeliveryBlock({ ...restored, phase: "reconnecting" }, block)).toBe(false);
  });
  it.each([
    { delivery_submission_id: "identified" },
    { delivery_stream_id: "identified" },
    { reason: "native_state_missing" },
  ])("offers Resume for every open agent_delivery block: %o", (override) => {
    expect(canResumeDeliveryBlock(null, { ...block, ...override })).toBe(true);
  });
  it("does not offer Resume for non-delivery blocks", () => {
    expect(canResumeDeliveryBlock(null, { ...block, consumer_reference: "workspace" })).toBe(false);
  });
  it("offers Resume for a bound cancellation block without active recovery metadata", () => {
    const cancelled = {
      ...block,
      reason: "unknown_prompt_outcome",
      delivery_submission_id: "cancelled-prompt",
    };
    expect(canResumeDeliveryBlock(null, cancelled)).toBe(true);
    expect(canResumeDeliveryBlock(restored, cancelled)).toBe(true);
    expect(canResumeDeliveryBlock({ ...restored, phase: "uncertain" }, cancelled)).toBe(true);
  });
  it("does not infer recovery from a restored snapshot alone", () => {
    expect(canResumeDeliveryBlock(restored, undefined)).toBe(false);
  });
  it("keeps the history-gap notice ahead of the Resume notice", () => {
    expect(
      persistedDeliveryRecoveryNotice(
        {
          ...restored,
          phase: "uncertain",
          historyGap: {
            firstSequence: 1,
            lastSequence: 2,
            receivedSequence: 2,
            projectedSequence: 2,
          },
        },
        block,
        ((key: string) => key) as TFunction,
      ),
    ).toBe("task:deliveryHistoryGapBody");
  });
  it("shows the new block cause instead of a historical reconstruction warning", () => {
    const notice = persistedDeliveryRecoveryNotice(
      { ...restored, reconstruction: { processIdentityKnown: false } },
      block,
      ((key: string) => key) as TFunction,
    );
    expect(notice).toBe("task:deliveryRecoveryLegacyResume");
  });
  it("offers Resume on an identified missing submission", () => {
    expect(
      persistedDeliveryRecoveryNotice(
        null,
        { ...block, reason: "missing_canonical_submission", delivery_submission_id: "missing" },
        ((key: string) => key) as TFunction,
      ),
    ).toBe("task:deliveryRecoveryLegacyResume");
  });
  it("fences retry results by recovery revision and block projection time", () => {
    const before = deliveryRecoveryRequestIdentity(restored, block);
    expect(deliveryRecoveryRequestIdentity(restored, { ...block, id: "new-block" })).not.toBe(
      before,
    );
    expect(
      deliveryRecoveryRequestIdentity(
        { ...restored, revision: 3 },
        { ...block, updated_at: "2026-10-12T12:05:00Z" },
      ),
    ).not.toBe(before);
    expect(deliveryRecoveryRequestIdentity(restored, undefined)).not.toBe(before);
  });
});
