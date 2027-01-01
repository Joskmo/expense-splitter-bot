import { tg } from '@/shared/telegram/webApp';
import type { ErrorCode, Input, Output } from './contracts';
import { isKnownCode } from './errors';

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
