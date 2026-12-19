import type { EventFrame, EventStream, EventStreamOptions } from '../events';

/** createFakeStream is the injectable connection: a test emits frames and flips the state. */
export function createFakeStream() {
  let options: EventStreamOptions | null = null;
  return {
    open: (next: EventStreamOptions): EventStream => {
      options = next;
      next.onState('open');
      next.onResync();
      return {
        close: () => {
          options = null;
        },
        attempts: () => 0,
      };
    },
    emit(frame: EventFrame) {
      options?.onEvent(frame);
    },
    setState(state: Parameters<EventStreamOptions['onState']>[0]) {
      options?.onState(state);
    },
    resync() {
      options?.onResync();
    },
    connected: () => options !== null,
  };
}
