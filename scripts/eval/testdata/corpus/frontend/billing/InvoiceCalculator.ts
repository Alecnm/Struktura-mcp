import type { InvoiceTotals, LineItem } from './types'

export const DEFAULT_TAX_RATE = 0.08

export function calculateSubtotal(items: LineItem[]): number {
  return items.reduce((total, item) => total + item.quantity * item.unitPriceCents, 0)
}

export function calculateInvoiceTotals(items: LineItem[], taxRate = DEFAULT_TAX_RATE): InvoiceTotals {
  const subtotalCents = calculateSubtotal(items)
  const taxCents = Math.round(subtotalCents * taxRate)
  return { subtotalCents, taxCents, totalCents: subtotalCents + taxCents }
}
