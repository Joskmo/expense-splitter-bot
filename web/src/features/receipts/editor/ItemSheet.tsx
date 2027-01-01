import { EyeOff, Users } from 'lucide-react';
import { useId, useState } from 'react';
import type { FormEvent } from 'react';
import type { EventData, Line } from '@/shared/api/contracts';
import { parseAmount } from '@/shared/lib/money';
import { amountLimit, includedAmount, nameLimit, ordered, quantityLimit } from '../model/lines';
import { Sheet } from './Sheet';

function asInput(amount: number, scale: number): string {
  if (!Number.isSafeInteger(amount) || amount < 0) return '';
  const digits = String(amount).padStart(scale + 1, '0');
  return scale ? `${digits.slice(0, -scale)}.${digits.slice(-scale)}` : digits;
}

export function ItemSheet({ index, line, seats, event, tr, close, apply }: {
  index: number;
  line: Line;
  seats: number[];
  event: EventData;
  tr: (ru: string, en: string) => string;
  close: () => void;
  apply: (next: Line) => void;
}) {
  const [name, setName] = useState(line.name);
  const [amount, setAmount] = useState(asInput(line.amount, event.scale));
  const [quantity, setQuantity] = useState(String(line.quantity));
  const [everyone, setEveryone] = useState(line.targets.length === 0);
  const [targets, setTargets] = useState(() => line.targets.filter((id) => seats.includes(id)));
  const [attempted, setAttempted] = useState(false);
  const id = useId();
  const nameValue = name.trim();
  const amountValue = parseAmount(amount, event.scale);
  const quantityValue = /^[0-9]+$/.test(quantity.trim()) ? Number(quantity) : 0;
  const quantityChanged = quantityValue !== line.quantity;
  const kept = quantityChanged ? quantityValue : line.kept;
  const validName = nameValue.length > 0 && Array.from(nameValue).length <= nameLimit;
  const validAmount = amountValue !== null && amountValue > 0 && BigInt(amountValue) <= amountLimit;
  const validQuantity = quantityValue > 0 && quantityValue <= quantityLimit;
  const validTargets = everyone || targets.length > 0;
  const next = validName && validAmount && validQuantity && validTargets
    ? { name: nameValue, amount: amountValue, quantity: quantityValue, kept, targets: everyone ? [] : ordered(targets) }
    : null;
  const roundsToZero = next !== null && next.kept > 0 && includedAmount(next) === 0;
  const members = new Map(event.members.map((member) => [member.id, member]));
  const formId = `${id}-form`;

  function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    setAttempted(true);
    if (next && !roundsToZero) apply(next);
  }

  return (
    <Sheet
      title={tr('Изменить позицию', 'Edit item')}
      head={`${tr('Строка', 'Line')} ${String(index + 1).padStart(2, '0')}`}
      label={tr('Закрыть без изменений', 'Close without applying')}
      close={close}
      footer={<>
        <button type="button" className="btn" onClick={close}>{tr('Отмена', 'Cancel')}</button>
        <button type="submit" form={formId} className="btn primary">{tr('Применить', 'Apply')}</button>
      </>}
    >
      <form className="receipt-form" id={formId} onSubmit={submit} noValidate>
        <label className="field">
          {tr('Название', 'Item name')}
          <input value={name} onChange={(e) => setName(e.target.value)} aria-invalid={attempted && !validName} />
        </label>
        {attempted && !validName && <p className="receipt-invalid" role="alert">{tr('Укажите название от 1 до 80 символов.', 'Enter a name between 1 and 80 characters.')}</p>}
        <div className="receipt-form-grid">
          <label className="field">
            {tr('Полная сумма', 'Full line total')}
            <input inputMode="decimal" value={amount} onChange={(e) => setAmount(e.target.value)} aria-invalid={attempted && !validAmount} />
          </label>
          <label className="field">
            {tr('Количество', 'Quantity')}
            <input inputMode="numeric" value={quantity} onChange={(e) => setQuantity(e.target.value)} aria-invalid={attempted && !validQuantity} />
          </label>
        </div>
        <p className="receipt-hint">{tr(`За все единицы, со скидкой (${event.currency}).`, `All units, after discounts (${event.currency}).`)}</p>
        {attempted && (!validAmount || !validQuantity || roundsToZero) && (
          <div className="receipt-invalid" role="alert">
            {!validAmount && <p>{tr('Укажите положительную сумму в пределах лимита и с допустимым числом знаков.', 'Enter a positive amount within the limit and with the correct decimal precision.')}</p>}
            {!validQuantity && <p>{tr('Количество — целое число от 1 до 1 000 000.', 'Quantity must be a whole number from 1 to 1,000,000.')}</p>}
            {roundsToZero && <p>{tr('Сумма учтённых единиц округляется до нуля. Увеличьте сумму или учтите больше единиц.', 'The kept units round to zero. Increase the total or keep more units.')}</p>}
          </div>
        )}
        {quantityChanged && validQuantity && <p className="receipt-note">{line.kept === 0
          ? tr('Сохранение включит все единицы этой личной позиции.', 'Saving will share all units of this private item.')
          : tr('Новое количество будет учтено целиком.', 'All units in the new quantity will be shared.')}</p>}
        {seats.length > 0 ? (
          <fieldset className="receipt-seats">
            <legend>{tr('Кто делит эту позицию', 'Who shares this item')}</legend>
            <div className="receipt-options">
              <button type="button" aria-pressed={everyone} onClick={() => setEveryone(true)}>{tr('Все', 'Everyone')}</button>
              <button type="button" aria-pressed={!everyone} onClick={() => setEveryone(false)}>{tr('Выбрать', 'Select people')}</button>
            </div>
            {!everyone && (
              <div className="receipt-seat-list">
                {seats.map((seat) => {
                  const member = members.get(seat);
                  const sponsor = member?.sponsor ? members.get(member.sponsor) : undefined;
                  const notes = [
                    seat === event.me ? tr('Вы', 'You') : '',
                    member?.sponsor ? (sponsor ? tr(`Гость: ${sponsor.name}`, `Guest of ${sponsor.name}`) : tr('Приглашённый гость', 'Sponsored guest')) : '',
                    member && !member.active ? tr('Неактивен', 'Inactive') : '',
                  ].filter(Boolean);
                  return (
                    <label className="receipt-seat" key={seat}>
                      <input
                        type="checkbox"
                        checked={targets.includes(seat)}
                        onChange={(e) => {
                          const checked = e.target.checked;
                          setTargets((current) => checked ? ordered([...current, seat]) : current.filter((value) => value !== seat));
                        }}
                      />
                      <span>{member?.name || tr(`Место №${seat}`, `Seat #${seat}`)}{notes.length > 0 && <small>{notes.join(' · ')}</small>}</span>
                    </label>
                  );
                })}
              </div>
            )}
            {attempted && !validTargets && <p className="receipt-invalid" role="alert">{tr('Выберите хотя бы одного человека или нажмите «Все».', 'Select at least one person or choose Everyone.')}</p>}
          </fieldset>
        ) : <p className="receipt-hint"><Users size={16} aria-hidden="true" />{tr('Для этого чека нельзя выбрать участников по позициям.', 'This receipt doesn’t support per-item sharing.')}</p>}
        {kept === 0 && <p className="receipt-hint"><EyeOff size={16} aria-hidden="true" />{tr('Позиция останется личной.', 'This item stays private.')}</p>}
      </form>
    </Sheet>
  );
}
