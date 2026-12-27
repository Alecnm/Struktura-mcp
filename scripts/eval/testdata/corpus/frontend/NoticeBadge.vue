<template>
  <button
    class="notice-badge"
    :class="severityClass"
    :aria-expanded="expanded"
    :aria-label="label"
    @click="emit('toggle', expanded)"
    v-if="visible"
  >
    {{ label }}
    <slot />
  </button>
</template>

<script setup lang="ts">
import { computed } from 'vue'

interface Props {
  label: string
  severity?: 'info' | 'warning'
  expanded?: boolean
  visible?: boolean
}

const props = defineProps<Props>()
const emit = defineEmits<{
  (event: 'toggle', expanded: boolean): void
  (event: 'dismiss'): void
}>()

const severityClass = computed(() => (props.severity === 'warning' ? 'notice-badge--warning' : 'notice-badge--info'))
</script>
