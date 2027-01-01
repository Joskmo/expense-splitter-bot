import { X } from 'lucide-react';
import { useEffect, useId, useRef } from 'react';
import type { MouseEvent, ReactNode } from 'react';

function hitsBackdrop(event: MouseEvent<HTMLDialogElement>): boolean {
  if (event.target !== event.currentTarget) return false;
  const { left, right, top, bottom } = event.currentTarget.getBoundingClientRect();
  return event.clientX < left || event.clientX >= right || event.clientY < top || event.clientY >= bottom;
}

export function Sheet({ title, label, close, children, footer, head, notice, busy }: {
  title: string;
  label: string;
  close: () => void;
  children: ReactNode;
  footer: ReactNode;
  head?: string;
  notice?: ReactNode;
  busy?: boolean;
}) {
  const ref = useRef<HTMLDialogElement>(null);
  const backdropDown = useRef(false);
  const titleId = useId();
  useEffect(() => {
    const dialog = ref.current;
    if (!dialog) return;
    const opener = document.activeElement;
    const scroll = dialog.closest('.receipt-editor')?.querySelector<HTMLElement>('.receipt-scroll');
    dialog.showModal();
    return () => {
      dialog.close();
      if (opener instanceof HTMLElement && opener.isConnected) opener.focus({ preventScroll: true });
      else if (scroll?.isConnected) scroll.focus({ preventScroll: true });
    };
  }, []);

  return (
    <dialog
      ref={ref}
      className="receipt-sheet"
      aria-labelledby={titleId}
      onCancel={(event) => { event.preventDefault(); close(); }}
      onPointerDown={(event) => { backdropDown.current = hitsBackdrop(event); }}
      onPointerCancel={() => { backdropDown.current = false; }}
      onClick={(event) => {
        if (backdropDown.current && hitsBackdrop(event)) close();
        backdropDown.current = false;
      }}
    >
      <div className="receipt-sheet-layout">
        <header className="receipt-sheet-head">
          <div>
            {head && <p className="receipt-kicker">{head}</p>}
            <h2 id={titleId}>{title}</h2>
          </div>
          <button type="button" className="receipt-icon" aria-label={label} disabled={busy} onClick={close}><X size={21} aria-hidden="true" /></button>
        </header>
        <div className="receipt-sheet-body" tabIndex={0}>{children}</div>
        <footer className="receipt-sheet-foot">
          {notice}
          <div className="receipt-sheet-actions">{footer}</div>
        </footer>
      </div>
    </dialog>
  );
}
