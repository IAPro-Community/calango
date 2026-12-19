/** USD micros are calculated from the configured tariff, not a provider invoice.
 * Preserve the ledger's six-decimal precision, including small non-zero amounts.
 */
export function formatMicroUSD(micros: number, locale?: string): string {
  return new Intl.NumberFormat(locale, {
    style: 'currency',
    currency: 'USD',
    minimumFractionDigits: 2,
    maximumFractionDigits: 6,
  }).format(micros / 1_000_000);
}
