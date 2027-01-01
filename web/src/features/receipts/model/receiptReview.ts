export function reviewTotals(
  full: bigint,
  shared: bigint,
  saved?: bigint,
): { from?: bigint; to: bigint } {
  const from = saved ?? full;
  return from === shared ? { to: shared } : { from, to: shared };
}
