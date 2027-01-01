import type { EventData, Lang } from '@/shared/api/contracts';
import { t } from '@/shared/lib/i18n';
import { money } from '@/shared/lib/money';

export function eventMoney(event: EventData, amount: number) {
  return money(amount, event.currency, event.scale);
}

export function seatName(event: EventData, id: number, lang: Lang) {
  return event.members.find((member) => member.id === id)?.name ??
    `${t(lang, 'Участник', 'Participant')} #${id}`;
}

export function balanceLabel(balance: number, lang: Lang) {
  if (balance > 0) return t(lang, 'Вам должны', 'You are owed');
  if (balance < 0) return t(lang, 'Вы должны', 'You owe');
  return t(lang, 'Долгов нет', 'Settled up');
}
