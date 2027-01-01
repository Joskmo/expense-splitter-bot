import { call } from '@/shared/api/client';
import type { Draft, EventData, Output } from '@/shared/api/contracts';
import type { Target } from './entry';

export type Loading = { kind: 'loading'; target: Target };
export type EventPage = {
  kind: 'event'; event: EventData; visit: object; saved?: boolean;
  refresh?: { kind: 'loading' } | { kind: 'error'; error: unknown };
};
export type Page =
  | Loading
  | { kind: 'error'; target: Target; error: unknown }
  | { kind: 'home' }
  | { kind: 'create' }
  | EventPage
  | { kind: 'editor'; event: EventData; draft: Draft };

type Overview = Pick<Output, 'language' | 'canCreate' | 'events' | 'suggestedCurrency' | 'admin'>;
export type State = { page: Page; overview: Overview | null };

export function overviewOf({ language, canCreate, events, suggestedCurrency, admin }: Output): Overview {
  return { language, canCreate, events, suggestedCurrency, admin };
}

export function eventPage(event: EventData, saved = false): EventPage {
  return { kind: 'event', event, visit: {}, saved };
}

export function loading(target: Target): Loading {
  return { kind: 'loading', target };
}

export async function readTarget(target: Target): Promise<State> {
  if (target.action === 'invalid') throw new Error('Invalid entry link');
  const output = await call(target);
  const overview = overviewOf(output);
  if (target.action === 'list') return { page: { kind: 'home' }, overview };
  if (output.event?.id !== target.eventId) throw new Error('Missing event');
  if (target.action === 'open') return { page: eventPage(output.event), overview };
  if (!output.draft) throw new Error('Missing receipt draft');
  return { page: { kind: 'editor', event: output.event, draft: output.draft }, overview };
}
