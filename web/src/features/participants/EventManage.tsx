import { Copy, Share2 } from 'lucide-react';
import { useRef, useState } from 'react';
import type { FormEvent } from 'react';
import { t } from '@/shared/lib/i18n';
import type { Lang } from '@/shared/api/contracts';
import { EventFeedback, EventProgress, EventSubhead } from '@/entities/event/EventControls';
import { useEventRequest } from '@/entities/event/useEventRequest';
import type { EventContext } from '@/entities/event/useEventRequest';

type ManageProps = EventContext & { onBack: () => void };

export function EventAddMember(props: ManageProps & { onInvite: (url: string) => void }) {
  const { event, lang, onBack, onInvite, onUpdate } = props;
  const [name, setName] = useState('');
  const [sponsor, setSponsor] = useState(0);
  const request = useEventRequest();
  const sponsors = event.members.filter((member) => member.active && member.sponsor === 0);
  const validSponsor = sponsor === 0 || sponsors.some((member) => member.id === sponsor);

  async function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    if (!event.owner || !name.trim() || !validSponsor) return;
    const output = await request.write({ action: 'addMember', eventId: event.id, name: name.trim(), sponsor }, onUpdate);
    if (!output) return;
    if (output.invite) onInvite(output.invite);
    else onBack();
  }

  return (
    <div className="stack">
      <EventSubhead lang={lang} title={t(lang, 'Добавить участника', 'Add participant')} onBack={onBack} />
      <form className="panel stack" onSubmit={(e) => void submit(e)}>
        <label className="field">{t(lang, 'Имя', 'Name')}
          <input value={name} onChange={(e) => { setName(e.target.value); request.clearError(); }} maxLength={48} required disabled={request.busy} />
        </label>
        <label className="field">{t(lang, 'Кто оплачивает его долю', 'Who covers their share')}
          <select value={sponsor} disabled={request.busy} onChange={(e) => { setSponsor(Number(e.target.value)); request.clearError(); }}>
            <option value={0}>{t(lang, 'Сам участник (приглашение)', 'Participant (send an invite)')}</option>
            {!validSponsor && <option value={sponsor} disabled>{t(lang, 'Больше недоступен', 'No longer available')}</option>}
            {sponsors.map((member) => <option key={member.id} value={member.id}>{member.name}</option>)}
          </select>
        </label>
        <p className="muted">{sponsor ? t(lang, 'Участнику без Telegram не нужна ссылка. Выбранный человек будет отвечать за его долю.', 'A participant without Telegram doesn’t need a link. Their sponsor will cover their share.') : t(lang, 'После добавления вы получите ссылку, которую нужно отправить участнику.', 'After adding them, you’ll get a link to send to the participant.')}</p>
        <EventFeedback lang={lang} error={request.error} onRefresh={() => void request.refresh(props)} />
        {request.busy && <EventProgress lang={lang} />}
        <div className="event-button-row">
          <button type="button" className="btn" onClick={onBack}>{request.busy ? t(lang, 'Назад', 'Back') : t(lang, 'Отмена', 'Cancel')}</button>
          <button type="submit" className="btn primary" disabled={request.busy || !name.trim() || !validSponsor}>{t(lang, 'Добавить', 'Add')}</button>
        </div>
      </form>
    </div>
  );
}

export function EventSettings(props: ManageProps) {
  const { event, lang, onBack, onUpdate } = props;
  const [days, setDays] = useState(String(event.days));
  const [currency, setCurrency] = useState(event.currency);
  const [currencySkipped, setCurrencySkipped] = useState(false);
  const request = useEventRequest();
  const locked = event.expenses.length > 0;
  const validDays = /^\d{1,3}$/.test(days) && Number(days) >= 1 && Number(days) <= 365;
  const validCurrency = /^[A-Z]{3}$/.test(currency);

  async function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    if (!event.owner || !validDays || (!locked && !validCurrency)) return;
    const attemptedCurrency = !locked && currency !== event.currency ? currency : undefined;
    const output = await request.write({
      action: 'settings', eventId: event.id, days: Number(days),
      ...(attemptedCurrency ? { currency: attemptedCurrency } : {}),
    }, onUpdate);
    if (output) {
      if (attemptedCurrency && output.event?.currency !== attemptedCurrency && output.event?.expenses.length) setCurrencySkipped(true);
      else onBack();
    }
  }

  return (
    <div className="stack">
      <EventSubhead lang={lang} title={t(lang, 'Настройки события', 'Event settings')} onBack={onBack} />
      <form className="panel stack" onSubmit={(e) => void submit(e)}>
        <label className="field">{t(lang, 'Срок действия новой ссылки, дней', 'New invite lifetime, days')}
          <input type="number" min="1" max="365" step="1" inputMode="numeric" value={days} onChange={(e) => { setDays(e.target.value); request.clearError(); }} required disabled={request.busy} />
        </label>
        <p className="muted">{t(lang, 'От 1 до 365 дней. Уже выданные ссылки не изменятся.', '1–365 days. Links that have already been issued are unaffected.')}</p>
        <label className="field">{t(lang, 'Валюта (код ISO)', 'Currency (ISO code)')}
          <input value={locked ? event.currency : currency} maxLength={3} onChange={(e) => { setCurrency(e.target.value.toUpperCase()); request.clearError(); }} autoCapitalize="characters" spellCheck={false} required disabled={locked || request.busy} />
        </label>
        {locked && <p className="muted">{t(lang, 'Валюту нельзя менять, пока есть записи о расходах, в том числе удалённые.', 'Currency is locked while expense records exist, including deleted records.')}</p>}
        {currencySkipped && <p role="status">{t(lang, 'Срок приглашений сохранён. Валюта не изменилась: в событии появились расходы.', 'Invite lifetime saved. Currency stayed the same because expenses were added.')}</p>}
        <EventFeedback lang={lang} error={request.error} onRefresh={() => void request.refresh(props)} />
        {request.busy && <EventProgress lang={lang} />}
        <div className="event-button-row">
          <button type="button" className="btn" onClick={onBack}>{request.busy || currencySkipped ? t(lang, 'Назад', 'Back') : t(lang, 'Отмена', 'Cancel')}</button>
          <button type="submit" className="btn primary" disabled={request.busy || !validDays || (!locked && !validCurrency)}>{t(lang, 'Сохранить', 'Save')}</button>
        </div>
      </form>
    </div>
  );
}

export function EventInvite({ lang, url, onBack }: { lang: Lang; url: string; onBack: () => void }) {
  const input = useRef<HTMLInputElement>(null);
  const [status, setStatus] = useState('');
  const title = t(lang, 'Ссылка-приглашение', 'Invite link');

  async function copy() {
    try {
      await navigator.clipboard.writeText(url);
      setStatus(t(lang, 'Ссылка скопирована.', 'Link copied.'));
    } catch {
      input.current?.focus();
      input.current?.select();
      setStatus(t(lang, 'Скопируйте выделенную ссылку вручную.', 'Copy the selected link manually.'));
    }
  }

  async function share() {
    try {
      await navigator.share({ title, url });
    } catch (error) {
      if (!(error instanceof Error && error.name === 'AbortError')) {
        setStatus(t(lang, 'Не удалось поделиться. Скопируйте ссылку.', 'Could not share. Copy the link instead.'));
      }
    }
  }

  return (
    <div className="stack">
      <EventSubhead lang={lang} title={title} onBack={onBack} />
      <section className="panel stack">
        <p>{t(lang, 'Отправьте ссылку только приглашённому человеку. После выхода с этого экрана её нельзя будет посмотреть снова.', 'Send this link only to the intended participant. It won’t be shown again after you leave this screen.')}</p>
        <label className="field">{title}<input ref={input} value={url} readOnly onFocus={(e) => e.currentTarget.select()} /></label>
        <div className="event-button-row">
          <button type="button" className="btn primary" onClick={() => void copy()}><Copy size={17} aria-hidden="true" />{t(lang, 'Копировать', 'Copy')}</button>
          {typeof navigator.share === 'function' && <button type="button" className="btn" onClick={() => void share()}><Share2 size={17} aria-hidden="true" />{t(lang, 'Поделиться', 'Share')}</button>}
        </div>
        <p className="muted" role="status">{status}</p>
      </section>
    </div>
  );
}
