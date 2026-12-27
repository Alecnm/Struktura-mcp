<template>
  <TransitionGroup name="flash">
    <Message v-for="item in flash.items" :key="item.type" :severity="severityFor(item.type)">
      {{ item.message }}
    </Message>
  </TransitionGroup>
</template>

<script setup lang="ts">
import { useFlash, type FlashItem } from './useFlash'

const flash = useFlash()

const severityFor = (type: string): string => {
  if (type === 'error') return 'error'
  if (type === 'warning') return 'warn'
  return 'info'
}
</script>
