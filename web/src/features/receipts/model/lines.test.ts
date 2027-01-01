import { describe, expect, it } from 'vitest';
import { hasValidNumbers, ordered, totalOf } from './lines';

type Line = {
  name: string;
  amount: number;
  quantity: number;
  kept: number;
  targets: number[];
};

const line = (overrides: Partial<Line> = {}): Line => ({
  name: 'Item',
  amount: 5,
  quantity: 2,
  kept: 1,
  targets: [],
  ...overrides,
});

describe('totalOf', () => {
  it('returns zero for no rows', () => {
    expect(totalOf([])).toBe(0n);
  });

  it.each([
    { amount: 1, quantity: 3, expected: 0n },
    { amount: 5, quantity: 2, expected: 3n },
    { amount: 2, quantity: 3, expected: 1n },
  ])('rounds $amount/$quantity to $expected minor units', ({ amount, quantity, expected }) => {
    expect(totalOf([line({ amount, quantity })])).toBe(expected);
  });

  it('rounds each kept portion before summing', () => {
    expect(totalOf([line({ amount: 1 }), line({ amount: 1 })])).toBe(2n);
  });

  it('ignores private rows and invalid rows', () => {
    expect(totalOf([
      line({ amount: 20, kept: 0 }),
      line({ amount: 0.5 }),
      line({ amount: 30, quantity: 1.5 }),
      line({ amount: 40, kept: 3 }),
      line(),
    ])).toBe(3n);
  });

  it('sums exactly beyond the safe integer range', () => {
    const max = Number.MAX_SAFE_INTEGER;
    expect(totalOf([
      line({ amount: max, quantity: 1 }),
      line({ amount: 2, quantity: 1 }),
    ])).toBe(BigInt(max) + 2n);
  });
});

describe('hasValidNumbers', () => {
  it.each([0, 1_000_000])('accepts kept=%i at the quantity limit', (kept) => {
    expect(hasValidNumbers(line({ amount: Number.MAX_SAFE_INTEGER, quantity: 1_000_000, kept }))).toBe(true);
  });

  const invalidCases: Array<{ reason: string; overrides: Partial<Line> }> = [
    { reason: 'zero amount', overrides: { amount: 0 } },
    { reason: 'negative amount', overrides: { amount: -1 } },
    { reason: 'fractional amount', overrides: { amount: 1.5 } },
    { reason: 'unsafe amount', overrides: { amount: Number.MAX_SAFE_INTEGER + 1 } },
    { reason: 'NaN amount', overrides: { amount: NaN } },
    { reason: 'infinite amount', overrides: { amount: Infinity } },
    { reason: 'zero quantity', overrides: { quantity: 0, kept: 0 } },
    { reason: 'negative quantity', overrides: { quantity: -1, kept: 0 } },
    { reason: 'fractional quantity', overrides: { quantity: 1.5 } },
    { reason: 'quantity over the limit', overrides: { quantity: 1_000_001 } },
    { reason: 'negative kept', overrides: { kept: -1 } },
    { reason: 'fractional kept', overrides: { kept: 0.5 } },
    { reason: 'kept greater than quantity', overrides: { kept: 3 } },
  ];

  it.each(invalidCases)('rejects $reason', ({ overrides }) => {
    expect(hasValidNumbers(line(overrides))).toBe(false);
  });
});

describe('ordered', () => {
  it('sorts numerically, removes duplicates, and leaves the input unchanged', () => {
    const ids = [10, 2, 10, 1, 2];
    expect(ordered(ids)).toEqual([1, 2, 10]);
    expect(ids).toEqual([10, 2, 10, 1, 2]);
  });

  it('returns a separate array even when the input is already sorted and unique', () => {
    const ids = [1, 2];
    const result = ordered(ids);
    expect(result).toEqual(ids);
    expect(result).not.toBe(ids);
  });
});
