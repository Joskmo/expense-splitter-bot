import type { ErrorCode, Lang } from './contracts';

const messages = {
  auth: ['Откройте приложение заново из Telegram.', 'Reopen the app from Telegram.'],
  denied: ['У вас нет доступа к этому действию.', 'You don’t have permission to do this.'],
  stale: ['Данные изменились. Обновите событие и повторите попытку.', 'The data changed. Refresh the event and try again.'],
  invalid: ['Проверьте введённые данные.', 'Check the information you entered.'],
  busy: ['Операция уже выполняется. Попробуйте чуть позже.', 'An operation is already in progress. Try again shortly.'],
  quota: ['Лимит сканирований исчерпан.', 'The scan quota has been reached.'],
  unreadable: ['Не удалось прочитать чек. Попробуйте другое фото или QR-код.', 'Couldn’t read the receipt. Try another photo or QR code.'],
  currency: ['Валюта расхода не совпадает с валютой события.', 'The expense currency doesn’t match the event currency.'],
  unavailable: ['Сервис недоступен. Попробуйте ещё раз.', 'The service is unavailable. Try again.'],
  limited: ['Слишком много запросов. Попробуйте позже.', 'Too many requests. Try again later.'],
  aborted: ['Запрос отменён.', 'The request was canceled.'],
} satisfies Record<ErrorCode | 'aborted', [string, string]>;

export function isKnownCode(value: unknown): value is keyof typeof messages {
  return typeof value === 'string' && Object.hasOwn(messages, value);
}

export function errorText(error: unknown, lang: Lang): string {
  const code = error instanceof Error ? error.message : error;
  return messages[isKnownCode(code) ? code : 'unavailable'][lang === 'ru' ? 0 : 1];
}
