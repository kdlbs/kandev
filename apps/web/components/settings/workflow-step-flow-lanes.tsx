"use client";

import { useTranslation } from "react-i18next";
import type { WorkflowStep } from "@/lib/types/http";
import { cn } from "@/lib/utils";
import type { FlowLane } from "./workflow-step-flow";

export const STEP_CARD_WIDTH = 184;
export const STEP_GAP_WIDTH = 100;

const PITCH = STEP_CARD_WIDTH + STEP_GAP_WIDTH;
const LANE_HEIGHT = 28;
const FIRST_LANE_Y = 22;
const TOP_Y = 5;
const CORNER = 8;
const LABEL_WIDTH = 190;

const arrivalX = (index: number) => index * PITCH + STEP_CARD_WIDTH * 0.35;
const departureX = (index: number) => index * PITCH + STEP_CARD_WIDTH * 0.65;
const laneY = (lane: number) => FIRST_LANE_Y + lane * LANE_HEIGHT;

function lanePath({ from, to, lane }: FlowLane): string {
  const start = departureX(from);
  const end = arrivalX(to);
  const y = laneY(lane);
  const corner = end > start ? CORNER : -CORNER;
  return [
    `M${start} ${TOP_Y - 3}V${y - CORNER}`,
    `Q${start} ${y} ${start + corner} ${y}`,
    `H${end - corner}`,
    `Q${end} ${y} ${end} ${y - CORNER}`,
    `V${TOP_Y}`,
    `M${end - 4} ${TOP_Y + 4}L${end} ${TOP_Y}L${end + 4} ${TOP_Y + 4}`,
  ].join("");
}

/** Centres the label in a gap between cards, where no other arrow goes up or down. */
function labelX({ from, to }: FlowLane): number {
  const gap = Math.floor((from + to - 1) / 2);
  return gap * PITCH + STEP_CARD_WIDTH + STEP_GAP_WIDTH / 2;
}

/** Draws moves back to earlier steps and moves that skip steps under the cards. */
export function StepFlowLanes({
  lanes,
  steps,
  selectedIndex,
}: {
  lanes: FlowLane[];
  steps: WorkflowStep[];
  selectedIndex: number;
}) {
  const { t } = useTranslation();
  const width = steps.length * PITCH - STEP_GAP_WIDTH;
  const height = laneY(Math.max(...lanes.map((lane) => lane.lane))) + 14;
  const ordered = [...lanes].sort(
    (left, right) => Number(left.from === selectedIndex) - Number(right.from === selectedIndex),
  );
  return (
    <div className="relative" style={{ width, height }} data-testid="workflow-step-flow-lanes">
      <svg width={width} height={height} className="absolute inset-0" aria-hidden="true">
        {ordered.map((move) => (
          <path
            key={`${move.from}-${move.to}`}
            d={lanePath(move)}
            fill="none"
            stroke="currentColor"
            strokeWidth={1.25}
            strokeLinecap="round"
            className={move.from === selectedIndex ? "text-primary" : "text-muted-foreground/60"}
          />
        ))}
      </svg>
      {ordered.map((move) => {
        const label = move.labelKeys.map((key) => t(key)).join(", ");
        return (
          <span
            key={`${move.from}-${move.to}`}
            className={cn(
              "absolute -translate-x-1/2 -translate-y-1/2 truncate bg-card px-2 text-[11px] leading-4",
              move.from === selectedIndex ? "text-primary" : "text-muted-foreground",
            )}
            style={{ left: labelX(move), top: laneY(move.lane), maxWidth: LABEL_WIDTH }}
            title={label}
            data-testid="workflow-step-flow-label"
          >
            <span className="sr-only">
              {t("workflows:flowRoute", {
                from: steps[move.from].name,
                to: steps[move.to].name,
              })}{" "}
            </span>
            {label}
          </span>
        );
      })}
    </div>
  );
}
