import type { ErrorCode, Input, Lang, Output } from './contracts';

interface TelegramBackButton {
  isVisible: boolean;
  show(): TelegramBackButton;
  hide(): TelegramBackButton;
  onClick(callback: () => void): TelegramBackButton;
  offClick(callback: () => void): TelegramBackButton;
}

interface TelegramHapticFeedback {
  impactOccurred(style: 'light' | 'medium' | 'heavy' | 'rigid' | 'soft'): void;
  notificationOccurred(type: 'error' | 'success' | 'warning'): void;
  selectionChanged(): void;
}

interface TelegramEvents {
  themeChanged: () => void;
  viewportChanged: (event: { isStateStable: boolean }) => void;
  qrTextReceived: (event: { data: string }) => void;
  scanQrPopupClosed: () => void;
  backButtonClicked: () => void;
}

export interface TelegramWebApp {
  initData: string;
  colorScheme: 'light' | 'dark';
  themeParams: Record<string, string | undefined>;
  ready(): void;
  expand(): void;
  showScanQrPopup(params: { text?: string }, callback?: (text: string) => boolean | void): void;
  closeScanQrPopup(): void;
  onEvent<K extends keyof TelegramEvents>(event: K, callback: TelegramEvents[K]): void;
  offEvent<K extends keyof TelegramEvents>(event: K, callback: TelegramEvents[K]): void;
  isVersionAtLeast(version: string): boolean;
  close(): void;
  BackButton: TelegramBackButton;
  openTelegramLink(url: string): void;
  HapticFeedback?: TelegramHapticFeedback;
}

type TelegramWindow = Window & { Telegram?: { WebApp?: TelegramWebApp } };

export function tg(): TelegramWebApp | undefined {
  return typeof window === 'undefined' ? undefined : (window as TelegramWindow).Telegram?.WebApp;
}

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

function isKnownCode(value: unknown): value is keyof typeof messages {
  return typeof value === 'string' && Object.hasOwn(messages, value);
}

export function errorText(error: unknown, lang: Lang): string {
  const code = error instanceof Error ? error.message : error;
  return messages[isKnownCode(code) ? code : 'unavailable'][lang === 'ru' ? 0 : 1];
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null;
}

function responseError(status: number, body: unknown): ErrorCode {
  const code = isRecord(body) ? body.error : undefined;
  if (isKnownCode(code) && code !== 'aborted') return code;
  if (status === 401) return 'auth';
  if (status === 403) return 'denied';
  if (status === 429) return 'limited';
  return 'unavailable';
}

function isOutput(value: unknown): value is Output {
  return isRecord(value) && (value.language === 'ru' || value.language === 'en')
    && typeof value.canCreate === 'boolean' && Array.isArray(value.events)
    && typeof value.suggestedCurrency === 'string';
}

export async function call(input: Input, signal?: AbortSignal): Promise<Output> {
  if (signal?.aborted) throw new Error('aborted');
  const initData = tg()?.initData;
  if (!initData) throw new Error('auth');

  // Reject expired launch data before sending it; only the server authenticates it.
  const authDate = new URLSearchParams(initData).get('auth_date');
  const seconds = Number(authDate);
  if (!authDate || !/^\d+$/.test(authDate) || !Number.isSafeInteger(seconds)
      || seconds <= 0 || Date.now() - seconds * 1000 > 3_600_000) throw new Error('auth');

  const controller = new AbortController();
  const abort = () => controller.abort();
  signal?.addEventListener('abort', abort, { once: true });
  const timeout = setTimeout(abort, input.action === 'scan' ? 200_000 : 25_000);

  try {
    const response = await fetch('/api/mini', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', Authorization: `tma ${initData}` },
      body: JSON.stringify(input),
      credentials: 'omit',
      cache: 'no-store',
      redirect: 'error',
      referrerPolicy: 'no-referrer',
      signal: controller.signal,
    });
    const body: unknown = await response.json().catch(() => undefined);
    if (controller.signal.aborted) throw new Error('unavailable');
    if (!response.ok) throw new Error(responseError(response.status, body));
    if (!isOutput(body)) throw new Error('unavailable');
    return body;
  } catch (error) {
    if (signal?.aborted) throw new Error('aborted');
    if (error instanceof Error && isKnownCode(error.message) && error.message !== 'aborted') {
      throw new Error(error.message);
    }
    throw new Error('unavailable');
  } finally {
    clearTimeout(timeout);
    signal?.removeEventListener('abort', abort);
  }
}
