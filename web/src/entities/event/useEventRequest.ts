import { createContext, useContext, useLayoutEffect, useRef, useState } from 'react';
import { call } from '@/shared/api/client';
import type { EventData, Input, Lang, Output } from '@/shared/api/contracts';

export type EventContext = {
  event: EventData;
  lang: Lang;
  onUpdate: (output: Output) => void;
};

type AcquireEventWrite = () => (() => void) | null;
export const EventWriteLock = createContext<AcquireEventWrite>(() => {
  throw new Error('Missing event write lock');
});

export function useEventRequest() {
  const acquireWrite = useContext(EventWriteLock);
  const active = useRef<{ controller: AbortController; isWrite: boolean } | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<Error | null>(null);

  useLayoutEffect(() => () => {
    // Aborting a write cannot undo it; only cancel reads on teardown.
    if (!active.current?.isWrite) active.current?.controller.abort();
    active.current = null;
  }, []);

  async function run(work: (signal: AbortSignal) => Promise<Output>, committed?: (output: Output) => void) {
    if (active.current) return;
    const controller = new AbortController();
    const operation = { controller, isWrite: !!committed };
    const release = committed ? acquireWrite() : undefined;
    if (release === null) return;
    active.current = operation;
    setBusy(true);
    setError(null);
    try {
      const output = await work(controller.signal);
      if (controller.signal.aborted) return;
      committed?.(output);
      if (active.current === operation) return output;
    } catch (failure) {
      if (!controller.signal.aborted && active.current === operation) {
        setError(failure instanceof Error ? failure : new Error('unavailable'));
      }
    } finally {
      if (active.current === operation) {
        active.current = null;
        setBusy(false);
      }
      release?.();
    }
  }

  function write(input: Input, onUpdate: EventContext['onUpdate']) {
    return run((signal) => call(input, signal), onUpdate);
  }

  async function refresh({ event, onUpdate }: EventContext) {
    const output = await run((signal) => call({ action: 'open', eventId: event.id }, signal));
    if (output) onUpdate(output);
  }

  function cancel() {
    if (active.current?.isWrite) return;
    active.current?.controller.abort();
    active.current = null;
    setBusy(false);
    setError(null);
  }

  return { busy, error, run, write, refresh, cancel, clearError: () => setError(null) };
}
