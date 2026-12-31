/**
 * The cause decides which eligible action leads a recovery notice. The notice
 * never creates an action: it only places the choices that the existing filters
 * already allowed.
 */
export type NoticeCause =
  | "generic"
  | "route"
  | "authentication"
  | "storage_local"
  | "storage_other"
  | "runtime"
  | "relocation"
  | "other";

export type NoticeAction = {
  kind: string;
  label: string;
  disabled?: boolean;
  tooltip?: string;
  disclosure?: string;
};

/** Where the handoff to another agent appears: the second slot, the menu, or nowhere. */
export type NoticeHandoff = "second" | "menu" | "none";

export type NoticePlacement<T extends NoticeAction> = {
  main: T | null;
  second: T | null;
  handoff: NoticeHandoff;
  menu: T[];
};

type Slots = { main: readonly string[]; second: readonly string[] };

const ROUTE_SLOTS: Slots = { main: ["route_try_next"], second: ["route_retry"] };

const CAUSE_SLOTS: Record<NoticeCause, Slots> = {
  generic: { main: ["resume", "fresh_start"], second: [] },
  route: ROUTE_SLOTS,
  authentication: { main: ["resume", "fresh_start"], second: [] },
  storage_local: { main: ["storage_settings"], second: ["resume"] },
  storage_other: { main: [], second: [] },
  runtime: { main: ["runtime_retry"], second: [] },
  relocation: { main: ["relocate_and_resume"], second: [] },
  other: { main: [], second: [] },
};

/** Causes without a fixed main action show the recommended choice, else the first eligible one. */
const RECOMMENDED_CAUSES: ReadonlySet<NoticeCause> = new Set([
  "storage_local",
  "storage_other",
  "other",
]);

/** Causes whose fixed main action wins over the backend's first recommendation. */
const FIXED_MAIN_CAUSES: ReadonlySet<NoticeCause> = new Set([
  "authentication",
  "storage_local",
  "runtime",
  "relocation",
]);

export function recoveryNoticeActions<T extends NoticeAction>(
  choices: readonly T[],
  options: {
    cause: NoticeCause;
    handoffPossible: boolean;
    preferred?: string;
    routePending?: boolean;
  },
): NoticePlacement<T> {
  const { cause, routePending = false } = options;
  const slots = routePending ? ROUTE_SLOTS : CAUSE_SLOTS[cause];
  const preferred =
    !routePending && !FIXED_MAIN_CAUSES.has(cause) && options.preferred ? [options.preferred] : [];
  const mainKinds = routePending ? slots.main : [...preferred, ...slots.main];
  const main =
    firstEligible(choices, mainKinds, new Set()) ?? fallbackMain(choices, cause, routePending);
  const second = firstEligible(choices, slots.second, new Set(main ? [main] : []));
  const handoff = handoffSlot(options.handoffPossible, cause, routePending, main);
  const shown = new Set<T>([...(main ? [main] : []), ...(second ? [second] : [])]);
  return {
    main,
    second,
    handoff,
    menu: choices.filter((choice) => !shown.has(choice)),
  };
}

function firstEligible<T extends NoticeAction>(
  choices: readonly T[],
  kinds: readonly string[],
  taken: ReadonlySet<T>,
): T | null {
  for (const kind of kinds) {
    const match = choices.find(
      (choice) => choice.kind === kind && !choice.disabled && !taken.has(choice),
    );
    if (match) return match;
  }
  return null;
}

function fallbackMain<T extends NoticeAction>(
  choices: readonly T[],
  cause: NoticeCause,
  routePending: boolean,
): T | null {
  if (routePending || !RECOMMENDED_CAUSES.has(cause)) return null;
  return firstEligible(
    choices,
    choices.map((choice) => choice.kind),
    new Set(),
  );
}

/** The handoff is offered only beside Resume for a stopped agent; otherwise it stays in the menu. */
function handoffSlot(
  handoffPossible: boolean,
  cause: NoticeCause,
  routePending: boolean,
  main: NoticeAction | null,
): NoticeHandoff {
  if (!handoffPossible || cause !== "generic" || routePending) return "none";
  return main?.kind === "resume" ? "second" : "menu";
}
