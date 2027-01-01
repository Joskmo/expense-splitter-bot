import type { Line } from '@/shared/api/contracts';
import { portion } from '@/shared/lib/money';

// Limits for full rows (including private ones) match domain.ExpenseDraft.
export const amountLimit = 1_000_000_000_000n;
export const quantityLimit = 1_000_000;
export const nameLimit = 80;
const lineLimit = 80;

export function ordered(ids: number[]): number[] {
  return [...new Set(ids)].sort((a, b) => a - b);
}

function sameTargets(a: number[], b: number[]): boolean {
  return a.length === b.length && a.every((id, i) => id === b[i]);
}

export function hasValidNumbers(line: Line): boolean {
  return Number.isSafeInteger(line.amount) && line.amount > 0 &&
    Number.isInteger(line.quantity) && line.quantity > 0 && line.quantity <= quantityLimit &&
    Number.isInteger(line.kept) && line.kept >= 0 && line.kept <= line.quantity;
}

export function includedAmount(line: Line): number {
  return line.kept > 0 && hasValidNumbers(line) ? portion(line) : 0;
}

export function totalOf(lines: Line[]): bigint {
  return lines.reduce((sum, line) => sum + BigInt(includedAmount(line)), 0n);
}

export function summarizeLines(lines: Line[], original: Line[], eligible: ReadonlySet<number>) {
  const total = totalOf(lines);
  const included = lines.filter((line) => line.kept > 0).length;
  const privateCount = lines.length - included;
  const reduced = lines.filter((line) => line.kept < line.quantity).length;
  const partialCount = reduced - privateCount;
  const changes = lines.flatMap((line, index) => {
    const before = original[index];
    const quantity = before.quantity !== line.quantity || before.kept !== line.kept;
    const lineDetails = before.name !== line.name || before.amount !== line.amount;
    const sharing = !sameTargets(before.targets, line.targets);
    return quantity || lineDetails || sharing ? [{ index, before, line, quantity, sharing }] : [];
  });
  const sharedAgain = changes.filter(({ before, line }) => before.kept === 0 && line.kept > 0).length;
  const widened = changes.some(({ before, line }) => before.kept > 0 && line.kept > 0 && before.targets.length > 0 &&
    (line.targets.length === 0 || line.targets.some((id) => !before.targets.includes(id))));
  const fullTotal = lines.reduce((sum, line) => sum + (Number.isSafeInteger(line.amount) ? BigInt(line.amount) : 0n), 0n);
  const invalid = lines.findIndex((line) => !hasValidNumbers(line) || !line.name.trim() || Array.from(line.name).length > nameLimit ||
    line.targets.some((id) => !eligible.has(id)));
  const zero = lines.findIndex((line) => line.kept > 0 && includedAmount(line) === 0);
  const exceedsLimits = lines.length > lineLimit || fullTotal > amountLimit || total > amountLimit;
  return { total, fullTotal, included, privateCount, reduced, partialCount, changes, sharedAgain, widened, invalid, zero, exceedsLimits };
}
