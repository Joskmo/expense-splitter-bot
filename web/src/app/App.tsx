import { ArrowLeft, Check, WalletCards } from 'lucide-react';
import { useEffect, useLayoutEffect, useRef, useState } from 'react';
import { call } from '@/shared/api/client';
import { errorText } from '@/shared/api/errors';
import { tg } from '@/shared/telegram/webApp';
import { EventView } from '@/pages/event/EventView';
import { Home } from '@/pages/home/Home';
import { t } from '@/shared/lib/i18n';
import { ReceiptEditor } from '@/features/receipts/editor/ReceiptEditor';
import type { Draft, EventData, Lang, Output } from '@/shared/api/contracts';

type Target =
  | { action: 'list' }
  | { action: 'open'; eventId: string }
  | { action: 'draft'; eventId: string; draftId: string }
  | { action: 'draft'; eventId: string; number: number }
  | { action: 'invalid' };

type Loading = { kind: 'loading'; target: Target };
type EventPage = {
  kind: 'event'; event: EventData; visit: object; saved?: boolean;
  refresh?: { kind: 'loading' } | { kind: 'error'; error: unknown };
};
type Page =
  | Loading
  | { kind: 'error'; target: Target; error: unknown }
  | { kind: 'home' }
  | { kind: 'create' }
  | EventPage
  | { kind: 'editor'; event: EventData; draft: Draft };

type Overview = Pick<Output, 'language' | 'canCreate' | 'events' | 'suggestedCurrency' | 'admin'>;
type State = { page: Page; overview: Overview | null };

function entryTarget(search: string): Target {
  const params = new URLSearchParams(search);
  const eventId = params.get('event');
  const draftId = params.get('draft');
  const expense = params.get('expense');

  if (['event', 'draft', 'expense'].some((key) => params.getAll(key).length > 1)) return { action: 'invalid' };
  if (eventId === null && draftId === null && expense === null) return { action: 'list' };
  if (!eventId || (draftId !== null && expense !== null)) return { action: 'invalid' };
  if (draftId !== null) return draftId ? { action: 'draft', eventId, draftId } : { action: 'invalid' };
  if (expense !== null) {
    const number = Number(expense);
    if (!/^[1-9][0-9]*$/.test(expense) || !Number.isSafeInteger(number)) return { action: 'invalid' };
    return { action: 'draft', eventId, number };
  }
  return { action: 'open', eventId };
}

function clearEntry(includeEvent: boolean) {
  const url = new URL(window.location.href);
  const previous = url.search;
  if (includeEvent) url.searchParams.delete('event');
  url.searchParams.delete('draft');
  url.searchParams.delete('expense');
  if (url.search !== previous) window.history.replaceState(window.history.state, '', url);
}

function overviewOf({ language, canCreate, events, suggestedCurrency, admin }: Output): Overview {
  return { language, canCreate, events, suggestedCurrency, admin };
}

function eventPage(event: EventData, saved = false): EventPage {
  return { kind: 'event', event, visit: {}, saved };
}

function loading(target: Target): Loading {
  return { kind: 'loading', target };
}

async function readTarget(target: Target): Promise<State> {
  if (target.action === 'invalid') throw new Error('Invalid entry link');
  const output = await call(target);
  const overview = overviewOf(output);
  if (target.action === 'list') return { page: { kind: 'home' }, overview };
  if (output.event?.id !== target.eventId) throw new Error('Missing event');
  if (target.action === 'open') return { page: eventPage(output.event), overview };
  if (!output.draft) throw new Error('Missing receipt draft');
  return { page: { kind: 'editor', event: output.event, draft: output.draft }, overview };
}

export function App() {
  const telegram = tg();
  const signed = Boolean(telegram?.initData);
  const [state, setState] = useState<State>(() => ({
    page: loading(entryTarget(window.location.search)),
    overview: null,
  }));
  const { page, overview } = state;
  const lang: Lang = overview?.language ?? (navigator.language.toLowerCase().split('-')[0] === 'ru' ? 'ru' : 'en');
  const pendingRead = useRef<{ page: Loading; result: Promise<State> } | null>(null);

  useEffect(() => {
    document.documentElement.lang = lang;
  }, [lang]);

  useEffect(() => {
    if (!signed || !telegram) return;
    const root = document.documentElement;
    function applyTheme() {
      const scheme = telegram?.colorScheme;
      if (scheme === 'light' || scheme === 'dark') root.dataset.theme = scheme;
      else delete root.dataset.theme;
    }
    applyTheme();
    telegram.onEvent?.('themeChanged', applyTheme);
    telegram.ready?.();
    telegram.expand?.();
    // In-app Back respects the current subview and the receipt discard dialog.
    telegram.BackButton?.hide();
    return () => {
      telegram.offEvent?.('themeChanged', applyTheme);
      delete root.dataset.theme;
    };
  }, [signed, telegram]);

  useEffect(() => {
    if (!signed || page.kind !== 'loading') {
      pendingRead.current = null;
      return;
    }
    // StrictMode can re-subscribe to the same entry load; do not send it twice.
    if (pendingRead.current?.page !== page) pendingRead.current = { page, result: readTarget(page.target) };
    let active = true;
    void pendingRead.current.result.then(
      (next) => {
        if (active) setState((current) => current.page === page ? next : current);
      },
      (error: unknown) => {
        if (active) setState((current) => current.page === page
          ? { ...current, page: { kind: 'error', target: page.target, error } }
          : current);
      },
    );
    return () => { active = false; };
  }, [page, signed]);

  const pageKind = page.kind;
  useLayoutEffect(() => {
    window.scrollTo(0, 0);
  }, [pageKind]);

  function navigate(next: Page) {
    setState((current) => ({ ...current, page: next }));
  }

  function goHome() {
    clearEntry(true);
    navigate(loading({ action: 'list' }));
  }

  async function create(title: string, currency: string, requestId: string) {
    const output = await call({ action: 'create', title, currency, requestId });
    const { event } = output;
    if (!event) throw new Error('Missing created event');
    setState((current) => {
      if (current.page === page) return { page: eventPage(event), overview: overviewOf(output) };
      // A create that completes after Cancel must not reopen the form or event.
      if (current.page.kind === 'home' ||
          ((current.page.kind === 'loading' || current.page.kind === 'error') && current.page.target.action === 'list')) {
        return { ...current, page: loading({ action: 'list' }) };
      }
      return current;
    });
  }

  async function refreshEvent(page: EventPage) {
    if (page.refresh?.kind === 'loading') return;
    const refreshing: EventPage = { ...page, saved: false, refresh: { kind: 'loading' } };
    setState((current) => current.page === page ? { ...current, page: refreshing } : current);
    try {
      const output = await call({ action: 'open', eventId: page.event.id });
      if (output.event?.id !== page.event.id) throw new Error('Missing event');
      const event = output.event;
      // Leaving the visit or applying a newer event update invalidates this read.
      setState((current) => current.page === refreshing
        ? { page: { ...refreshing, event, refresh: undefined }, overview: overviewOf(output) }
        : current);
    } catch (error) {
      setState((current) => current.page === refreshing
        ? { ...current, page: { ...refreshing, refresh: { kind: 'error', error } } }
        : current);
    }
  }

  function applyEventUpdate(output: Output, accepts: (page: Page) => boolean, eventId: string, saved: boolean) {
    setState((current) => {
      if (!accepts(current.page)) return current;
      const overview = overviewOf(output);
      if (output.event?.id !== eventId) return { page: loading({ action: 'open', eventId }), overview };
      if (current.page.kind === 'event') {
        return { page: { ...current.page, event: output.event, saved: false, refresh: undefined }, overview };
      }
      return { page: eventPage(output.event, saved), overview };
    });
  }

  const backToList = (
    <button type="button" className="btn notebook-back" onClick={goHome}>
      <ArrowLeft size={18} aria-hidden="true" /> {t(lang, 'К событиям', 'Back to events')}
    </button>
  );

  let content;
  if (!signed) {
    content = (
      <section className="panel notebook-status" aria-labelledby="open-in-telegram">
        <span className="notebook-mark"><WalletCards size={21} aria-hidden="true" /></span>
        <h1 id="open-in-telegram">{t(lang, 'Откройте в Telegram', 'Open in Telegram')}</h1>
        <p className="muted">{t(lang,
          'Вернитесь в чат с ботом и откройте приложение кнопкой в чате. По ссылке в обычном браузере события недоступны.',
          'Return to your chat with the bot and use its button to open the app. Events aren’t available from a regular browser link.')}</p>
      </section>
    );
  } else if (page.kind === 'loading') {
    content = (
      <section className="stack">
        {page.target.action !== 'list' && backToList}
        <p className="panel muted" role="status">{t(lang, 'Загрузка…', 'Loading…')}</p>
      </section>
    );
  } else if (page.kind === 'error') {
    const { target } = page;
    content = (
      <section className="stack" aria-labelledby="load-error">
        {target.action !== 'list' && backToList}
        <div className="panel notebook-status">
          <h1 id="load-error">{t(lang, 'Не удалось открыть', 'Couldn’t open')}</h1>
          <p className="error" role="alert">{target.action === 'invalid'
            ? t(lang, 'Ссылка неполная или неверная.', 'This link is incomplete or invalid.')
            : errorText(page.error, lang)}</p>
          {target.action !== 'invalid' && (
            <button type="button" className="btn" onClick={() => navigate(loading(target))}>
              {t(lang, 'Повторить', 'Try again')}
            </button>
          )}
        </div>
      </section>
    );
  } else if (page.kind === 'home' && overview) {
    content = <Home key="list" mode="list" lang={lang} events={overview.events} canCreate={overview.canCreate} admin={overview.admin}
      onOpen={(eventId) => navigate(loading({ action: 'open', eventId }))}
      onNew={() => { if (overview.canCreate) navigate({ kind: 'create' }); }} />;
  } else if (page.kind === 'create' && overview) {
    content = <Home key="create" mode="create" lang={lang} suggestedCurrency={overview.suggestedCurrency}
      onCancel={goHome} onCreate={create} />;
  } else if (page.kind === 'event') {
    const { event, visit, saved, refresh } = page;
    const inEvent = (current: Page): current is EventPage => current.kind === 'event' && current.visit === visit;
    content = (
      <div className="stack">
        {saved && (
          <aside className="panel app-saved">
            <p className="row" role="status"><Check size={18} aria-hidden="true" /> {t(lang, 'Чек сохранён', 'Receipt saved')}</p>
            {telegram?.close && <button type="button" className="btn" onClick={() => telegram.close?.()}>
              {t(lang, 'Вернуться в Telegram', 'Return to Telegram')}
            </button>}
          </aside>
        )}
        <EventView event={event} lang={lang} onBack={goHome}
          onNavigate={() => setState((current) => inEvent(current.page) && current.page.saved
            ? { ...current, page: { ...current.page, saved: false } }
            : current)}
          onRefresh={() => refreshEvent(page)}
          refreshError={refresh?.kind === 'error' ? errorText(refresh.error, lang) : undefined}
          onEdit={(draft) => setState((current) => inEvent(current.page)
            ? { ...current, page: { kind: 'editor', event: current.page.event, draft } }
            : current)}
          onUpdate={(output) => applyEventUpdate(output, inEvent, event.id, false)} />
      </div>
    );
  } else if (page.kind === 'editor') {
    const { event, draft } = page;
    content = <ReceiptEditor event={event} lang={lang} draft={draft}
      onBack={() => {
        clearEntry(false);
        setState((current) => current.page === page ? { ...current, page: eventPage(event) } : current);
      }}
      onSaved={(output) => {
        clearEntry(false);
        applyEventUpdate(output, (current) => current === page, event.id, output.saved === true);
      }} />;
  }

  return <main className="app-shell">{content}</main>;
}
