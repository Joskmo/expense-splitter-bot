import { Link2, UserMinus, UserPlus, Users } from 'lucide-react';
import { useState } from 'react';
import { t } from '@/shared/lib/i18n';
import type { Member } from '@/shared/api/contracts';
import { EventConfirm, EventFeedback, EventProgress } from '@/entities/event/EventControls';
import { eventMoney, seatName } from '@/entities/event/format';
import { useEventRequest } from '@/entities/event/useEventRequest';
import type { EventContext } from '@/entities/event/useEventRequest';

type PeopleProps = EventContext & { onAdd: () => void; onInvite: (url: string) => void };
type MemberAction = { action: 'kick' | 'reissue'; id: number };

export function EventPeople(props: PeopleProps) {
  const { event, lang, onAdd, onInvite, onUpdate } = props;
  const [confirm, setConfirm] = useState<MemberAction | null>(null);
  const request = useEventRequest();
  const members = [...event.members].sort((a, b) => Number(b.active) - Number(a.active) || a.id - b.id);
  const pending = (member: Member) => member.active && member.sponsor === 0 && !member.linked;
  const canRemove = (member: Member) => event.owner && member.active && member.id !== 1 && member.id !== event.me;
  const dependents = confirm ? members.filter((member) => member.active && member.sponsor === confirm.id).length : 0;

  function ask(action: MemberAction) {
    request.clearError();
    setConfirm(action);
  }

  async function apply() {
    if (!confirm || !event.owner) return;
    const member = members.find((candidate) => candidate.id === confirm.id);
    if (!member || !(confirm.action === 'kick' ? canRemove(member) : pending(member))) return;
    const output = await request.write({ action: confirm.action, eventId: event.id, member: member.id }, onUpdate);
    if (output) {
      setConfirm(null);
      if (output.invite) onInvite(output.invite);
    }
  }

  return (
    <section className="stack">
      <div className="event-section-title between">
        <h2>{t(lang, 'Участники', 'Participants')}</h2>
        {event.owner && <button className="btn" type="button" onClick={onAdd} disabled={request.busy}><UserPlus size={18} aria-hidden="true" />{t(lang, 'Добавить', 'Add')}</button>}
      </div>
      {members.length ? (
        <ul className="panel event-list event-members">
          {members.map((member) => {
            const status = !member.active ? t(lang, 'Неактивен', 'Inactive') : member.sponsor ?
              `${t(lang, 'За него отвечает', 'Sponsored by')} ${seatName(event, member.sponsor, lang)}` :
              pending(member) ? t(lang, 'Не принял приглашение', 'Invite pending') : null;
            const canReissue = event.owner && pending(member);
            const confirmsMember = confirm?.id === member.id && (confirm.action === 'kick' ? canRemove(member) : canReissue);
            return (
              <li key={member.id} className="event-member stack">
                <div className="event-member-heading">
                  <span className="event-glyph event-avatar" aria-hidden="true">{Array.from(member.name.trim())[0]?.toLocaleUpperCase(lang) || <Users size={18} />}</span>
                  <div className="event-copy">
                    <strong>{member.name}{member.id === event.me && <span className="chip">{t(lang, 'Вы', 'You')}</span>}</strong>
                    {status && <small className="muted">{status}</small>}
                  </div>
                  <strong className={`event-member-balance money ${member.balance > 0 ? 'event-credit' : member.balance < 0 ? 'event-debit' : ''}`} aria-label={`${t(lang, 'Баланс', 'Balance')}: ${eventMoney(event, member.balance)}`}>
                    {member.balance > 0 ? '+' : ''}{eventMoney(event, member.balance)}
                  </strong>
                </div>
                <div className="event-member-ledger muted">
                  <span>{t(lang, 'Оплачено', 'Paid')} <strong className="money">{eventMoney(event, member.paid)}</strong></span>
                  <span>{t(lang, 'Доля', 'Share')} <strong className="money">{eventMoney(event, member.share)}</strong></span>
                </div>
                {confirmsMember && confirm ? (
                  <EventConfirm lang={lang} disabled={request.busy} danger={confirm.action === 'kick'}
                    label={confirm.action === 'kick' ? t(lang, 'Исключить', 'Remove') : t(lang, 'Создать новую ссылку', 'Create new link')}
                    text={confirm.action === 'kick' ? (dependents ? t(lang, 'Этот участник и все его подопечные потеряют доступ к новым расходам. Прошлые расходы останутся.', 'This participant and anyone they sponsor will be excluded from new expenses. Past expenses will stay.') : t(lang, 'Участник больше не будет учитываться в новых расходах. Прошлые расходы останутся.', 'This participant will be excluded from new expenses. Past expenses will stay.')) : t(lang, 'Прежняя ссылка перестанет работать.', 'The previous invite link will stop working.')}
                    onConfirm={() => void apply()} onCancel={() => { request.clearError(); setConfirm(null); }} />
                ) : (canReissue || canRemove(member)) && (
                  <div className="event-button-row event-member-actions">
                    {canReissue && <button className="btn" type="button" disabled={request.busy} onClick={() => ask({ action: 'reissue', id: member.id })}><Link2 size={16} aria-hidden="true" />{t(lang, 'Новая ссылка', 'New invite link')}</button>}
                    {canRemove(member) && <button className="btn" type="button" disabled={request.busy} onClick={() => ask({ action: 'kick', id: member.id })}><UserMinus size={16} aria-hidden="true" />{t(lang, 'Исключить', 'Remove')}</button>}
                  </div>
                )}
              </li>
            );
          })}
        </ul>
      ) : <p className="panel event-empty muted">{t(lang, 'Участников нет.', 'No participants.')}</p>}
      {request.busy && <EventProgress lang={lang} />}
      <EventFeedback lang={lang} error={request.error} onRefresh={() => { setConfirm(null); void request.refresh(props); }} />
    </section>
  );
}
