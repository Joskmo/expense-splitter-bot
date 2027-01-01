export type Target =
  | { action: 'list' }
  | { action: 'open'; eventId: string }
  | { action: 'draft'; eventId: string; draftId: string }
  | { action: 'draft'; eventId: string; number: number }
  | { action: 'invalid' };

export function entryTarget(search: string): Target {
  const params = new URLSearchParams(search);
  const eventId = params.get('event');
  const draftId = params.get('draft');
  const expense = params.get('expense');

  if (['event', 'draft', 'expense'].some((key) => params.getAll(key).length > 1)) return { action: 'invalid' };
  if (eventId === null && draftId === null && expense === null) return { action: 'list' };
  if (!eventId || (draftId !== null && expense !== null)) return { action: 'invalid' };
  if (draftId !== null) return draftId ? { action: 'draft', eventId, draftId } : { action: 'invalid' };
  if (expense !== null) {
    const number = Number(expense);
    if (!/^[1-9][0-9]*$/.test(expense) || !Number.isSafeInteger(number)) return { action: 'invalid' };
    return { action: 'draft', eventId, number };
  }
  return { action: 'open', eventId };
}

export function clearEntry(includeEvent: boolean) {
  const url = new URL(window.location.href);
  const previous = url.search;
  if (includeEvent) url.searchParams.delete('event');
  url.searchParams.delete('draft');
  url.searchParams.delete('expense');
  if (url.search !== previous) window.history.replaceState(window.history.state, '', url);
}
