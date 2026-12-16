<script setup lang="ts">
import { Star } from '@lucide/vue'

/**
 * Up to three stars for a day (ADR-102): outline = not reached, filled = reached.
 * Shape carries the state, never colour alone; the screen-reader text names the count.
 */
defineProps<{ n: number; label?: string }>()
</script>

<template>
  <span class="inline-flex items-center gap-0.5" role="img" :aria-label="label ?? $t('today.stars.of', { n })">
    <Star
      v-for="i in 3"
      :key="i"
      class="size-3.5"
      :class="i <= n ? 'fill-current text-foreground' : 'text-muted-foreground'"
      aria-hidden="true"
    />
  </span>
</template>
