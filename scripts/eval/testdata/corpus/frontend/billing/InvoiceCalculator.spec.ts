import { calculateInvoiceTotals, calculateSubtotal } from './InvoiceCalculator'

test('calculateInvoiceTotals adds tax', () => {
  const items = [{ name: 'Consulting', quantity: 2, unitPriceCents: 5000 }]
  expect(calculateSubtotal(items)).toBe(10000)
  expect(calculateInvoiceTotals(items).totalCents).toBe(10800)
})
