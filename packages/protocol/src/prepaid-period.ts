/** Prepaid plans: a plan paid once for one calendar month or year. The Relay
 * grants this period; the checkout shows it. */

/** One calendar month or year after `from`. A month that has no such day ends
 * on its last day (31 January + 1 month = 28 or 29 February). */
export function prepaidEnd(from: string, interval: "month" | "year") {
  const start = new Date(from),
    end = new Date(start);
  if (interval === "year") end.setUTCFullYear(start.getUTCFullYear() + 1);
  else end.setUTCMonth(start.getUTCMonth() + 1);
  const months = (interval === "year" ? 12 : 1) + start.getUTCMonth();
  if (end.getUTCMonth() !== months % 12) end.setUTCDate(0);
  return end.toISOString();
}

/** When a prepaid purchase made now would end: after the same plan's running
 * prepaid period, if there is one, otherwise one period from now. */
export function prepaidEndAfter(
  currentEnd: string | null | undefined,
  interval: "month" | "year",
  now = new Date().toISOString(),
) {
  return prepaidEnd(currentEnd && currentEnd > now ? currentEnd : now, interval);
}

/** A prepaid order's CNY amount, in fen: the USD price at `rate` CNY per USD,
 * rounded to whole yuan. Alipay on the Stripe account takes CNY, not USD. */
export const prepaidCnyFen = (usdCents: number, rate: number) =>
  Math.round((usdCents * rate) / 100) * 100;
