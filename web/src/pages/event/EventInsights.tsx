import { ArrowDown, ArrowRight, ArrowUpRight, CircleCheck } from 'lucide-react';
import { t } from '@/shared/lib/kit';
import type { EventContext } from '@/entities/event/eventShared';
import { eventMoney, seatName } from '@/entities/event/eventShared';

type InsightProps = Pick<EventContext, 'event' | 'lang'>;

export function EventTransfers({ event, lang }: InsightProps) {
  return (
    <section className="stack">
      <div className="event-section-title">
        <h2>{t(lang, 'Кто кому должен', 'Who owes whom')}</h2>
        <p className="muted">{t(lang, 'Переводы, которые закроют текущие долги.', 'Transfers that settle the current balances.')}</p>
      </div>
      {event.transfers.length ? (
        <ul className="panel event-list event-transfers">
          {event.transfers.map(({ from, to, amount }, index) => {
            const mine = from === event.me || to === event.me;
            return (
              <li key={`${from}-${to}-${index}`} className={mine ? 'event-transfer event-transfer-mine' : 'event-transfer'}>
                <span className="event-glyph"><ArrowUpRight size={19} aria-hidden="true" /></span>
                <div className="event-route">
                  <strong>{seatName(event, from, lang)}{from === event.me && <small className="muted"> ({t(lang, 'вы', 'you')})</small>}</strong>
                  <span className="sr-only">{t(lang, 'переводит', 'pays')}</span>
                  <ArrowRight className="event-route-arrow" size={16} aria-hidden="true" />
                  <ArrowDown className="event-route-arrow-mobile" size={15} aria-hidden="true" />
                  <strong>{seatName(event, to, lang)}{to === event.me && <small className="muted"> ({t(lang, 'вы', 'you')})</small>}</strong>
                </div>
                <strong className="money">{eventMoney(event, amount)}</strong>
              </li>
            );
          })}
        </ul>
      ) : <p className="panel event-empty muted row"><CircleCheck size={20} aria-hidden="true" />{t(lang, 'Переводы не нужны.', 'No transfers needed.')}</p>}
    </section>
  );
}

const chartPalette = ['#16998a', '#ef9961', '#798bd7', '#cc6a88', '#539fb5', '#d2ab43', '#6f9e63', '#896daa'];
const ringUnits = 10_000n;

export function EventAnalytics({ event, lang }: InsightProps) {
  const paidBy = new Map<number, bigint>();
  for (const { deleted, amount, payer } of event.expenses) {
    if (!deleted && Number.isSafeInteger(amount) && amount > 0) {
      paidBy.set(payer, (paidBy.get(payer) ?? 0n) + BigInt(amount));
    }
  }
  const groups = [...paidBy].sort(([seatA, a], [seatB, b]) => a === b ? seatA - seatB : a > b ? -1 : 1);
  const total = groups.reduce((sum, [, amount]) => sum + amount, 0n);
  let accumulated = 0n;
  const segments = groups.map(([payer, amount], index) => {
    const start = Number(accumulated * ringUnits / total);
    accumulated += amount;
    const end = Number(accumulated * ringUnits / total);
    return { payer, amount, start, span: end - start, color: chartPalette[index % chartPalette.length] };
  });
  const percent = new Intl.NumberFormat(lang, { style: 'percent', maximumFractionDigits: 1 });

  return (
    <section className="stack">
      <div className="event-section-title">
        <h2>{t(lang, 'Расходы по плательщикам', 'Spending by payer')}</h2>
        <p className="muted">{t(lang, 'Кто сколько оплатил, без удалённых расходов.', 'What each person paid, excluding deleted expenses.')}</p>
      </div>
      {segments.length ? (
        <div className="panel event-analytics">
          <div className="event-donut">
            <svg viewBox="0 0 240 240" aria-hidden="true" focusable="false">
              <circle cx="120" cy="120" r="100" className="event-donut-track" />
              {segments.map(({ payer, start, span, color }) => {
                const gap = segments.length > 1 ? Math.min(42, span / 4) : 0;
                return span > 0 && <circle key={payer} cx="120" cy="120" r="100" pathLength={Number(ringUnits)}
                  transform="rotate(-90 120 120)" stroke={color} strokeDasharray={`${span - gap} ${ringUnits}`} strokeDashoffset={-start} />;
              })}
            </svg>
            <div className="event-donut-label">
              <span className="event-kicker">{t(lang, 'Всего', 'Total')}</span>
              <strong className="money">{eventMoney(event, event.total)}</strong>
            </div>
          </div>
          <ul className="event-list event-legend" aria-label={t(lang, 'Суммы по плательщикам', 'Amounts by payer')}>
            {segments.map(({ payer, amount, color }) => (
              <li key={payer} className="event-legend-row">
                <span className="event-swatch" style={{ backgroundColor: color }} aria-hidden="true" />
                <span className="event-copy">
                  <strong>{seatName(event, payer, lang)}</strong>
                  <small className="muted">{percent.format(Number(amount) / Number(total))}</small>
                </span>
                <strong className="money">{eventMoney(event, Number(amount))}</strong>
              </li>
            ))}
          </ul>
        </div>
      ) : <p className="panel event-empty muted">{t(lang, 'График появится после первого расхода.', 'The chart will appear after the first expense.')}</p>}
    </section>
  );
}
