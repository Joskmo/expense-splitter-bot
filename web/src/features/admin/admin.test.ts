import { expect, it } from 'vitest';
import { accountError } from './Admin';

it.each([
  { lang: 'en', expected: 'There are no account seats left.' },
  { lang: 'ru', expected: 'Нет свободных мест для аккаунтов.' },
] as const)('reports no free seats when restoring an account at capacity ($lang)', ({ lang, expected }) => {
  expect(accountError(new Error('limited'), lang, 'adminRestore')).toBe(expected);
});

it.each(['adminList', 'adminBlock', 'adminApprove'] as const)('reports rate limiting for %s', (action) => {
  expect(accountError(new Error('limited'), 'en', action)).toBe('Too many requests. Try again later.');
  expect(accountError(new Error('limited'), 'ru', action)).toBe('Слишком много запросов. Попробуйте позже.');
});
