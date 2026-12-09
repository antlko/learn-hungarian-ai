<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { api } from '@/api'
import type { SpellingResponse } from '@/types'

/**
 * Words whose latest typed answer was accepted without the right marks, with
 * the full spelling. Display only (ADR-094): it reads the review log, writes
 * nothing, schedules nothing and scores nothing. A word leaves the list by
 * itself once it is typed with its marks. A failed load hides the card rather
 * than shouting: the list is a convenience, not a verdict.
 */
const data = ref<SpellingResponse | null>(null)
const failed = ref(false)

onMounted(async () => {
  try {
    data.value = await api.spelling()
  } catch {
    failed.value = true
  }
})
</script>

<template>
  <Card v-if="!failed && data" variant="quiet" class="card-in" style="--i: 4" data-testid="spelling-list">
    <CardHeader class="pb-3">
      <CardTitle class="text-base">{{ $t('progress.spelling.title') }}</CardTitle>
      <p class="text-xs text-muted-foreground">{{ $t('progress.spelling.intro') }}</p>
    </CardHeader>
    <CardContent class="pb-6">
      <p v-if="!data.items.length" class="text-sm text-muted-foreground" data-testid="spelling-empty">
        {{ $t('progress.spelling.empty') }}
      </p>
      <ul v-else class="flex flex-col divide-y divide-border-subtle">
        <li v-for="it in data.items" :key="it.noteId" class="flex flex-wrap items-baseline gap-x-3 gap-y-0.5 py-2">
          <span class="font-mono text-base text-muted-foreground" lang="hu">{{ it.typed }}</span>
          <span aria-hidden="true" class="text-muted-foreground">→</span>
          <span class="font-mono text-base font-medium text-foreground" lang="hu">{{ it.correct }}</span>
          <span class="text-xs text-muted-foreground">{{ $t(`progress.spelling.kind.${it.kind}`) }}</span>
        </li>
      </ul>
      <p v-if="data.total > data.items.length" class="mt-2 text-xs text-muted-foreground">
        {{ $t('progress.spelling.more', { n: data.total - data.items.length }) }}
      </p>
    </CardContent>
  </Card>
</template>
