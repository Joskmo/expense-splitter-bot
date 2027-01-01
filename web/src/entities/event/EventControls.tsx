import { ArrowLeft, LoaderCircle } from 'lucide-react';
import type { Lang } from '@/shared/api/contracts';
import { errorText } from '@/shared/api/errors';
import { t } from '@/shared/lib/i18n';

export function EventSubhead({ lang, title, onBack }: { lang: Lang; title: string; onBack: () => void }) {
  return (
    <header className="event-subhead">
      <button className="icon event-back" type="button" onClick={onBack} aria-label={t(lang, 'Назад', 'Back')}>
        <ArrowLeft size={20} aria-hidden="true" />
      </button>
      <h2 tabIndex={-1}>{title}</h2>
    </header>
  );
}

export function EventFeedback({ lang, error, onRefresh }: {
  lang: Lang;
  error: Error | null;
  onRefresh?: () => void;
}) {
  if (!error) return null;
  const refreshable = ['stale', 'denied', 'currency'].includes(error.message);
  return (
    <div className="event-feedback">
      <p className="error" role="alert">{errorText(error, lang)}</p>
      {refreshable && onRefresh && (
        <button type="button" className="btn" onClick={onRefresh}>{t(lang, 'Обновить событие', 'Refresh event')}</button>
      )}
    </div>
  );
}

export function EventProgress({ lang, label }: { lang: Lang; label?: string }) {
  return <p className="event-progress row" role="status"><LoaderCircle size={18} aria-hidden="true" />{label ?? t(lang, 'Подождите…', 'Working…')}</p>;
}

export function EventConfirm({ lang, text, label, onConfirm, onCancel, disabled, danger = true }: {
  lang: Lang;
  text: string;
  label: string;
  onConfirm: () => void;
  onCancel: () => void;
  disabled?: boolean;
  danger?: boolean;
}) {
  return (
    <section className="event-confirm stack" aria-label={label}>
      <p>{text}</p>
      <div className="event-button-row">
        <button className="btn" type="button" onClick={onCancel} disabled={disabled}>{t(lang, 'Отмена', 'Cancel')}</button>
        <button className={`btn ${danger ? 'danger' : 'primary'}`} type="button" onClick={onConfirm} disabled={disabled}>{label}</button>
      </div>
    </section>
  );
}
