import { CalendarDays, ChevronRight, Pencil, ReceiptText, RotateCcw, Search, Trash2 } from 'lucide-react';
import { useState } from 'react';
import { call } from '@/shared/api/client';
import { t } from '@/shared/lib/i18n';
import type { Draft, Expense, Lang } from '@/shared/api/contracts';
import { EventConfirm, EventFeedback, EventProgress, EventSubhead } from '@/entities/event/EventControls';
import { eventMoney, seatName } from '@/entities/event/format';
import { useEventRequest } from '@/entities/event/useEventRequest';
import type { EventContext } from '@/entities/event/useEventRequest';

export type ExpenseFilter = 'active' | 'receipts' | 'deleted';

type HistoryProps = Pick<EventContext, 'event' | 'lang'> & {
  filter: ExpenseFilter;
  query: string;
  onFilter: (filter: ExpenseFilter) => void;
  onQuery: (query: string) => void;
  onSelect: (number: number) => void;
};

function expenseTitle(expense: Expense, lang: Lang) {
  return expense.comment || (expense.receipt ? t(lang, 'Чек', 'Receipt') : t(lang, 'Ручной расход', 'Manual expense'));
}

function expenseDate(created: string, lang: Lang) {
  if (!created) return '';
  const date = new Date(created);
  return Number.isNaN(date.valueOf()) ? '' : new Intl.DateTimeFormat(lang, { dateStyle: 'medium' }).format(date);
}

export function EventHistory({ event, lang, filter, query, onFilter, onQuery, onSelect }: HistoryProps) {
  const filters = [
    ['active', t(lang, 'Активные', 'Active')],
    ['receipts', t(lang, 'Чеки', 'Receipts')],
    ['deleted', t(lang, 'Удалённые', 'Deleted')],
  ] as const;
  const needle = query.trim().toLocaleLowerCase(lang);
  const expenses = event.expenses.filter((expense) => {
    if (filter === 'deleted' ? !expense.deleted : expense.deleted) return false;
    if (filter === 'receipts' && !expense.receipt) return false;
    if (!needle) return true;
    return [expense.comment, seatName(event, expense.payer, lang), ...expense.items.map((item) => item.name)]
      .some((value) => value.toLocaleLowerCase(lang).includes(needle));
  });

  return (
    <section className="stack" aria-label={t(lang, 'История расходов', 'Expense history')}>
      <label className="event-search">
        <Search size={18} aria-hidden="true" />
        <span className="sr-only">{t(lang, 'Поиск по товару, комментарию или плательщику', 'Search by item, comment or payer')}</span>
        <input type="search" value={query} onChange={(e) => onQuery(e.target.value)} placeholder={t(lang, 'Товар, комментарий, плательщик', 'Item, comment or payer')} />
      </label>
      <div className="event-filters row" role="group" aria-label={t(lang, 'Фильтр расходов', 'Filter expenses')}>
        {filters.map(([value, label]) => (
          <button key={value} className="btn" type="button" aria-pressed={filter === value} onClick={() => onFilter(value)}>{label}</button>
        ))}
      </div>
      {expenses.length ? (
        <ul className="panel event-list" aria-label={t(lang, 'Расходы', 'Expenses')}>
          {expenses.map((expense) => {
            const Icon = expense.receipt ? ReceiptText : Pencil;
            const date = expenseDate(expense.created, lang);
            return (
              <li key={expense.number}>
                <button className="event-expense-row" type="button" onClick={() => onSelect(expense.number)}>
                  <span className="event-glyph"><Icon size={18} aria-hidden="true" /></span>
                  <span className="event-copy">
                    <strong>{expenseTitle(expense, lang)}</strong>
                    <small className="muted">{seatName(event, expense.payer, lang)}{date ? ` · ${date}` : ''}</small>
                  </span>
                  <span className="event-expense-value">
                    <strong className="money">{eventMoney(event, expense.amount)}</strong>
                    <small className="muted">#{expense.number}</small>
                  </span>
                  <ChevronRight className="event-chevron" size={17} aria-hidden="true" />
                </button>
              </li>
            );
          })}
        </ul>
      ) : (
        <p className="panel event-empty muted">{needle ? t(lang, 'Ничего не найдено.', 'No matching expenses.') : filter === 'deleted' ? t(lang, 'Удалённых расходов нет.', 'No deleted expenses.') : filter === 'receipts' ? t(lang, 'Активных чеков нет.', 'No active receipts.') : t(lang, 'Расходов пока нет.', 'No expenses yet.')}</p>
      )}
    </section>
  );
}

type ExpenseAction = 'delete' | 'restore' | 'purge';

type DetailProps = EventContext & {
  number: number;
  onBack: () => void;
  onManualEdit: () => void;
  onEdit: (draft: Draft) => void;
};

export function EventExpenseDetail(props: DetailProps) {
  const { event, lang, number, onBack, onEdit, onManualEdit, onUpdate } = props;
  const expense = event.expenses.find((item) => item.number === number);
  const [confirm, setConfirm] = useState<{ action: ExpenseAction; version: number } | null>(null);
  const [showEditFeedback, setShowEditFeedback] = useState(false);
  const request = useEventRequest();
  const heading = <EventSubhead lang={lang} title={`${t(lang, 'Расход', 'Expense')} #${number}`} onBack={onBack} />;
  if (!expense) return <div className="stack">{heading}<p className="panel event-empty muted">{t(lang, 'Этот расход больше недоступен.', 'This expense is no longer available.')}</p></div>;

  const date = expenseDate(expense.created, lang);
  const isPayer = expense.mine;
  const canPurge = expense.receipt && (isPayer || event.owner);
  const labels = {
    delete: t(lang, 'Удалить', 'Delete'),
    restore: t(lang, 'Восстановить', 'Restore'),
    purge: t(lang, 'Удалить навсегда', 'Delete permanently'),
  };
  const confirmation = {
    delete: t(lang, 'Расход перестанет учитываться в расчётах. Его можно восстановить.', 'This expense will no longer count toward balances. You can restore it later.'),
    restore: t(lang, 'Расход снова будет учитываться в расчётах.', 'This expense will count toward balances again.'),
    purge: t(lang, 'Чек, его позиции и история изменений будут удалены без возможности восстановления.', 'The receipt, its items, and its revision history will be permanently removed.'),
  };

  function ask(action: ExpenseAction) {
    if (!expense) return;
    setShowEditFeedback(false);
    request.clearError();
    setConfirm({ action, version: expense.version });
  }

  async function apply() {
    if (!confirm || !expense || confirm.version !== expense.version) return;
    const output = await request.write({ action: confirm.action, eventId: event.id, number, version: confirm.version }, onUpdate);
    if (!output) return;
    setConfirm(null);
    if (confirm.action === 'purge') onBack();
  }

  async function beginEdit() {
    if (!expense || expense.deleted || !expense.mine) return;
    if (!expense.receipt) {
      onManualEdit();
      return;
    }
    setShowEditFeedback(true);
    const output = await request.run(async (signal) => {
      const result = await call({ action: 'draft', eventId: event.id, number }, signal);
      if (!result.draft) throw new Error('unavailable');
      return result;
    });
    if (output?.draft) {
      onUpdate(output);
      onEdit(output.draft);
    }
  }

  const confirmationCurrent = confirm !== null && confirm.version === expense.version && !(
    confirm.action === 'purge' ? !canPurge : !isPayer || expense.deleted !== (confirm.action === 'restore')
  );
  const canEdit = isPayer && !expense.deleted && !confirmationCurrent;
  const editAboveItems = expense.receipt && canEdit;
  const editButton = canEdit && <button className="btn primary" type="button" disabled={request.busy} onClick={() => void beginEdit()}><Pencil size={17} aria-hidden="true" />{t(lang, 'Редактировать', 'Edit')}</button>;
  const feedback = (
    <>
      {request.busy && <EventProgress lang={lang} />}
      <EventFeedback lang={lang} error={request.error} onRefresh={() => { setConfirm(null); void request.refresh(props); }} />
    </>
  );
  const feedbackAboveItems = editAboveItems && showEditFeedback;

  return (
    <div className="stack">
      {heading}
      <section className="panel stack event-detail">
        <div className="event-detail-meta row">
          <span className="chip">{expense.receipt ? t(lang, 'Чек', 'Receipt') : t(lang, 'Вручную', 'Manual')}</span>
          {expense.deleted && <span className="chip event-deleted">{t(lang, 'Удалён', 'Deleted')}</span>}
        </div>
        <div>
          <p className="event-kicker">{t(lang, 'Сумма расхода', 'Expense amount')}</p>
          <p className="event-detail-amount money">{eventMoney(event, expense.amount)}</p>
          {expense.comment && <p className="event-comment">{expense.comment}</p>}
        </div>
        <dl className="event-detail-data">
          <div className="between"><dt>{t(lang, 'Плательщик', 'Paid by')}</dt><dd>{seatName(event, expense.payer, lang)}</dd></div>
          {date && <div className="between"><dt className="row"><CalendarDays size={16} aria-hidden="true" />{t(lang, 'Дата', 'Date')}</dt><dd><time dateTime={expense.created}>{date}</time></dd></div>}
          <div className="between"><dt>{t(lang, 'Ваша доля', 'Your share')}</dt><dd className="money">{eventMoney(event, expense.share)}</dd></div>
        </dl>
        {expense.deleted && <p className="muted">{t(lang, 'Удалённый расход не учитывается в текущем балансе.', 'This deleted expense is not included in the current balance.')}</p>}
      </section>
      {editAboveItems && <div className="event-button-row">{editButton}</div>}
      {feedbackAboveItems && feedback}
      {expense.receipt && expense.items.length > 0 && (
        <section className="panel stack">
          <h3>{t(lang, 'Учтённые позиции', 'Included items')}</h3>
          <ul className="event-list event-item-list">
            {expense.items.map((item, index) => (
              <li key={index} className="event-item between">
                <div className="event-copy">
                  <strong>{item.name} <small className="muted">×{item.quantity}</small></strong>
                  <small className="muted">{item.targets.length ? item.targets.map((id) => seatName(event, id, lang)).join(', ') : t(lang, 'Для всех', 'Everyone')}</small>
                </div>
                <strong className="money">{eventMoney(event, item.amount)}</strong>
              </li>
            ))}
          </ul>
        </section>
      )}
      {confirm && confirmationCurrent ? (
        <EventConfirm lang={lang} text={confirmation[confirm.action]} label={labels[confirm.action]} danger={confirm.action !== 'restore'} disabled={request.busy}
          onConfirm={() => void apply()} onCancel={() => { request.clearError(); setConfirm(null); }} />
      ) : (
        <div className="event-button-row">
          {!editAboveItems && editButton}
          {isPayer && <button className="btn" type="button" disabled={request.busy} onClick={() => ask(expense.deleted ? 'restore' : 'delete')}>
            {expense.deleted ? <RotateCcw size={17} aria-hidden="true" /> : <Trash2 size={17} aria-hidden="true" />}{labels[expense.deleted ? 'restore' : 'delete']}
          </button>}
          {canPurge && <button className="btn danger" type="button" disabled={request.busy} onClick={() => ask('purge')}>{labels.purge}</button>}
        </div>
      )}
      {!feedbackAboveItems && feedback}
    </div>
  );
}
