import type { Lang, Line } from '@/shared/api/contracts';

// Match the server's per-amount limit, in minor units regardless of scale.
const maxAmount = 1_000_000_000_000n;

function validScale(scale: number): boolean {
  return Number.isInteger(scale) && scale >= 0 && scale <= 4;
}

export function money(amount: number, currency: string, scale: number): string {
  if (!Number.isSafeInteger(amount) || !validScale(scale)) return '—';

  const minor = BigInt(amount);
  const factor = 10n ** BigInt(scale);
  const whole = minor / factor;
  const formatter = new Intl.NumberFormat(undefined, {
    ...(/^[A-Za-z]{3}$/.test(currency) ? { style: 'currency', currency, currencyDisplay: 'code' } : {}),
    minimumFractionDigits: scale,
    maximumFractionDigits: scale,
  });
  // Preserve the minus sign even when the magnitude is less than one major unit.
  const signedWhole = whole === 0n && minor < 0n ? -0 : whole;
  if (scale === 0) return formatter.format(signedWhole);

  const fraction = (minor < 0n ? -minor : minor) % factor;
  const fractionText = new Intl.NumberFormat(formatter.resolvedOptions().locale, {
    useGrouping: false,
    minimumIntegerDigits: scale,
  }).format(fraction);
  return formatter.formatToParts(signedWhole)
    .map(({ type, value }) => type === 'fraction' ? fractionText : value)
    .join('');
}

export function parseAmount(raw: string, scale: number): number | null {
  if (!validScale(scale)) return null;
  const match = /^(\d+)(?:[.,](\d+))?$/.exec(raw.trim());
  if (!match) return null;
  const [, whole, fraction = ''] = match;
  if (fraction.length > scale) return null;
  const digits = (whole + fraction.padEnd(scale, '0')).replace(/^0+/, '');
  if (digits.length === 0 || digits.length > maxAmount.toString().length) return null;
  const amount = BigInt(digits);
  return amount <= maxAmount ? Number(amount) : null;
}

export function portion({ amount, quantity, kept }: Line): number {
  if (!Number.isSafeInteger(amount) || amount <= 0 || !Number.isInteger(quantity)
      || quantity < 1 || quantity > 1_000_000 || !Number.isInteger(kept)
      || kept <= 0 || kept > quantity) return 0;

  const units = BigInt(quantity);
  return Number((BigInt(amount) * BigInt(kept) + units / 2n) / units);
}

export function uid(): string {
  if (typeof crypto.randomUUID === 'function') return crypto.randomUUID();
  const bytes = crypto.getRandomValues(new Uint8Array(16));
  return Array.from(bytes, (byte) => byte.toString(16).padStart(2, '0')).join('');
}

export function t(lang: Lang, ru: string, en: string): string {
  return lang === 'ru' ? ru : en;
}
