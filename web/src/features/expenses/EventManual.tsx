import { useRef, useState } from 'react';
import type { FormEvent } from 'react';
import { call } from '@/shared/api/client';
import { parseAmount } from '@/shared/lib/money';
import { t } from '@/shared/lib/i18n';
import { uid } from '@/shared/lib/requestId';
import type { Expense } from '@/shared/api/contracts';
import { EventFeedback, EventProgress, EventSubhead } from '@/entities/event/EventControls';
import { eventMoney } from '@/entities/event/format';
import { useEventRequest } from '@/entities/event/useEventRequest';
import type { EventContext } from '@/entities/event/useEventRequest';

function decimalInput(amount: number, scale: number) {
  if (!scale) return String(amount);
  const digits = String(amount).padStart(scale + 1, '0');
  return `${digits.slice(0, -scale)}.${digits.slice(-scale)}`;
}

type ManualProps = EventContext & { expense?: Expense; onBack: () => void; onSaved?: () => void };

export function EventManual(props: ManualProps) {
  const { event, lang, expense, onBack, onSaved, onUpdate } = props;
  const [raw, setRaw] = useState(() => expense ? decimalInput(expense.amount, event.scale) : '');
  const [comment, setComment] = useState(expense?.comment ?? '');
  const [validation, setValidation] = useState('');
  const [openedVersion] = useState(expense?.version);
  const [openedCurrency] = useState(event.currency);
  const requestId = useRef<{ key: string; id: string } | null>(null);
  const request = useEventRequest();
  const amount = parseAmount(raw.trim(), event.scale);
  const note = comment.trim();
  const unchanged = expense && amount === expense.amount && note === expense.comment;
  const outdated = (expense && openedVersion !== expense.version) || openedCurrency !== event.currency;

  async function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    if (request.busy || outdated || unchanged) return;
    if (amount === null || amount <= 0) {
      setValidation(t(lang, 'Введите положительную сумму в валюте события.', 'Enter a positive amount in the event currency.'));
      return;
    }
    if (!note || Array.from(note).length > 160) {
      setValidation(t(lang, 'Введите от 1 до 160 символов в комментарии.', 'Enter a comment of 1–160 characters.'));
      return;
    }
    setValidation('');
    const values = { eventId: event.id, amount, comment: note, currency: event.currency };
    const output = await request.run((signal) => {
      if (expense) return call({ ...values, action: 'edit', number: expense.number, version: expense.version }, signal);
      const key = JSON.stringify([amount, note, event.currency]);
      if (requestId.current?.key !== key) requestId.current = { key, id: uid() };
      return call({ ...values, action: 'manual', token: event.token, requestId: requestId.current.id }, signal);
    }, onUpdate);
    if (output) {
      (onSaved ?? onBack)();
    }
  }

  return (
    <div className="stack">
      <EventSubhead lang={lang} title={expense ? t(lang, 'Изменить расход', 'Edit expense') : t(lang, 'Ручной расход', 'Manual expense')} onBack={onBack} />
      <form className="panel stack" onSubmit={(e) => void submit(e)}>
        <label className="field">
          {t(lang, 'Сумма', 'Amount')} · {event.currency}
          <input value={raw} onChange={(e) => { setRaw(e.target.value); setValidation(''); request.clearError(); }}
            inputMode={event.scale ? 'decimal' : 'numeric'} placeholder={decimalInput(0, event.scale)} required disabled={request.busy || !!outdated} />
        </label>
        <label className="field">
          {t(lang, 'Комментарий', 'Comment')}
          <textarea rows={3} value={comment} required disabled={request.busy || !!outdated} onChange={(e) => { setComment(e.target.value); setValidation(''); request.clearError(); }} />
        </label>
        {amount !== null && amount > 0 && <p className="event-form-preview between"><span>{t(lang, 'Итого', 'Total')}</span><strong className="money">{eventMoney(event, amount)}</strong></p>}
        {validation && <p className="error" role="alert">{validation}</p>}
        {outdated && <p className="error" role="alert">{t(lang, 'Данные изменились. Вернитесь назад и откройте форму снова.', 'The details changed. Go back and reopen this form.')}</p>}
        <EventFeedback lang={lang} error={request.error} onRefresh={() => void request.refresh(props)} />
        {request.busy && <EventProgress lang={lang} />}
        <div className="event-button-row">
          <button className="btn" type="button" onClick={onBack}>{request.busy ? t(lang, 'Назад', 'Back') : t(lang, 'Отмена', 'Cancel')}</button>
          <button className="btn primary" type="submit" disabled={request.busy || !!outdated || !!unchanged}>{t(lang, 'Сохранить', 'Save')}</button>
        </div>
      </form>
    </div>
  );
}
