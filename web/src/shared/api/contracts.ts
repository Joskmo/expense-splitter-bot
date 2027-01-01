export type Lang = 'ru' | 'en';

export interface Line {
  name: string;
  /** Discounted full row amount, in minor units. */
  amount: number;
  quantity: number;
  kept: number;
  /** Original seat IDs; an empty array means everyone. */
  targets: number[];
}

export interface Summary {
  id: string;
  title: string;
  currency: string;
  scale: number;
  total: number;
  /** Positive means the viewer is owed money. */
  balance: number;
  people: number;
  owner: boolean;
}

export interface Member {
  id: number;
  name: string;
  sponsor: number;
  active: boolean;
  linked: boolean;
  paid: number;
  share: number;
  balance: number;
}

export interface Expense {
  /** Stable expense number within the event. */
  number: number;
  version: number;
  amount: number;
  comment: string;
  payer: number;
  created: string;
  deleted: boolean;
  receipt: boolean;
  mine: boolean;
  /** Included rows only, already prorated. */
  items: Line[];
  share: number;
}

export interface Transfer {
  from: number;
  to: number;
  amount: number;
}

export interface EventData extends Summary {
  me: number;
  days: number;
  token: string;
  members: Member[];
  expenses: Expense[];
  transfers: Transfer[];
}

export interface Draft {
  id: string;
  number: number;
  version: number;
  comment: string;
  /** Full, unprorated rows, including excluded rows. */
  lines: Line[];
  seats: number[];
  token: string;
}

export interface AdminAccount {
  id: number;
  name: string;
  blocked: boolean;
  guest: boolean;
  requested: boolean;
}

export interface Input {
  action: string;
  eventId?: string;
  number?: number;
  version?: number;
  draftId?: string;
  title?: string;
  currency?: string;
  name?: string;
  member?: number;
  sponsor?: number;
  days?: number;
  amount?: number;
  comment?: string;
  lines?: Line[];
  qr?: string;
  image?: string;
  requestId?: string;
  token?: string;
  account?: number;
}

export interface Output {
  language: Lang;
  canCreate: boolean;
  events: Summary[];
  event?: EventData;
  draft?: Draft;
  invite?: string;
  saved?: boolean;
  suggestedCurrency: string;
  admin?: boolean;
  accounts?: AdminAccount[];
  capacity?: number;
}

export type ErrorCode = 'auth' | 'denied' | 'stale' | 'invalid' | 'busy' | 'quota'
  | 'unreadable' | 'currency' | 'unavailable' | 'limited';
