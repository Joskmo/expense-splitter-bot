import { Camera, ImagePlus, Keyboard, Pencil, ShieldCheck } from 'lucide-react';
import { useLayoutEffect, useRef, useState } from 'react';
import { call, tg } from './api';
import { t } from './kit';
import type { Draft } from './types';
import { EventFeedback, EventProgress, EventSubhead, useEventRequest } from './eventShared';
import type { EventContext } from './eventShared';

const imageLimit = 10 * 1024 * 1024;

function validImage(file: File) {
  return file.size > 0 && file.size <= imageLimit && (!file.type || file.type === 'image/png' || file.type === 'image/jpeg');
}

function imagePayload(file: File, signal: AbortSignal): Promise<string> {
  return new Promise((resolve, reject) => {
    if (signal.aborted) { reject(new Error('aborted')); return; }
    if (!validImage(file)) {
      reject(new Error('invalid'));
      return;
    }
    const reader = new FileReader();
    const abort = () => reader.abort();
    signal.addEventListener('abort', abort, { once: true });
    reader.onabort = () => reject(new Error('aborted'));
    reader.onerror = () => reject(new Error('unreadable'));
    reader.onloadend = () => signal.removeEventListener('abort', abort);
    reader.onload = () => {
      const image = typeof reader.result === 'string' ? reader.result.split(',', 2)[1] : undefined;
      if (!image || !(image.startsWith('/9j/') || image.startsWith('iVBORw0KGgo'))) reject(new Error('invalid'));
      else resolve(image);
    };
    try {
      reader.readAsDataURL(file);
    } catch (error) {
      signal.removeEventListener('abort', abort);
      reject(error);
    }
  });
}

type ScanProps = EventContext & { onBack: () => void; onManual: () => void; onEdit: (draft: Draft) => void };
type ScanSource = { qr: string } | { file: File };

export function EventScan(props: ScanProps) {
  const { event, lang, onBack, onManual, onEdit, onUpdate } = props;
  const request = useEventRequest();
  const releaseReader = useRef<(() => void) | null>(null);
  const [qr, setQr] = useState('');
  const [file, setFile] = useState<File | null>(null);
  const [message, setMessage] = useState('');
  const [fileError, setFileError] = useState('');

  function stopReader() {
    releaseReader.current?.();
  }

  useLayoutEffect(() => () => releaseReader.current?.(), []);

  async function scan(source: ScanSource) {
    if ('qr' in source && !source.qr) return;
    setMessage('');
    const output = await request.run(async (signal) => {
      const sourceData = 'qr' in source ? { qr: source.qr } : { image: await imagePayload(source.file, signal) };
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
    <div className="stack">
      <EventSubhead lang={lang} title={t(lang, 'Добавить чек', 'Add a receipt')} onBack={onBack} />
      <p className="event-privacy">
        <ShieldCheck size={19} aria-hidden="true" />
        {t(lang,
          'На фото сначала ищем и считываем QR-код. Для чеков в RUB на proverkacheka.com могут быть отправлены только фискальные данные из QR-кода. Если не удалось получить список позиций, загруженное фото может быть отправлено в OpenAI. При сканировании или вставке QR-кода распознавание текста (OCR) не используется. Можно ввести расход вручную. Не загружайте фото с личными данными. Перед сохранением вы сможете проверить позиции.',
          'For photos, we look for and read the QR code first. For receipts in RUB, only fiscal data from the QR code may be sent to proverkacheka.com. If we can’t get the item list, the uploaded photo may be sent to OpenAI. Scanning or pasting the QR code directly does not use OCR. You can enter the expense manually instead. Avoid uploading photos with personal information. You can review items before saving.')}
      </p>
      {request.busy && (
        <section className="panel stack" aria-label={t(lang, 'Распознавание чека', 'Reading receipt')}>
          <EventProgress lang={lang} label={t(lang, 'Распознаём чек…', 'Reading receipt…')} />
          <button type="button" className="btn" onClick={() => { request.cancel(); setMessage(t(lang, 'Запрос отменён.', 'Request canceled.')); }}>{t(lang, 'Отменить сканирование', 'Cancel scan')}</button>
        </section>
      )}
      {message && <p className="panel muted" role="status">{message}</p>}
      <EventFeedback lang={lang} error={request.error} onRefresh={() => void request.refresh(props)} />
      <section className="panel stack">
        <h3 className="row"><Camera size={19} aria-hidden="true" />{t(lang, 'QR-код', 'QR code')}</h3>
        <button className="btn primary" type="button" disabled={request.busy} onClick={openReader}>{t(lang, 'Открыть камеру Telegram', 'Open Telegram camera')}</button>
        <form className="stack event-paste" onSubmit={(e) => { e.preventDefault(); stopReader(); void scan({ qr: qr.trim() }); }}>
          <label className="field"><span className="row"><Keyboard size={17} aria-hidden="true" />{t(lang, 'Или вставьте содержимое QR-кода', 'Or paste the QR contents')}</span>
            <textarea value={qr} rows={2} autoCapitalize="off" spellCheck={false} disabled={request.busy} onChange={(e) => { setQr(e.target.value); request.clearError(); }} />
          </label>
          <button className="btn" type="submit" disabled={request.busy || !qr.trim()}>{t(lang, 'Прочитать QR-код', 'Read QR code')}</button>
        </form>
      </section>
      <section className="panel stack">
        <h3 className="row"><ImagePlus size={19} aria-hidden="true" />{t(lang, 'Фото чека', 'Receipt photo')}</h3>
        <label className="field">{t(lang, 'Выберите PNG или JPEG до 10 МиБ', 'Choose a PNG or JPEG up to 10 MiB')}
          <input type="file" accept="image/png,image/jpeg,.png,.jpeg,.jpg" disabled={request.busy} onChange={(e) => {
            const selected = e.currentTarget.files?.[0] ?? null;
            const valid = selected !== null && validImage(selected);
            setFile(valid ? selected : null);
            setFileError(selected && !valid ? t(lang, 'Выберите непустое изображение JPEG или PNG до 10 МиБ.', 'Choose a nonempty JPEG or PNG up to 10 MiB.') : '');
            if (selected && !valid) e.currentTarget.value = '';
            request.clearError();
          }} />
        </label>
        {fileError && <p className="error" role="alert">{fileError}</p>}
        <button className="btn" type="button" disabled={request.busy || !file} onClick={() => { if (file) { stopReader(); void scan({ file }); } }}>{t(lang, 'Отправить фото', 'Send photo')}</button>
      </section>
      <button className="btn event-manual-fallback" type="button" onClick={onManual}><Pencil size={17} aria-hidden="true" />{t(lang, 'Вместо этого ввести расход вручную', 'Enter an expense manually instead')}</button>
    </div>
  );
}
