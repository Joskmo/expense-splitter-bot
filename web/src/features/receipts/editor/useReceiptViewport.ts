import { useEffect } from 'react';
import type { RefObject } from 'react';

export function useReceiptViewport(editor: RefObject<HTMLElement | null>) {
  useEffect(() => {
    const root = editor.current;
    const viewport = window.visualViewport;
    if (!root || !viewport) return;
    // The keyboard may resize only the visual viewport, not CSS viewport units.
    const syncViewport = () => {
      if (viewport.scale !== 1 || viewport.height >= window.innerHeight) {
        root.style.removeProperty('--receipt-visible-height');
        root.style.removeProperty('--receipt-viewport-bottom');
        return;
      }
      root.style.setProperty('--receipt-visible-height', `${viewport.height}px`);
      root.style.setProperty('--receipt-viewport-bottom', `${Math.max(0, window.innerHeight - viewport.height - viewport.offsetTop)}px`);
    };
    syncViewport();
    viewport.addEventListener('resize', syncViewport);
    viewport.addEventListener('scroll', syncViewport);
    return () => {
      viewport.removeEventListener('resize', syncViewport);
      viewport.removeEventListener('scroll', syncViewport);
    };
  }, [editor]);
}
