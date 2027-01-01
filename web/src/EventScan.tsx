import { Camera, ImagePlus, Keyboard, Pencil, ShieldCheck } from 'lucide-react';
import { useLayoutEffect, useRef, useState } from 'react';
import { call, tg } from './api';
import { t } from './kit';
import { acceptsPhoto, imagePayload, PhotoError } from './photo';
import type { Draft } from './types';
import { EventFeedback, EventProgress, EventSubhead, useEventRequest } from './eventShared';
import type { EventContext } from './eventShared';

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
      <EventFeedback lang={lang} error={photoError ? null : request.error} onRefresh={() => void request.refresh(props)} />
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
        <label className="field">{t(lang, 'Выберите PNG или JPEG до 20 МиБ', 'Choose a PNG or JPEG up to 20 MiB')}
          <input type="file" accept="image/png,image/jpeg,.png,.jpeg,.jpg" disabled={request.busy} onChange={(e) => {
            const selected = e.currentTarget.files?.[0] ?? null;
            const valid = selected !== null && acceptsPhoto(selected);
            setFile(valid ? selected : null);
            setFileError(selected && !valid ? t(lang, 'Выберите непустое изображение JPEG или PNG до 20 МиБ.', 'Choose a nonempty JPEG or PNG up to 20 MiB.') : '');
            if (selected && !valid) e.currentTarget.value = '';
            request.clearError();
          }} />
        </label>
        <p className="muted">{t(lang,
          'Фото загружается только после нажатия «Отправить фото». Большие изображения обрабатываются на вашем устройстве перед отправкой.',
          'The photo is uploaded only when you tap “Send photo”. Large images are processed on your device before upload.')}</p>
        {photoErrorText && <p className="error" role="alert">{photoErrorText} {t(lang,
          'Вместо этого можно отправить фото как файл в чате с ботом в Telegram.',
          'You can send the photo as a file in the Telegram chat with the bot instead.')}</p>}
        <button className="btn" type="button" disabled={request.busy || !file} onClick={() => { if (file) { stopReader(); void scan({ file }); } }}>{t(lang, 'Отправить фото', 'Send photo')}</button>
      </section>
      <button className="btn event-manual-fallback" type="button" onClick={onManual}><Pencil size={17} aria-hidden="true" />{t(lang, 'Вместо этого ввести расход вручную', 'Enter an expense manually instead')}</button>
    </div>
  );
}
