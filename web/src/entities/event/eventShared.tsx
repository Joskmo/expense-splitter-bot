import { ArrowLeft, LoaderCircle } from 'lucide-react';
import { createContext, useContext, useLayoutEffect, useRef, useState } from 'react';
import { call, errorText } from '@/shared/api/client';
import { money, t } from '@/shared/lib/kit';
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

export function eventMoney(event: EventData, amount: number) {
  return money(amount, event.currency, event.scale);
}

export function seatName(event: EventData, id: number, lang: Lang) {
  return event.members.find((member) => member.id === id)?.name ??
    `${t(lang, 'Участник', 'Participant')} #${id}`;
}

export function balanceLabel(balance: number, lang: Lang) {
  if (balance > 0) return t(lang, 'Вам должны', 'You are owed');
  if (balance < 0) return t(lang, 'Вы должны', 'You owe');
  return t(lang, 'Долгов нет', 'Settled up');
}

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

export function EventSubhead({ lang, title, onBack }: { lang: Lang; title: string; onBack: () => void }) {
  return (
    <header className="event-subhead">
      <button className="icon event-back" type="button" onClick={onBack} aria-label={t(lang, 'Назад', 'Back')}>
        <ArrowLeft size={20} aria-hidden="true" />
      </button>
      <h2 tabIndex={-1}>{title}</h2>
    </header>
  );
}

export function EventFeedback({ lang, error, onRefresh }: {
  lang: Lang;
  error: Error | null;
  onRefresh?: () => void;
}) {
  if (!error) return null;
  const refreshable = ['stale', 'denied', 'currency'].includes(error.message);
  return (
    <div className="event-feedback">
      <p className="error" role="alert">{errorText(error, lang)}</p>
      {refreshable && onRefresh && (
        <button type="button" className="btn" onClick={onRefresh}>{t(lang, 'Обновить событие', 'Refresh event')}</button>
      )}
    </div>
  );
}

export function EventProgress({ lang, label }: { lang: Lang; label?: string }) {
  return <p className="event-progress row" role="status"><LoaderCircle size={18} aria-hidden="true" />{label ?? t(lang, 'Подождите…', 'Working…')}</p>;
}

export function EventConfirm({ lang, text, label, onConfirm, onCancel, disabled, danger = true }: {
  lang: Lang;
  text: string;
  label: string;
  onConfirm: () => void;
  onCancel: () => void;
  disabled?: boolean;
  danger?: boolean;
}) {
  return (
    <section className="event-confirm stack" aria-label={label}>
      <p>{text}</p>
      <div className="event-button-row">
        <button className="btn" type="button" onClick={onCancel} disabled={disabled}>{t(lang, 'Отмена', 'Cancel')}</button>
        <button className={`btn ${danger ? 'danger' : 'primary'}`} type="button" onClick={onConfirm} disabled={disabled}>{label}</button>
      </div>
    </section>
  );
}
