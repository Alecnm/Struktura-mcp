<template>
  <section class="invoice-summary">
    <span class="subtotal">{{ formatCents(totals.subtotalCents) }}</span>
    <span class="tax">{{ formatCents(totals.taxCents) }}</span>
    <strong class="total">{{ formatCents(totals.totalCents) }}</strong>
  </section>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { calculateInvoiceTotals } from './InvoiceCalculator'
import type { LineItem } from './types'

const props = defineProps<{
  items: LineItem[]
  taxRate?: number
}>()

const totals = computed(() => calculateInvoiceTotals(props.items, props.taxRate))
const formatCents = (cents: number): string => `$${(cents / 100).toFixed(2)}`
</script>
