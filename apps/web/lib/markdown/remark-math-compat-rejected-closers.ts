type RejectedCloserEvents = object;

export type RejectedCloserState<Events extends RejectedCloserEvents = RejectedCloserEvents> = {
  offsets: WeakMap<Events, Map<number, boolean>>;
  currencyOffsets: WeakMap<Events, number[]>;
};

export function createRejectedCloserState<
  Events extends RejectedCloserEvents = RejectedCloserEvents,
>(): RejectedCloserState<Events> {
  return { offsets: new WeakMap(), currencyOffsets: new WeakMap() };
}

export function recordRejectedCloser<Events extends RejectedCloserEvents>(
  state: RejectedCloserState<Events>,
  events: Events,
  closeOffset: number,
  followsRejectedCloser: boolean,
  isCurrency: boolean,
): void {
  let offsets = state.offsets.get(events);
  if (!offsets) {
    offsets = new Map();
    state.offsets.set(events, offsets);
  }
  offsets.set(closeOffset, offsets.get(closeOffset) === true || followsRejectedCloser);
  if (!isCurrency) return;
  let currencyOffsets = state.currencyOffsets.get(events);
  if (!currencyOffsets) {
    currencyOffsets = [];
    state.currencyOffsets.set(events, currencyOffsets);
  }
  if (!currencyOffsets.includes(closeOffset)) currencyOffsets.push(closeOffset);
}
