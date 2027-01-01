import { ArrowLeft, ChevronRight, Plus, Shield, Users, WalletCards } from 'lucide-react';
import { useRef, useState } from 'react';
import type { FormEvent } from 'react';
import { Admin } from '@/features/admin/Admin';
import { errorText } from '@/shared/api/errors';
import { money } from '@/shared/lib/money';
import { t } from '@/shared/lib/i18n';
import { uid } from '@/shared/lib/requestId';
import type { Lang, Summary } from '@/shared/api/contracts';

type HomeProps = { lang: Lang } & (
  | { mode: 'list'; events: Summary[]; canCreate: boolean; admin?: boolean; onOpen: (id: string) => void; onNew: () => void }
  | { mode: 'create'; suggestedCurrency: string; onCancel: () => void; onCreate: (title: string, currency: string, requestId: string) => Promise<void> }
);

export function Home(props: HomeProps) {
  const { lang } = props;
  const [showAdmin, setShowAdmin] = useState(false);
  const [title, setTitle] = useState('');
  const [currency, setCurrency] = useState(props.mode === 'create' ? props.suggestedCurrency : '');
  const [busy, setBusy] = useState(false);
  const [invalid, setInvalid] = useState<'title' | 'currency' | null>(null);
  const [error, setError] = useState('');
  const titleField = useRef<HTMLInputElement>(null);
  const currencyField = useRef<HTMLInputElement>(null);
  const submitting = useRef(false);
  const attempt = useRef<{ title: string; currency: string; id: string } | null>(null);

  const brand = (
    <div className="notebook-brand">
      <span className="notebook-mark"><WalletCards size={21} strokeWidth={1.75} aria-hidden="true" /></span>
      <span>{t(lang, 'Общие расходы', 'Shared expenses')}</span>
    </div>
  );

  function clearError() {
    setInvalid(null);
    setError('');
  }

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (props.mode !== 'create' || submitting.current) return;
    const name = title.trim();
    const code = currency.trim().toUpperCase();
    if (!name || Array.from(name).length > 64) {
      setInvalid('title');
      setError(name
        ? t(lang, 'Название должно быть не длиннее 64 символов.', 'Use no more than 64 characters for the name.')
        : t(lang, 'Введите название события.', 'Enter an event name.'));
      titleField.current?.focus();
      return;
    }
    if (!/^[A-Z]{3}$/.test(code)) {
      setInvalid('currency');
      setError(t(lang, 'Введите трёхбуквенный код валюты.', 'Enter a three-letter currency code.'));
      currencyField.current?.focus();
      return;
    }

    clearError();
    submitting.current = true;
    setBusy(true);
    try {
      // A retry of the same create operation must keep its original identifier.
      const previous = attempt.current;
      const current = previous && previous.title === name && previous.currency === code
        ? previous
        : { title: name, currency: code, id: uid() };
      attempt.current = current;
      await props.onCreate(name, code, current.id);
    } catch (e) {
      if (e instanceof Error && e.message === 'currency') {
        setInvalid('currency');
        setError(t(lang, 'Этот код валюты не поддерживается.', 'This currency code is not supported.'));
        currencyField.current?.focus();
      } else {
        setError(errorText(e, lang));
      }
    } finally {
      submitting.current = false;
      setBusy(false);
    }
  }

  if (props.mode === 'create') {
    return (
      <section className="notebook" aria-labelledby="notebook-title">
        <header className="notebook-header">
          <button type="button" className="btn notebook-back" onClick={props.onCancel}>
            <ArrowLeft size={18} aria-hidden="true" /> {t(lang, 'К событиям', 'Back to events')}
          </button>
          <h1 id="notebook-title">{t(lang, 'Новое событие', 'New event')}</h1>
        </header>
        <form className="notebook-form" onSubmit={submit} noValidate aria-busy={busy}>
          <div className="panel stack">
            <label className="field">
              <span>{t(lang, 'Название', 'Event name')}</span>
              <input ref={titleField} value={title} readOnly={busy} required
                aria-invalid={invalid === 'title'} aria-describedby={invalid === 'title' ? 'create-error' : undefined}
                onChange={(e) => { setTitle(e.target.value); clearError(); }} />
            </label>
            <label className="field notebook-currency">
              <span>{t(lang, 'Валюта', 'Currency')}</span>
              <input ref={currencyField} value={currency} readOnly={busy} required
                autoCapitalize="characters" autoComplete="off" spellCheck={false}
                aria-invalid={invalid === 'currency'} aria-describedby={invalid === 'currency' ? 'create-error' : 'currency-hint'}
                onChange={(e) => { setCurrency(e.target.value.toUpperCase()); clearError(); }} />
              <small id="currency-hint" className="muted">{t(lang, 'Три буквы, например RUB или USD.', 'Three letters, for example USD or EUR.')}</small>
            </label>
            {error && <p className="error" id="create-error" role="alert">{error}</p>}
          </div>
          <footer className="sticky notebook-actions">
            <button type="submit" className="btn primary" disabled={busy}>
              <Plus size={19} aria-hidden="true" />
              {busy ? t(lang, 'Создаём…', 'Creating…') : t(lang, 'Создать событие', 'Create event')}
            </button>
          </footer>
        </form>
      </section>
    );
  }

  if (props.admin === true && showAdmin) {
    return <Admin lang={lang} onBack={() => setShowAdmin(false)} />;
  }

  return (
    <section className="notebook" aria-labelledby="notebook-title">
      <header className="notebook-header">
        {brand}
        <h1 id="notebook-title">{t(lang, 'События', 'Events')}</h1>
        {props.admin === true && (
          <button type="button" className="btn notebook-back" onClick={() => setShowAdmin(true)}>
            <Shield size={18} aria-hidden="true" /> {t(lang, 'Управление доступом', 'Manage access')}
          </button>
        )}
      </header>
      {props.events.length === 0 ? (
        <div className="panel notebook-empty">
          <h2>{t(lang, 'Пока нет событий', 'No events yet')}</h2>
          <p className="muted">{props.canCreate
            ? t(lang, 'Создайте событие, чтобы начать делить расходы.', 'Create an event to start splitting expenses.')
            : t(lang, 'Принятые приглашения появятся здесь.', 'Events will appear here after you accept an invitation.')}</p>
        </div>
      ) : (
        <ul className="notebook-list">
          {props.events.map((event) => (
            <li key={event.id}>
              <button type="button" className="notebook-event" onClick={() => props.onOpen(event.id)}>
                <span className="notebook-people">
                  <Users size={15} strokeWidth={1.8} aria-hidden="true" />
                  <span className="sr-only">{t(lang, 'Число участников:', 'Participant count:')}</span>
                  <span className="money">{event.people}</span>
                </span>
                <span className="notebook-event-name">{event.title}</span>
                <span className="notebook-balance">
                  <span className="money" data-sign={event.balance > 0 ? 'positive' : event.balance < 0 ? 'negative' : 'zero'}>
                    {event.balance > 0 ? '+' : ''}{money(event.balance, event.currency, event.scale)}
                  </span>
                  <small>{event.balance > 0 ? t(lang, 'Вам должны', 'You’re owed')
                    : event.balance < 0 ? t(lang, 'Вы должны', 'You owe') : t(lang, 'Расчёт закрыт', 'Settled')}</small>
                </span>
                <ChevronRight className="notebook-chevron" size={17} aria-hidden="true" />
              </button>
            </li>
          ))}
        </ul>
      )}
      {props.canCreate && (
        <footer className="sticky notebook-actions">
          <button type="button" className="btn primary" onClick={props.onNew}>
            <Plus size={19} aria-hidden="true" /> {t(lang, 'Новое событие', 'New event')}
          </button>
        </footer>
      )}
    </section>
  );
}
