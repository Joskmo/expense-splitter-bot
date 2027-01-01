import { ArrowLeft, ArrowLeftRight, ChartPie, List, Pencil, ReceiptText, RefreshCw, Settings, Users, Wallet } from 'lucide-react';
import { useLayoutEffect, useRef, useState } from 'react';
import { t } from '@/shared/lib/i18n';
import type { Draft } from '@/shared/api/contracts';
import { EventExpenseDetail, EventHistory } from '@/features/expenses/EventHistory';
import type { ExpenseFilter } from '@/features/expenses/EventHistory';
import { EventAnalytics, EventTransfers } from './EventInsights';
import { EventAddMember, EventInvite, EventSettings } from '@/features/participants/EventManage';
import { EventManual } from '@/features/expenses/EventManual';
import { EventPeople } from '@/features/participants/EventPeople';
import { EventScan } from '@/features/receipts/scan/EventScan';
import { EventSubhead } from '@/entities/event/EventControls';
import { EventWriteLock } from '@/entities/event/useEventRequest';
import { balanceLabel, eventMoney } from '@/entities/event/format';
import type { EventContext } from '@/entities/event/useEventRequest';
import './event.css';

type EventViewProps = EventContext & {
  onBack: () => void;
  onEdit: (draft: Draft) => void;
  onNavigate?: () => void;
  onRefresh: () => Promise<void>;
  refreshError?: string;
};
type Pending = 'saving' | 'refreshing';
type Tab = 'history' | 'transfers' | 'people' | 'analytics';
type Screen =
  | { kind: 'overview' | 'scan' | 'addMember' | 'settings' }
  | { kind: 'manual'; fromScan?: boolean }
  | { kind: 'expense' | 'editManual'; number: number }
  | { kind: 'invite'; url: string };

export function EventView(props: EventViewProps) {
  return <EventScreen key={props.event.id} {...props} />;
}

function EventScreen(props: EventViewProps) {
  const { event, lang, onBack, onEdit, onNavigate, onRefresh, onUpdate, refreshError } = props;
  const [tab, setTab] = useState<Tab>('history');
  const [screen, setScreen] = useState<Screen>({ kind: 'overview' });
  const [filter, setFilter] = useState<ExpenseFilter>('active');
  const [query, setQuery] = useState('');
  const [pending, setPending] = useState<Pending | null>(null);
  const locked = useRef(false);
  const context = { event, lang, onUpdate };
  const overviewScroll = useRef(0);
  const surface = useRef<HTMLDivElement>(null);
  const screenKind = screen.kind;
  const canRecord = event.members.some((member) => member.id === event.me && member.active && member.linked);

  useLayoutEffect(() => {
    if (screenKind === 'overview') window.scrollTo(0, overviewScroll.current);
    else {
      window.scrollTo(0, 0);
      surface.current?.querySelector<HTMLElement>('.event-subhead h2')?.focus({ preventScroll: true });
    }
  }, [screenKind]);

  function acquire(operation: Pending) {
    if (locked.current) return null;
    // Guard immediately, before React renders the inert surface.
    locked.current = true;
    setPending(operation);
    return () => {
      locked.current = false;
      setPending(null);
    };
  }

  async function refresh() {
    const release = acquire('refreshing');
    if (!release) return;
    try {
      await onRefresh();
    } finally {
      release();
    }
  }

  function navigateTo(next: () => void) {
    if (locked.current) return;
    onNavigate?.();
    next();
  }

  function navigate(next: Screen) {
    navigateTo(() => {
      if (screen.kind === 'overview' && next.kind !== 'overview') overviewScroll.current = window.scrollY;
      setScreen(next);
    });
  }

  function selectTab(next: Tab) {
    navigateTo(() => setTab(next));
  }

  function edit(draft: Draft) {
    navigateTo(() => onEdit(draft));
  }

  const overview = () => navigate({ kind: 'overview' });
  const showInvite = (url: string) => navigate({ kind: 'invite', url });
  const showNewExpense = () => {
    setTab('history');
    setFilter('active');
    setQuery('');
    overviewScroll.current = 0;
    overview();
  };

  function renderScreen() {
    switch (screen.kind) {
      case 'expense':
        return <EventExpenseDetail key={screen.number} {...context} number={screen.number} onBack={overview} onEdit={edit}
          onManualEdit={() => navigate({ kind: 'editManual', number: screen.number })} />;
      case 'editManual': {
        const expense = event.expenses.find((item) => item.number === screen.number && item.mine && !item.receipt && !item.deleted);
        const back = () => navigate({ kind: 'expense', number: screen.number });
        if (expense) return <EventManual key={`edit-${expense.number}`} {...context} expense={expense} onBack={back} />;
        return <div className="stack"><EventSubhead lang={lang} title={t(lang, 'Изменить расход', 'Edit expense')} onBack={back} /><p className="panel event-empty muted">{t(lang, 'Этот расход больше нельзя изменить.', 'This expense can no longer be edited.')}</p></div>;
      }
      case 'scan':
        if (canRecord) return <EventScan {...context} onBack={overview} onManual={() => navigate({ kind: 'manual', fromScan: true })} onEdit={edit} />;
        break;
      case 'manual':
        if (canRecord) return <EventManual key="new-manual" {...context} onBack={screen.fromScan ? () => navigate({ kind: 'scan' }) : overview} onSaved={showNewExpense} />;
        break;
      case 'settings':
        if (event.owner) return <EventSettings {...context} onBack={overview} />;
        break;
      case 'addMember':
        if (event.owner) return <EventAddMember {...context} onBack={overview} onInvite={showInvite} />;
        break;
      case 'invite':
        if (event.owner) return <EventInvite lang={lang} url={screen.url} onBack={overview} />;
        break;
      case 'overview': {
        const tabs = [
          ['history', List, t(lang, 'Расходы', 'Expenses')],
          ['transfers', ArrowLeftRight, t(lang, 'Расчёты', 'Transfers')],
          ['people', Users, t(lang, 'Люди', 'People')],
          ['analytics', ChartPie, t(lang, 'Статистика', 'Analytics')],
        ] as const;
        return (
          <>
            <header className="event-topbar between">
              <button type="button" className="btn event-list-back" onClick={() => navigateTo(onBack)}><ArrowLeft size={18} aria-hidden="true" />{t(lang, 'К событиям', 'Back to events')}</button>
              {event.owner && <button type="button" className="icon" onClick={() => navigate({ kind: 'settings' })} aria-label={t(lang, 'Настройки события', 'Event settings')}><Settings size={19} aria-hidden="true" /></button>}
            </header>
            <section className="event-hero" aria-labelledby="event-title">
              <div className="event-hero-main">
                <div className="event-hero-context row"><span>{event.currency}</span><span className="row"><Users size={15} aria-hidden="true" />{event.people}<span className="sr-only"> {t(lang, 'участников', 'participants')}</span></span></div>
                <h1 id="event-title">{event.title}</h1>
                <p className="event-kicker">{t(lang, 'Общие расходы', 'Total spent')}</p>
                <p className="event-hero-amount money">{eventMoney(event, event.total)}</p>
              </div>
              <div className="event-hero-balance">
                <span className="event-glyph"><Wallet size={19} aria-hidden="true" /></span>
                <span className="event-copy">
                  <span className="event-kicker">{t(lang, 'Ваш баланс', 'Your balance')}</span>
                  <strong>{balanceLabel(event.balance, lang)}</strong>
                </span>
                <strong className={`event-personal-amount money ${event.balance > 0 ? 'event-credit' : event.balance < 0 ? 'event-debit' : ''}`}>{eventMoney(event, Math.abs(event.balance))}</strong>
              </div>
            </section>
            {canRecord && (
              <div className="event-quick-actions">
                <button type="button" className="btn primary" onClick={() => navigate({ kind: 'scan' })}><ReceiptText size={19} aria-hidden="true" />{t(lang, 'Добавить чек', 'Add receipt')}</button>
                <button type="button" className="btn" onClick={() => navigate({ kind: 'manual' })}><Pencil size={18} aria-hidden="true" />{t(lang, 'Вручную', 'Enter manually')}</button>
              </div>
            )}
            <nav className="event-tabs panel" aria-label={t(lang, 'Разделы события', 'Event sections')}>
              {tabs.map(([value, Icon, label]) => (
                <button key={value} type="button" aria-pressed={tab === value} onClick={() => selectTab(value)}>
                  <Icon size={20} aria-hidden="true" /><span>{label}</span>
                </button>
              ))}
            </nav>
            <div className="event-feedback">
              <button type="button" className="btn" onClick={() => void refresh()} disabled={pending === 'refreshing'}>
                <RefreshCw size={17} aria-hidden="true" />
                {pending === 'refreshing' ? t(lang, 'Обновляем…', 'Refreshing…') : t(lang, 'Обновить событие', 'Refresh event')}
              </button>
              {refreshError && <p className="error" role="alert">{refreshError}</p>}
            </div>
            {tab === 'history' && <EventHistory event={event} lang={lang} filter={filter} query={query} onFilter={setFilter} onQuery={setQuery} onSelect={(number) => navigate({ kind: 'expense', number })} />}
            {tab === 'transfers' && <EventTransfers event={event} lang={lang} />}
            {tab === 'people' && <EventPeople {...context} onAdd={() => navigate({ kind: 'addMember' })} onInvite={showInvite} />}
            {tab === 'analytics' && <EventAnalytics event={event} lang={lang} />}
          </>
        );
      }
    }
    return <div className="stack"><EventSubhead lang={lang} title={t(lang, 'Действие недоступно', 'Action unavailable')} onBack={overview} /><p className="panel muted">{t(lang, 'У вас больше нет доступа к этому действию.', 'You no longer have permission for this action.')}</p></div>;
  }

  return (
    <EventWriteLock.Provider value={() => acquire('saving')}>
      <p className="sr-only" role="status" aria-live="polite">
        {pending === 'saving' ? t(lang, 'Сохраняем изменения…', 'Saving changes…') : pending === 'refreshing' ? t(lang, 'Обновляем событие…', 'Refreshing event…') : ''}
      </p>
      <div className="event-surface stack" ref={surface} inert={pending !== null}>{renderScreen()}</div>
    </EventWriteLock.Provider>
  );
}
