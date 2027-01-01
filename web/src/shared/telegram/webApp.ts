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
