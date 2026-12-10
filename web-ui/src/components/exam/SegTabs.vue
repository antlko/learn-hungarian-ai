<script setup lang="ts">
/** A segmented switch (the pill pattern of Today's view switch): one choice, always visible. */
defineProps<{ items: { key: string; label: string }[]; label: string }>()
const model = defineModel<string>({ required: true })
</script>

<template>
  <div
    class="flex gap-1 overflow-x-auto rounded-full bg-muted p-1"
    role="group"
    :aria-label="label"
  >
    <button
      v-for="it in items"
      :key="it.key"
      type="button"
      class="min-h-11 flex-1 shrink-0 cursor-pointer rounded-full px-3 text-sm font-medium whitespace-nowrap transition-colors focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
      :class="model === it.key ? 'bg-card text-foreground shadow-sm' : 'text-muted-foreground hover:text-foreground'"
      :aria-pressed="model === it.key"
      @click="model = it.key"
    >
      {{ it.label }}
    </button>
  </div>
</template>
