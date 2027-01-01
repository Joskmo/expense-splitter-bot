import { ArrowLeft, RefreshCw } from 'lucide-react';
import { useEffect, useLayoutEffect, useRef, useState } from 'react';
import { call } from '@/shared/api/client';
import { errorText } from '@/shared/api/errors';
import { t } from '@/shared/lib/i18n';
import type { AdminAccount, Lang } from '@/shared/api/contracts';
import './admin.css';

type Mutation = 'adminApprove' | 'adminBlock' | 'adminRestore';
type AdminInput = { action: 'adminList' } | { action: Mutation; account: number };
const filters = ['active', 'requests', 'blocked'] as const;
type Filter = (typeof filters)[number];
type Snapshot = { accounts: AdminAccount[]; capacity: number };
type Confirmation = { account: AdminAccount; action: Mutation };
type Roster =
  | { kind: 'loading' }
  | { kind: 'ready'; snapshot: Snapshot; notice?: Mutation | 'stale' }
  | { kind: 'error'; error: unknown; action: AdminInput['action']; changed?: boolean };

function pendingGuest(account: AdminAccount) {
  return !account.blocked && account.guest && account.requested;
}

function matchesFilter(account: AdminAccount, filter: Filter) {
  if (filter === 'requests') return pendingGuest(account);
  return filter === 'blocked' ? account.blocked : !account.blocked;
}

async function readAccess(input: AdminInput): Promise<Snapshot> {
  const { accounts, capacity } = await call(input);
  if (!Array.isArray(accounts) || typeof capacity !== 'number' || !Number.isSafeInteger(capacity) || capacity < 1
    || !accounts.every((account) => account && Number.isSafeInteger(account.id) && account.id > 0
      && typeof account.name === 'string' && typeof account.blocked === 'boolean'
      && typeof account.guest === 'boolean' && typeof account.requested === 'boolean')) {
    throw new Error('unavailable');
  }
  return { accounts, capacity };
}

export function accountError(error: unknown, lang: Lang, action: AdminInput['action']) {
  if (error instanceof Error && error.message === 'stale') {
    return t(lang, 'Данные аккаунта изменились. Обновите список.', 'The account changed. Refresh the list.');
  }
  if (action === 'adminRestore' && error instanceof Error && error.message === 'limited') {
    return t(lang, 'Нет свободных мест для аккаунтов.', 'There are no account seats left.');
  }
  return errorText(error, lang);
}

export function Admin({ lang, onBack }: { lang: Lang; onBack: () => void }) {
  const [roster, setRoster] = useState<Roster>({ kind: 'loading' });
  const [filter, setFilter] = useState<Filter>('active');
  const [query, setQuery] = useState('');
  const [confirmation, setConfirmation] = useState<Confirmation | null>(null);
  const initialRead = useRef<Promise<Snapshot> | null>(null);
  const mounted = useRef(false);
  const pending = useRef(false);
  const heading = useRef<HTMLHeadingElement>(null);
  const confirming = confirmation !== null;

  useEffect(() => {
    mounted.current = true;
    let active = true;
    // StrictMode can subscribe twice to the same initial read.
    initialRead.current ??= readAccess({ action: 'adminList' });
    void initialRead.current.then(
      (snapshot) => { if (active) setRoster({ kind: 'ready', snapshot }); },
      (error: unknown) => { if (active) setRoster({ kind: 'error', error, action: 'adminList' }); },
    );
    return () => { active = false; mounted.current = false; };
  }, []);

  useLayoutEffect(() => {
    window.scrollTo(0, 0);
    heading.current?.focus({ preventScroll: true });
  }, [confirming]);

  async function run(input: AdminInput) {
    if (pending.current || roster.kind === 'loading') return;
    pending.current = true;
    setConfirmation(null);
    setRoster({ kind: 'loading' });
    try {
      const snapshot = await readAccess(input);
      if (mounted.current) setRoster({ kind: 'ready', snapshot, notice: input.action === 'adminList' ? undefined : input.action });
    } catch (error) {
      if (!mounted.current) return;
      if (input.action !== 'adminList' && error instanceof Error && error.message === 'stale') {
        // Refresh the roster, but never retry a mutation without a new confirmation.
        try {
          const snapshot = await readAccess({ action: 'adminList' });
          if (mounted.current) setRoster({ kind: 'ready', snapshot, notice: 'stale' });
        } catch (refreshError) {
          if (mounted.current) setRoster({ kind: 'error', error: refreshError, action: 'adminList', changed: true });
        }
      } else {
        setRoster({ kind: 'error', error, action: input.action });
      }
    } finally {
      pending.current = false;
    }
  }

  const labels = {
    active: t(lang, 'Активные', 'Active'),
    requests: t(lang, 'Запросы', 'Requests'),
    blocked: t(lang, 'Заблокированные', 'Blocked'),
    adminApprove: t(lang, 'Одобрить запрос', 'Approve request'),
    adminBlock: t(lang, 'Заблокировать', 'Block access'),
    adminRestore: t(lang, 'Восстановить доступ', 'Restore access'),
  };
  const notices = {
    adminApprove: t(lang, 'Запрос одобрен.', 'Request approved.'),
    adminBlock: t(lang, 'Доступ заблокирован.', 'Access blocked.'),
    adminRestore: t(lang, 'Доступ восстановлен.', 'Access restored.'),
    stale: t(lang, 'Данные аккаунта изменились. Список обновлён; действие не выполнено.',
      'The account changed. The list was refreshed; no action was taken.'),
  };
  const normalizedQuery = query.trim().toLocaleLowerCase(lang);
  const snapshot = roster.kind === 'ready' ? roster.snapshot : null;
  const active = snapshot ? 1 + snapshot.accounts.filter((account) => !account.blocked).length : 0;
  const visible = snapshot?.accounts.filter((account) => matchesFilter(account, filter)
    && (account.name.toLocaleLowerCase(lang).includes(normalizedQuery) || String(account.id).includes(normalizedQuery)));

  function accountName(account: AdminAccount) {
    return account.name.trim() || t(lang, 'Без имени', 'Unnamed account');
  }

  return (
    <section className="access-admin stack" aria-labelledby="access-admin-title">
      <header className="notebook-header">
        <button type="button" className="btn notebook-back" onClick={confirmation ? () => setConfirmation(null) : onBack}>
          <ArrowLeft size={18} aria-hidden="true" />
          {confirmation ? t(lang, 'К аккаунтам', 'Back to accounts') : t(lang, 'К событиям', 'Back to events')}
        </button>
        <h1 id="access-admin-title" ref={heading} tabIndex={-1}>
          {confirmation ? labels[confirmation.action] : t(lang, 'Управление доступом', 'Manage access')}
        </h1>
      </header>
      {confirmation ? (
        <div className="panel stack">
          <p>{t(lang, 'Подтвердите действие для аккаунта:', 'Confirm this action for:')} <strong><bdi>{accountName(confirmation.account)}</bdi></strong>
            {' '}(<bdi>Telegram ID: {confirmation.account.id}</bdi>).</p>
          {confirmation.action === 'adminBlock' && <p className="muted">
            {t(lang, 'Аккаунт потеряет доступ к боту и приложению.', 'The account will lose access to the bot and the app.')}
          </p>}
          <div className="access-admin-actions">
            <button type="button" className="btn" onClick={() => setConfirmation(null)}>{t(lang, 'Отмена', 'Cancel')}</button>
            <button type="button" className={`btn ${confirmation.action === 'adminBlock' ? 'danger' : 'primary'}`}
              onClick={() => void run({ action: confirmation.action, account: confirmation.account.id })}>
              {t(lang, 'Подтвердить', 'Confirm')}
            </button>
          </div>
        </div>
      ) : (
        <>
          <p className="muted">{t(lang, 'Чтобы выдать или отозвать приглашения, используйте', 'To issue or revoke invites, use')}
            {' '}<code>/admin</code>{' '}{t(lang, 'в чате с ботом.', 'in the bot chat.')}</p>
          <button type="button" className="btn notebook-back" disabled={roster.kind === 'loading'} onClick={() => void run({ action: 'adminList' })}>
            <RefreshCw size={17} aria-hidden="true" /> {t(lang, 'Обновить', 'Refresh')}
          </button>
          {roster.kind === 'loading' && <p className="panel muted" role="status">{t(lang, 'Загрузка…', 'Loading…')}</p>}
          {roster.kind === 'error' && <div className="panel stack" role="alert">
            {roster.changed && <p>{t(lang, 'Данные аккаунта изменились, но список не удалось обновить.', 'The account changed, but the list couldn’t be refreshed.')}</p>}
            <p className="error">{accountError(roster.error, lang, roster.action)}</p>
          </div>}
          {roster.kind === 'ready' && roster.notice && <p role="status" className="panel">{notices[roster.notice]}</p>}
          {snapshot && visible && (
            <>
              <dl className="panel access-admin-capacity">
                <div>
                  <dt>{t(lang, 'Активные (с администратором)', 'Active (including admin)')}</dt>
                  <dd className="money">{active} / {snapshot.capacity}</dd>
                </div>
                <div>
                  <dt>{t(lang, 'Свободные места', 'Seats left')}</dt>
                  <dd className="money">{Math.max(0, snapshot.capacity - active)}</dd>
                </div>
              </dl>
              <div className="panel stack">
                <label className="field">
                  {t(lang, 'Поиск по имени или ID', 'Search by name or ID')}
                  <input type="search" value={query} onChange={(e) => setQuery(e.currentTarget.value)} autoComplete="off" />
                </label>
                <div className="access-admin-actions" role="group" aria-label={t(lang, 'Фильтр аккаунтов', 'Account filter')}>
                  {filters.map((value) => (
                    <button type="button" key={value} className={`btn${filter === value ? ' primary' : ''}`}
                      aria-pressed={filter === value} onClick={() => setFilter(value)}>{labels[value]}</button>
                  ))}
                </div>
              </div>
              {visible.length === 0 ? (
                <p className="panel muted" role="status">{t(lang, 'Нет подходящих аккаунтов.', 'No matching accounts.')}</p>
              ) : (
                <ul className="access-admin-list stack">
                  {visible.map((account) => (
                    <li key={account.id} className="panel stack">
                      <div>
                        <h2><bdi>{accountName(account)}</bdi></h2>
                        <p className="muted money"><bdi>Telegram ID: {account.id}</bdi></p>
                      </div>
                      <p><span className="chip">{account.blocked ? labels.blocked
                        : pendingGuest(account) ? t(lang, 'Запрос на роль организатора', 'Host request pending')
                          : account.guest ? t(lang, 'Гость', 'Guest') : t(lang, 'Организатор', 'Host')}</span></p>
                      <div className="access-admin-actions">
                        {pendingGuest(account) && <button type="button" className="btn"
                          onClick={() => setConfirmation({ account, action: 'adminApprove' })}>{labels.adminApprove}</button>}
                        {account.blocked ? (
                          <button type="button" className="btn" onClick={() => setConfirmation({ account, action: 'adminRestore' })}>{labels.adminRestore}</button>
                        ) : (
                          <button type="button" className="btn danger" onClick={() => setConfirmation({ account, action: 'adminBlock' })}>{labels.adminBlock}</button>
                        )}
                      </div>
                    </li>
                  ))}
                </ul>
              )}
            </>
          )}
        </>
      )}
    </section>
  );
}
