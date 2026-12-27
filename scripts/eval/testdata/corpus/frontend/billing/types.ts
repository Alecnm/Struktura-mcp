export interface LineItem {
  name: string
  quantity: number
  unitPriceCents: number
}

export interface InvoiceTotals {
  subtotalCents: number
  taxCents: number
  totalCents: number
}
