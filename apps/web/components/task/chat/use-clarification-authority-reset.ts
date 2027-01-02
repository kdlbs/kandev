import { useEffect, useRef } from "react";
import type { ClarificationAnswer } from "@/lib/types/http";

/** Clears in-memory answers when the answer cache moves to a new authority generation. */
export function useClarificationAuthorityReset(
  generation: number,
  answers: Record<string, ClarificationAnswer>,
  clearAnswer: (questionId: string) => void,
) {
  const appliedGeneration = useRef(generation);
  useEffect(() => {
    if (appliedGeneration.current === generation) return;
    appliedGeneration.current = generation;
    for (const questionId of Object.keys(answers)) clearAnswer(questionId);
  }, [answers, clearAnswer, generation]);
}
