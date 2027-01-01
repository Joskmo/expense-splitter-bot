import { useEffect } from 'react';
import { tg } from '@/shared/telegram/webApp';
import type { Lang } from '@/shared/api/contracts';

export function useTelegram(language: Lang | undefined) {
  const telegram = tg();
  const signed = Boolean(telegram?.initData);
  const lang: Lang = language ?? (navigator.language.toLowerCase().split('-')[0] === 'ru' ? 'ru' : 'en');

  useEffect(() => {
    document.documentElement.lang = lang;
  }, [lang]);

  useEffect(() => {
    if (!signed || !telegram) return;
    const root = document.documentElement;
    function applyTheme() {
      const scheme = telegram?.colorScheme;
      if (scheme === 'light' || scheme === 'dark') root.dataset.theme = scheme;
      else delete root.dataset.theme;
    }
    applyTheme();
    telegram.onEvent?.('themeChanged', applyTheme);
    telegram.ready?.();
    telegram.expand?.();
    // In-app Back respects the current subview and the receipt discard dialog.
    telegram.BackButton?.hide();
    return () => {
      telegram.offEvent?.('themeChanged', applyTheme);
      delete root.dataset.theme;
    };
  }, [signed, telegram]);

  return { telegram, signed, lang };
}
