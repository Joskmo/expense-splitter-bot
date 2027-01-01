import { ArrowDown, ArrowLeft, ArrowRight, Check, ChevronRight, EyeOff, Minus, Pencil, Plus, Search, Users, X } from 'lucide-react';
import { useEffect, useId, useRef, useState } from 'react';
import { call } from '@/shared/api/client';
import type { Draft, EventData, Lang, Line, Output } from '@/shared/api/contracts';
import { errorText } from '@/shared/api/errors';
import { t } from '@/shared/lib/i18n';
import { money } from '@/shared/lib/money';
import { uid } from '@/shared/lib/requestId';
import { includedAmount, ordered, summarizeLines, totalOf } from '../model/lines';
import { reviewTotals } from '../model/receiptReview';
import { ItemSheet } from './ItemSheet';
import { Sheet } from './Sheet';
import { useReceiptViewport } from './useReceiptViewport';
import './receipt.css';

type Props = {
  event: EventData;
  lang: Lang;
  draft: Draft;
  onBack: () => void;
  onSaved: (output: Output) => void;
};

type Filter = 'all' | 'included' | 'private';
type SheetState = { kind: 'row'; index: number } | { kind: 'review' | 'restore' | 'discard' };

export function ReceiptEditor(props: Props) {
  const { event, draft } = props;
  return <EditorSession key={JSON.stringify([event.id, draft.id, draft.number, draft.version, draft.token])} {...props} />;
}

function EditorSession({ event, lang, draft, onBack, onSaved }: Props) {
  const tr = (ru: string, en: string) => t(lang, ru, en);
  const isNew = draft.number === 0;
  const [original] = useState(() => draft.lines.map((line) => ({ ...line, targets: ordered(line.targets) })));
  const [lines, setLines] = useState(original);
  // Toggling a partly kept line off and back on should not broaden its share.
  const toggleKept = useRef(new Map<number, number>());
  const [comment, setComment] = useState(draft.comment);
  const [query, setQuery] = useState('');
  const [filter, setFilter] = useState<Filter>('all');
  const [sheet, setSheet] = useState<SheetState | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<{ text: string; stale: boolean } | null>(null);
  const request = useRef<string | null>(null);
  const sending = useRef(false);
  const mounted = useRef(false);
  const editor = useRef<HTMLElement>(null);
  const problemId = useId();
  useEffect(() => {
    mounted.current = true;
    return () => { mounted.current = false; };
  }, []);
  useReceiptViewport(editor);

  const seats = ordered(draft.seats);
  const memberNames = new Map(event.members.map((member) => [member.id, member.name]));
  const moneyText = (amount: number | bigint) => {
    if (typeof amount === 'bigint' && amount > BigInt(Number.MAX_SAFE_INTEGER)) return tr('Свыше лимита', 'Over limit');
    return money(Number(amount), event.currency, event.scale);
  };
  const previous = isNew ? undefined : event.expenses.find((expense) => expense.number === draft.number && expense.version === draft.version);
  const {
    total, fullTotal, included, privateCount, reduced, partialCount, changes,
    sharedAgain, widened, invalid, zero, exceedsLimits,
  } = summarizeLines(lines, original, new Set(seats));
  const finalComment = comment.trim() || (isNew ? tr('Чек', 'Receipt') : '');
  const originalComment = draft.comment.trim() || (isNew ? tr('Чек', 'Receipt') : '');
  const commentChanged = finalComment !== originalComment;
  const dirty = changes.length > 0 || commentChanged;
  const totals = reviewTotals(fullTotal, total, isNew ? undefined : previous ? BigInt(previous.amount) : totalOf(original));
  const excludedTotal = fullTotal - total;
  const exclusions = [
    privateCount > 0 ? tr(`Личных позиций: ${privateCount}`, `Private items: ${privateCount}`) : '',
    partialCount > 0 ? tr(`Учтено частично: ${partialCount}`, `Partially included: ${partialCount}`) : '',
    excludedTotal > 0n ? tr(`Не делится: ${moneyText(excludedTotal)}`, `Not shared: ${moneyText(excludedTotal)}`) : '',
  ].filter(Boolean).join(' · ');
  const problem = included === 0 ? tr('Включите хотя бы одну позицию.', 'Include at least one item.') :
    invalid !== -1 ? tr(`Проверьте данные в строке ${invalid + 1}.`, `Check the details on line ${invalid + 1}.`) :
    zero !== -1 ? tr(`Сумма строки ${zero + 1} округляется до нуля. Учтите больше единиц или измените сумму.`, `Line ${zero + 1} rounds to zero. Keep more units or edit the amount.`) :
    exceedsLimits ? tr('Чек превышает допустимый лимит.', 'This receipt exceeds the allowed limit.') :
    !finalComment || Array.from(finalComment).length > 160 ? tr('Укажите комментарий от 1 до 160 символов.', 'Enter a note between 1 and 160 characters.') :
    !isNew && !dirty ? tr('Нет изменений для сохранения.', 'No changes to save.') : '';
  const needle = query.trim().toLocaleLowerCase(lang);
  const visible = lines.map((line, index) => ({ line, index })).filter(({ line }) => (
    (filter === 'all' || (filter === 'included' ? line.kept > 0 : line.kept === 0)) &&
    (!needle || line.name.toLocaleLowerCase(lang).includes(needle))
  ));
  // The ref guards dismissal even before React renders the disabled controls.
  const close = () => { if (!sending.current) setSheet(null); };
  const leave = () => { if (!sending.current) onBack(); };
  const startBack = () => {
    if (sending.current) return;
    if (isNew || dirty) setSheet({ kind: 'discard' });
    else leave();
  };

  function changeLine(index: number, replacement: Line) {
    setLines((current) => current.map((line, i) => i === index ? replacement : line));
  }

  function toggle(index: number, line: Line) {
    if (line.kept > 0) {
      toggleKept.current.set(index, line.kept);
      changeLine(index, { ...line, kept: 0 });
    } else {
      const kept = Math.min(toggleKept.current.get(index) ?? line.quantity, line.quantity);
      toggleKept.current.delete(index);
      changeLine(index, { ...line, kept });
    }
  }

  function restoreAll() {
    setLines((current) => current.map((line) => ({ ...line, kept: line.quantity })));
    toggleKept.current.clear();
    setFilter('all');
    close();
  }

  async function save() {
    if (problem || sending.current || error?.stale) return;
    sending.current = true;
    setBusy(true);
    setError(null);
    try {
      const output = await call({
        action: 'save', eventId: event.id, ...(draft.id ? { draftId: draft.id } : {}),
        number: draft.number, version: draft.version, lines, comment: finalComment,
        currency: event.currency, token: draft.token, requestId: request.current ??= uid(),
      });
      if (output.saved !== true || output.event?.id !== event.id) throw new Error('unavailable');
      if (mounted.current) onSaved(output);
    } catch (e) {
      if (mounted.current) {
        const code = e instanceof Error ? e.message : e;
        const stale = code === 'stale' || (!!draft.id && code === 'denied');
        setError({ stale, text: errorText(e, lang) });
      }
    } finally {
      sending.current = false;
      if (mounted.current) setBusy(false);
    }
  }

  const errorNotice = error && (
    <div className="receipt-invalid receipt-save-error" role="alert">
      <p>{error.text}</p>
      {error.stale && <p>{draft.id
        ? tr('Правки ещё здесь. Проверьте расходы события, затем откройте актуальный чек в чате Telegram.', 'Your edits are still here. Check the event’s expenses, then open the current receipt from the Telegram chat.')
        : isNew
          ? tr('Правки ещё здесь. Заново откройте событие и проверьте, не появился ли расход, прежде чем сканировать ещё раз.', 'Your edits are still here. Reopen the event and check whether the expense was saved before scanning again.')
          : tr('Правки ещё здесь. Чтобы начать заново, вернитесь к событию и откройте актуальный чек.', 'Your edits are still here. To start over, return to the event and reopen the receipt.')}</p>}
    </div>
  );

  return (
    <section ref={editor} className="receipt-editor" aria-label={tr('Редактор чека', 'Receipt editor')}>
      <div className="receipt-scroll" role="region" aria-label={tr('Содержимое чека', 'Receipt contents')} tabIndex={0}>
        <header className="receipt-header">
          <div className="receipt-header-top">
            <button className="receipt-back" type="button" disabled={busy} onClick={startBack}><ArrowLeft size={19} aria-hidden="true" />{tr('К событию', 'Back to event')}</button>
            <p className="receipt-event-title">{event.title}</p>
          </div>
          <div className="receipt-title">
            <h1>{isNew ? tr('Разделить чек', 'Split receipt') : tr('Изменить чек', 'Edit receipt')}</h1>
            {!isNew && <p className="receipt-reference">{tr(`Расход №${draft.number}`, `Expense #${draft.number}`)}</p>}
          </div>
        </header>

        <section className="receipt-items" aria-label={tr('Позиции чека', 'Receipt items')}>
          <div className="receipt-items-tools">
            <h2>{tr('Позиции', 'Items')} <span>{lines.length}</span></h2>
            {reduced > 0 && <button className="receipt-text-button" type="button" disabled={busy} onClick={() => setSheet({ kind: 'restore' })}>{tr('Вернуть всё', 'Restore all')}</button>}
            <div className="receipt-search">
              <Search size={18} aria-hidden="true" />
              <input type="search" aria-label={tr('Поиск по чеку', 'Search receipt')} placeholder={tr('Найти позицию', 'Find an item')} value={query} disabled={busy} onChange={(e) => setQuery(e.target.value)} />
              {query && <button className="receipt-icon" type="button" aria-label={tr('Очистить поиск', 'Clear search')} disabled={busy} onClick={() => setQuery('')}><X size={17} aria-hidden="true" /></button>}
            </div>
          </div>
          <div className="receipt-options receipt-filters" role="group" aria-label={tr('Фильтр позиций', 'Filter items')}>
            <button type="button" disabled={busy} aria-pressed={filter === 'all'} onClick={() => setFilter('all')}>{tr('Все', 'All')}</button>
            <button type="button" disabled={busy} aria-pressed={filter === 'included'} onClick={() => setFilter('included')}>{tr('Учтённые', 'Included')} <span>{included}</span></button>
            <button type="button" disabled={busy} aria-pressed={filter === 'private'} onClick={() => setFilter('private')}>{tr('Личные', 'Private')} <span>{privateCount}</span></button>
          </div>
          {visible.length > 0 ? (
            <ul className="receipt-lines">
              {visible.map(({ line, index }) => {
                const active = line.kept > 0;
                const shared = includedAmount(line);
                return (
                  <li className="receipt-line" data-private={!active} key={index}>
                    <button type="button" className="receipt-toggle" disabled={busy} aria-pressed={active} onClick={() => toggle(index, line)}>
                      <span className="receipt-check" aria-hidden="true">{active && <Check size={15} strokeWidth={2.8} />}</span>
                      <span>{line.name || tr(`Строка ${index + 1}`, `Line ${index + 1}`)}</span>
                    </button>
                    <button type="button" className="receipt-icon receipt-edit" disabled={busy} aria-label={tr(`Изменить: ${line.name}`, `Edit: ${line.name}`)} onClick={() => setSheet({ kind: 'row', index })}><Pencil size={17} aria-hidden="true" /></button>
                    <div className="receipt-row-total">
                      {active ? <><strong className="money">{moneyText(shared)}</strong><small>{shared === 0 ? tr('Округлено до нуля', 'Rounds to zero') : line.targets.length ? <><Users size={13} aria-hidden="true" />{tr(`Участники: ${line.targets.length}`, `${line.targets.length} selected`)}</> : tr('На всех', 'Shared by everyone')}</small></> :
                        <><strong className="receipt-private"><EyeOff size={14} aria-hidden="true" />{tr('Личная', 'Private')}</strong><small className="money">{moneyText(line.amount)}</small></>}
                    </div>
                    <div className="receipt-stepper" role="group" aria-label={tr(`Количество: ${line.name}`, `Quantity: ${line.name}`)}>
                      <button className="receipt-icon" type="button" disabled={busy || line.kept === 0} aria-label={tr(`Исключить одну единицу: ${line.name}`, `Keep one fewer: ${line.name}`)} onClick={() => changeLine(index, { ...line, kept: line.kept - 1 })}><Minus size={17} aria-hidden="true" /></button>
                      <span className="money"><span className="sr-only">{tr(`Учтено ${line.kept} из ${line.quantity}`, `${line.kept} of ${line.quantity} kept`)}</span><span aria-hidden="true">{line.kept}/{line.quantity}</span></span>
                      <button className="receipt-icon" type="button" disabled={busy || line.kept >= line.quantity} aria-label={tr(`Включить одну единицу: ${line.name}`, `Keep one more: ${line.name}`)} onClick={() => changeLine(index, { ...line, kept: line.kept + 1 })}><Plus size={17} aria-hidden="true" /></button>
                    </div>
                  </li>
                );
              })}
            </ul>
          ) : <p className="receipt-empty">{needle ? tr('Ничего не найдено.', 'No items match your search.') : tr('В этой группе нет позиций.', 'No items in this group.')}</p>}
        </section>

        <label className="field receipt-comment">
          {tr('Комментарий к расходу', 'Expense note')}
          <input value={comment} disabled={busy} onChange={(e) => setComment(e.target.value)} placeholder={isNew ? tr('Чек', 'Receipt') : undefined} />
        </label>
      </div>
      <footer className="receipt-dock">
        {((!sheet && errorNotice) || problem) && (
          <div className="receipt-dock-feedback" tabIndex={!sheet && error ? 0 : undefined}>
            {!sheet && errorNotice}
            {problem && <p id={problemId} className="receipt-dock-hint" role="status">{problem}</p>}
          </div>
        )}
        <div className="receipt-dock-main">
          <div className="receipt-dock-total">
            <span>{tr('Сумма к учёту', 'Shared total')}</span>
            <strong className="money" aria-live="polite">{moneyText(total)}</strong>
          </div>
          <button className="btn primary receipt-review-button" type="button" aria-describedby={problem ? problemId : undefined} disabled={!!problem || busy} onClick={() => setSheet({ kind: 'review' })}>
            <span>{tr('Проверить', 'Review')}</span> <ChevronRight size={17} aria-hidden="true" />
          </button>
        </div>
      </footer>

      {sheet?.kind === 'row' && (
        <ItemSheet key={sheet.index} index={sheet.index} line={lines[sheet.index]} seats={seats} event={event} tr={tr} close={close} apply={(line) => {
          if (line.quantity !== lines[sheet.index].quantity) toggleKept.current.delete(sheet.index);
          changeLine(sheet.index, line);
          close();
        }} />
      )}
      {sheet?.kind === 'restore' && (
        <Sheet title={tr('Вернуть все позиции?', 'Restore all items?')} label={tr('Закрыть', 'Close')} close={close} footer={<>
          <button className="btn" type="button" onClick={close}>{tr('Отмена', 'Cancel')}</button>
          <button className="btn primary" type="button" onClick={restoreAll}>{tr('Вернуть всё', 'Restore all')}</button>
        </>}>
          <p>{tr('Будут учтены все единицы, даже скрытые фильтром или поиском. Участники не изменятся.', 'Includes every unit, even on hidden lines. Sharing selections stay the same.')}</p>
          {privateCount > 0 && <p className="receipt-note"><EyeOff size={18} aria-hidden="true" />{tr(`После сохранения из личных в общие: ${privateCount}.`, `Private items to be shared on save: ${privateCount}.`)}</p>}
        </Sheet>
      )}
      {sheet?.kind === 'discard' && (
        <Sheet title={tr('Выйти из редактора?', 'Leave the editor?')} label={tr('Продолжить редактирование', 'Keep editing')} close={close} busy={busy} footer={<>
          <button className="btn" type="button" disabled={busy} onClick={close}>{tr('Остаться', 'Keep editing')}</button>
          <button className="btn danger" type="button" disabled={busy} onClick={leave}>{tr('Выйти', 'Leave')}</button>
        </>}>
          <p>{tr('Несохранённые правки будут потеряны.', 'Unsaved edits will be lost.')}</p>
        </Sheet>
      )}
      {sheet?.kind === 'review' && (
        <Sheet title={tr('Проверить чек', 'Review receipt')} label={tr('Назад к позициям', 'Back to items')} close={close} busy={busy} notice={errorNotice} footer={<>
          <button className="btn" type="button" disabled={busy} onClick={close}>{tr('Назад', 'Back')}</button>
          <button className="btn primary" type="button" disabled={busy || !!problem || error?.stale} onClick={() => { void save(); }}>
            {busy ? tr('Сохраняем…', 'Saving…') : tr('Сохранить', 'Save receipt')}
          </button>
        </>}>
          <div className="receipt-review-totals" data-comparison={totals.from !== undefined}>
            {totals.from !== undefined && <>
              <div><span>{isNew ? tr('Полная сумма чека', 'Full receipt total') : tr('Сохранённая сумма', 'Previously saved')}</span><strong className="money">{moneyText(totals.from)}</strong></div>
              <ArrowDown size={16} aria-hidden="true" />
            </>}
            <div><span>{tr('Сумма к учёту', 'Shared total')}</span><strong className="money">{moneyText(totals.to)}</strong></div>
          </div>
          {exclusions && <p className="receipt-review-count">{exclusions}</p>}
          {(sharedAgain > 0 || widened) && (
            <div className="receipt-note receipt-visibility">
              <EyeOff size={18} aria-hidden="true" />
              <div><strong>{tr('Видимость изменится', 'Sharing will change')}</strong>
                {sharedAgain > 0 && <p>{tr(`Из личных в общие: ${sharedAgain}. Участники увидят названия и учтённые суммы.`, `Private items becoming shared: ${sharedAgain}. Participants will see their names and included amounts.`)}</p>}
                {widened && <p>{tr('У некоторых позиций появятся новые участники.', 'Some items will be shared with additional people.')}</p>}
              </div>
            </div>
          )}
          {(changes.length > 0 || commentChanged) && <div className="receipt-review-changes">
            <h3>{tr('Изменения', 'Changes')}</h3>
            {changes.length > 0 && <ul>
              {changes.map(({ index, before, line, quantity, sharing }) => {
                const assignees = line.targets.map((id) => memberNames.get(id) || `#${id}`).join(', ');
                const status = before.kept === 0 && line.kept > 0 ? tr('Личная → учтённая', 'Private → included') :
                  before.kept > 0 && line.kept === 0 ? tr('Учтённая → личная', 'Included → private') : '';
                const detail = [
                  status,
                  quantity ? `${before.kept}/${before.quantity} → ${line.kept}/${line.quantity}` : '',
                  before.amount !== line.amount ? `${tr('Полная сумма:', 'Full total:')} ${moneyText(before.amount)} → ${moneyText(line.amount)}` : '',
                  sharing ? (assignees ? `${tr('Делят:', 'Shared by:')} ${assignees}` : tr('Делят все', 'Shared by everyone')) : '',
                ].filter(Boolean).join(' · ');
                return (
                  <li key={index}>
                    <strong>{before.name !== line.name ? <>{before.name} <ArrowRight size={13} aria-hidden="true" /> {line.name}</> : line.name}</strong>
                    {detail && <p>{detail}</p>}
                  </li>
                );
              })}
            </ul>}
            {commentChanged && <p>{tr('Новый комментарий:', 'New note:')} {finalComment}</p>}
          </div>}
        </Sheet>
      )}
    </section>
  );
}
