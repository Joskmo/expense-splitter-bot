import { Camera, ChevronDown, ImagePlus, Keyboard, Pencil } from 'lucide-react';
import { useId, useLayoutEffect, useRef, useState } from 'react';
import { call } from '@/shared/api/client';
import { tg } from '@/shared/telegram/webApp';
import { t } from '@/shared/lib/i18n';
import { acceptsPhoto, imagePayload, PhotoError } from './photo';
import type { Draft, Lang } from '@/shared/api/contracts';
import { EventFeedback, EventProgress, EventSubhead } from '@/entities/event/EventControls';
import { useEventRequest } from '@/entities/event/useEventRequest';
import type { EventContext } from '@/entities/event/useEventRequest';
import './scan.css';

type ScanProps = EventContext & { onBack: () => void; onManual: () => void; onEdit: (draft: Draft) => void };
type ScanSource = { qr: string } | { file: File };

function fileSize(bytes: number, lang: Lang) {
  const format = (value: number) => new Intl.NumberFormat(lang, { maximumFractionDigits: 1 }).format(value);
  if (bytes >= 1024 ** 2) return `${format(bytes / 1024 ** 2)} ${t(lang, 'МиБ', 'MiB')}`;
  if (bytes >= 1024) return `${format(bytes / 1024)} ${t(lang, 'КиБ', 'KiB')}`;
  return `${format(bytes)} ${t(lang, 'Б', 'B')}`;
}

export function EventScan(props: ScanProps) {
  const { event, lang, onBack, onManual, onEdit, onUpdate } = props;
  const request = useEventRequest();
  const photoId = useId();
  const releaseReader = useRef<(() => void) | null>(null);
  const [qr, setQr] = useState('');
  const [file, setFile] = useState<File | null>(null);
  const [message, setMessage] = useState('');
  const [fileError, setFileError] = useState('');
  const photoError = request.error instanceof PhotoError ? request.error : null;
  const photoErrorText = fileError || (photoError && (photoError.kind === 'invalid'
    ? t(lang, 'Не удалось открыть JPEG или PNG. Возможно, файл повреждён или не поддерживается.', 'Couldn’t open the JPEG or PNG. The file may be damaged or unsupported.')
    : t(lang, 'Не удалось подготовить фото на этом устройстве.', 'Couldn’t prepare the photo on this device.')));

  function stopReader() {
    releaseReader.current?.();
  }

  useLayoutEffect(() => () => releaseReader.current?.(), []);

  async function scan(source: ScanSource) {
    if ('qr' in source && !source.qr) return;
    setMessage('');
    const output = await request.run(async (signal) => {
      const sourceData = 'qr' in source ? { qr: source.qr } : { image: await imagePayload(source.file, signal) };
      if (signal.aborted) throw new Error('aborted');
      const result = await call({ action: 'scan', eventId: event.id, currency: event.currency, ...sourceData }, signal);
      if (!result.draft) throw new Error('unavailable');
      return result;
    });
    if (output?.draft) {
      onUpdate(output);
      onEdit(output.draft);
    }
  }

  function openReader() {
    stopReader();
    request.clearError();
    setMessage('');
    const app = tg();
    const unavailable = t(lang, 'Камера Telegram недоступна. Вставьте содержимое QR-кода или загрузите фото.', 'The Telegram camera is unavailable. Paste the QR contents or upload a photo.');
    if (!app || typeof app.showScanQrPopup !== 'function') { setMessage(unavailable); return; }

    let listening = true;
    const nativeClosed = () => detach();
    function detach() {
      if (!listening) return;
      listening = false;
      if (releaseReader.current === close) releaseReader.current = null;
      try { app?.offEvent?.('scanQrPopupClosed', nativeClosed); } catch { /* Older Telegram clients may not expose this event. */ }
    }
    function close() {
      detach();
      try { app?.closeScanQrPopup?.(); } catch { /* Older clients may already have dismissed the scanner. */ }
    }
    releaseReader.current = close;
    try {
      // Checking the SDK version prevents a silent no-op in old clients.
      if (typeof app.isVersionAtLeast === 'function' && !app.isVersionAtLeast('6.4')) throw new Error('unsupported');
      app.onEvent?.('scanQrPopupClosed', nativeClosed);
      app.showScanQrPopup({ text: t(lang, 'Наведите камеру на QR-код чека.', 'Point the camera at the receipt QR code.') }, (value) => {
        if (!listening) return true;
        if (!value.trim()) return false;
        detach();
        void scan({ qr: value.trim() });
        return true;
      });
    } catch {
      close();
      setMessage(unavailable);
    }
  }

  return (
    <div className="event-scan stack">
      <EventSubhead lang={lang} title={t(lang, 'Добавить чек', 'Add a receipt')} onBack={onBack} />
      <section className="scan-photo panel stack" aria-label={t(lang, 'Фото чека', 'Receipt photo')}>
        <label className="scan-picker">
          <input className="sr-only" type="file" accept="image/png,image/jpeg,.png,.jpeg,.jpg"
            aria-labelledby={`${photoId}-pick`}
            aria-describedby={`${photoId}-limits ${photoId}-privacy${file ? ` ${photoId}-file` : ''}${photoErrorText ? ` ${photoId}-error` : ''}`}
            aria-invalid={photoErrorText ? true : undefined} disabled={request.busy} onChange={(e) => {
              const selected = e.currentTarget.files?.[0] ?? null;
              const valid = selected !== null && acceptsPhoto(selected);
              setFile(valid ? selected : null);
              setFileError(selected && !valid ? t(lang, 'Выберите непустое изображение JPEG или PNG до 20 МиБ.', 'Choose a nonempty JPEG or PNG up to 20 MiB.') : '');
              if (selected && !valid) e.currentTarget.value = '';
              setMessage('');
              request.clearError();
            }} />
          <span className="scan-picker-face">
            <span className="scan-picker-mark"><ImagePlus size={22} aria-hidden="true" /></span>
            <span className="scan-picker-copy">
              <strong id={`${photoId}-pick`}>{file ? t(lang, 'Заменить фото', 'Replace photo') : t(lang, 'Выбрать фото', 'Choose photo')}</strong>
              <small id={`${photoId}-limits`}>{t(lang, 'JPEG или PNG · до 20 МиБ', 'JPEG or PNG · up to 20 MiB')}</small>
            </span>
          </span>
        </label>
        {file && <p className="scan-selected" id={`${photoId}-file`}><bdi>{file.name}</bdi><small>{fileSize(file.size, lang)}</small></p>}
        <p className="scan-privacy" id={`${photoId}-privacy`}>
          {t(lang, 'Сначала проверим QR. Если товары не найдены, можем отправить фото в OpenAI.', 'We check the QR first. If no items are found, we may send the photo to OpenAI.')}
        </p>
        <details className="scan-privacy-details">
          <summary>
            {t(lang, 'Как обрабатывается фото', 'How we process the photo')}
            <ChevronDown size={16} aria-hidden="true" />
          </summary>
          <p>{t(lang,
            'Фото отправляется только после нажатия «Отправить фото». Бот считывает QR-код локально. Для чеков в RUB сторонний сервис proverkacheka.com может получить только фискальные данные из QR-кода, а не фото. Не отправляйте фото с личными данными.',
            'The photo is uploaded only when you tap “Send photo”. The bot reads the QR code locally. For RUB receipts, the third-party service proverkacheka.com may receive only fiscal data from the QR code, not the photo. Don’t send photos with personal information.')}</p>
        </details>
        {photoErrorText && <p className="error" role="alert" id={`${photoId}-error`}>{photoErrorText} {t(lang,
          'Можно отправить фото как файл в чате с ботом.',
          'You can send the photo as a file in the bot chat instead.')}</p>}
        {file && <button className="btn primary" type="button" aria-describedby={`${photoId}-privacy`} disabled={request.busy} onClick={() => { stopReader(); void scan({ file }); }}>{t(lang, 'Отправить фото', 'Send photo')}</button>}
      </section>
      {request.busy && (
        <section className="panel stack" aria-label={t(lang, 'Распознавание чека', 'Reading receipt')}>
          <EventProgress lang={lang} label={t(lang, 'Распознаём чек…', 'Reading receipt…')} />
          <button type="button" className="btn" onClick={() => { request.cancel(); setMessage(t(lang, 'Запрос отменён.', 'Request canceled.')); }}>{t(lang, 'Отменить сканирование', 'Cancel scan')}</button>
        </section>
      )}
      {message && <p className="panel muted" role="status">{message}</p>}
      <EventFeedback lang={lang} error={photoError ? null : request.error} onRefresh={() => void request.refresh(props)} />
      <section className="scan-alternatives panel stack" aria-label={t(lang, 'QR-код', 'QR code')}>
        <button className="btn" type="button" disabled={request.busy} onClick={openReader}>
          <Camera size={19} aria-hidden="true" />{t(lang, 'Сканировать QR', 'Scan QR code')}
        </button>
        <details className="scan-qr">
          <summary>
            <Keyboard size={18} aria-hidden="true" />{t(lang, 'Вставить данные QR', 'Paste QR contents')}
            <ChevronDown size={18} aria-hidden="true" />
          </summary>
          <form className="stack" onSubmit={(e) => { e.preventDefault(); stopReader(); void scan({ qr: qr.trim() }); }}>
            <label className="field">{t(lang, 'Содержимое QR-кода', 'QR code contents')}
              <textarea value={qr} rows={2} autoCapitalize="off" spellCheck={false} disabled={request.busy} onChange={(e) => { setQr(e.target.value); request.clearError(); }} />
            </label>
            <button className="btn" type="submit" disabled={request.busy || !qr.trim()}>{t(lang, 'Прочитать QR-код', 'Read QR code')}</button>
          </form>
        </details>
      </section>
      <button className="btn scan-manual" type="button" disabled={request.busy} onClick={onManual}><Pencil size={17} aria-hidden="true" />{t(lang, 'Ввести расход вручную', 'Enter expense manually')}</button>
    </div>
  );
}
