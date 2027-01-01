import { describe, expect, it } from 'vitest';
import { parseAmount, portion } from './money';
import { t } from './i18n';
import type { Line } from '@/shared/api/contracts';

function receiptLine(amount: number, qty: number, kept: number): Line {
  return { name: 'Test', amount, quantity: qty, kept, targets: [] };
}

describe('parseAmount', () => {
  // Currency scales are expressed in fractional digits.
  it.each([
    { currency: 'JPY', scale: 0, raw: '123', expected: 123 },
    { currency: 'USD', scale: 2, raw: '12.3', expected: 1_230 },
    { currency: 'USD', scale: 2, raw: '0.29', expected: 29 },
    { currency: 'USD', scale: 2, raw: '12,34', expected: 1_234 },
    { currency: 'KWD', scale: 3, raw: '12.034', expected: 12_034 },
    { currency: 'KWD', scale: 3, raw: '0,001', expected: 1 },
  ])('parses $currency input $raw to exact minor units', ({ raw, scale, expected }) => {
    expect(parseAmount(raw, scale)).toBe(expected);
  });

  it.each([
    { currency: 'JPY', scale: 0, raw: '1.1' },
    { currency: 'USD', scale: 2, raw: '1.001' },
    { currency: 'KWD', scale: 3, raw: '1,0001' },
  ])('rejects $currency input $raw with excess precision', ({ raw, scale }) => {
    expect(parseAmount(raw, scale)).toBeNull();
  });

  it.each(['', '   ', '-1', '1e3', '1.23x', '1,2.3', 'NaN', 'Infinity'])(
    'rejects invalid input %j',
    (raw) => {
      expect(parseAmount(raw, 2)).toBeNull();
    },
  );

  it('accepts the inclusive 1e12 JPY limit', () => {
    expect(parseAmount('1000000000000', 0)).toBe(1_000_000_000_000);
  });

  it.each([
    { currency: 'JPY', scale: 0, raw: '1000000000001' },
    { currency: 'USD', scale: 2, raw: '1000000000000.01' },
    { currency: 'KWD', scale: 3, raw: '1000000000000,001' },
    { currency: 'JPY', scale: 0, raw: '9007199254740991' },
    { currency: 'JPY', scale: 0, raw: '9007199254740992' },
  ])('rejects $currency input $raw above the limit', ({ raw, scale }) => {
    expect(parseAmount(raw, scale)).toBeNull();
  });
});

describe('portion', () => {
  it.each([
    { amount: 16, expected: 13 },
    { amount: 15, expected: 13 },
    { amount: 14, expected: 12 },
  ])('rounds 5 of 6 kept on a $amount-minor-unit line to $expected', ({ amount, expected }) => {
    expect(portion(receiptLine(amount, 6, 5))).toBe(expected);
  });

  it('prorates a line at the 1e12 boundary', () => {
    expect(portion(receiptLine(1_000_000_000_000, 6, 5))).toBe(833_333_333_333);
  });

  it('keeps the result exact when multiplication exceeds the safe-integer range', () => {
    expect(portion(receiptLine(9_000_000_000_000_002, 6, 5))).toBe(7_500_000_000_000_002);
  });

  it('preserves the full amount at the safe-integer limit when all units are kept', () => {
    expect(portion(receiptLine(Number.MAX_SAFE_INTEGER, 6, 6))).toBe(Number.MAX_SAFE_INTEGER);
  });

  it('returns zero when no units are kept', () => {
    expect(portion(receiptLine(1_000_000_000_000, 6, 0))).toBe(0);
  });
});

describe('t', () => {
  it('selects the Russian text for ru', () => {
    expect(t('ru', 'Сохранить', 'Save')).toBe('Сохранить');
  });

  it('selects the English text for en', () => {
    expect(t('en', 'Сохранить', 'Save')).toBe('Save');
  });
});
