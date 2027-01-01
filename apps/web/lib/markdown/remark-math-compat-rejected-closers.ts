type RejectedCloserEvents = object;

export type RejectedCloserState<Events extends RejectedCloserEvents = RejectedCloserEvents> = {
  offsets: WeakMap<Events, Map<number, boolean>>;
  currencyLines: WeakMap<Events, Set<number>>;
};

export function createRejectedCloserState<
  Events extends RejectedCloserEvents = RejectedCloserEvents,
>(): RejectedCloserState<Events> {
  return { offsets: new WeakMap(), currencyLines: new WeakMap() };
}

type RejectedCloserRecord<Events extends RejectedCloserEvents> = {
  state: RejectedCloserState<Events>;
  events: Events;
  closeOffset: number;
  line: number;
  followsRejectedCloser: boolean;
  isCurrency: boolean;
};

export function recordRejectedCloser<Events extends RejectedCloserEvents>({
  state,
  events,
  closeOffset,
  line,
  followsRejectedCloser,
  isCurrency,
}: RejectedCloserRecord<Events>): void {
  let offsets = state.offsets.get(events);
  if (!offsets) {
    offsets = new Map();
    state.offsets.set(events, offsets);
  }
  offsets.set(closeOffset, offsets.get(closeOffset) === true || followsRejectedCloser);
  if (!isCurrency) return;
  let currencyLines = state.currencyLines.get(events);
  if (!currencyLines) {
    currencyLines = new Set();
    state.currencyLines.set(events, currencyLines);
  }
  currencyLines.add(line);
}
