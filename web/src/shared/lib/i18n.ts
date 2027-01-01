import type { Lang } from '@/shared/api/contracts';

export function t(lang: Lang, ru: string, en: string): string {
  return lang === 'ru' ? ru : en;
}
