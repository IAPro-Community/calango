import { describe, expect, it } from 'vitest';
import { formatMicroUSD } from './format-cost';

describe('formatMicroUSD', () => {
  it('preserves ledger precision, including a single micro-dollar', () => {
    expect(formatMicroUSD(1, 'en-US')).toBe('$0.000001');
    expect(formatMicroUSD(12_345, 'en-US')).toBe('$0.012345');
    expect(formatMicroUSD(2_500_000, 'en-US')).toBe('$2.50');
    expect(formatMicroUSD(0, 'en-US')).toBe('$0.00');
  });

  it('respects the interface locale', () => {
    expect(formatMicroUSD(1, 'pt-BR')).toContain('0,000001');
    expect(formatMicroUSD(2_500_000, 'es-ES')).toContain('2,50');
  });
});
