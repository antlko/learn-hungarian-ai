<script setup lang="ts">
import { computed, onUnmounted, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { Star } from '@lucide/vue'
import StarRow from '@/components/common/StarRow.vue'
import { useI18n } from 'vue-i18n'
import { starThresholds } from '@/lib/stars'
import { useDeckStore } from '@/stores/deck'

/**
 * Today's stars in the topbar, openable into a small look at the last two
 * weeks (ADR-102). Stars are a quiet record of minutes worked — never a score,
 * never a reward: the panel shows the number of minutes behind each bar.
 * Shape (filled / outline star) carries the state, not colour.
 */
const route = useRoute()
const deck = useDeckStore()
const { d: fmtDate } = useI18n()

const open = ref(false)
const thresholds = computed(() => starThresholds(deck.streakMinutes, deck.dailyMinutes))
const minutesToday = computed(() => Math.floor(deck.todayActiveMs / 60000))

/** Minutes until the next star today, or null when all three are in. */
const toNext = computed(() => {
  const next = thresholds.value.find((t) => minutesToday.value < t)
  return next === undefined ? null : next - minutesToday.value
})

const DAYS = 14
const bars = computed(() => {
  const byDay = new Map(deck.days.map((r) => [r.day, r]))
  const out = []
  const now = new Date()
  for (let i = DAYS - 1; i >= 0; i--) {
    const date = new Date(now)
    date.setDate(now.getDate() - i)
    const key = [
      date.getFullYear(),
      String(date.getMonth() + 1).padStart(2, '0'),
      String(date.getDate()).padStart(2, '0'),
    ].join('-')
    const row = byDay.get(key)
    const ms = row?.activeMs ?? 0
    out.push({
      key,
      stars: row?.stars ?? 0,
      min: Math.floor(ms / 60000),
      pct: Math.min(100, Math.round((ms / 60000 / Math.max(1, deck.dailyMinutes)) * 100)),
      title: fmtDate(date, { month: 'short', day: 'numeric' }),
    })
  }
  return out
})

function close(e: MouseEvent) {
  const t = e.target as HTMLElement | null
  if (!t?.closest('[data-stars]')) open.value = false
}
watch(open, (o) => {
  if (o) document.addEventListener('click', close, { capture: true })
  else document.removeEventListener('click', close, { capture: true })
})
watch(() => route.fullPath, () => (open.value = false))
onUnmounted(() => document.removeEventListener('click', close, { capture: true }))
</script>

<template>
  <div class="relative" data-stars>
    <button
      type="button"
      class="flex h-9 cursor-pointer items-center gap-1.5 rounded-full border border-tint-cream-edge bg-tint-cream px-3 text-sm font-semibold tabular-nums transition-colors hover:bg-tint-blush focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
      :aria-expanded="open"
      :aria-label="$t('today.stars.chip', { n: deck.starsToday, total: deck.starsTotal })"
      :title="$t('today.stars.chip', { n: deck.starsToday, total: deck.starsTotal })"
      @click="open = !open"
    >
      <StarRow :n="deck.starsToday" :label="$t('today.stars.of', { n: deck.starsToday })" />
    </button>

    <div
      v-if="open"
      class="fixed inset-x-3 top-[calc(3.5rem+env(safe-area-inset-top)+0.5rem)] z-50 flex flex-col sm:absolute sm:inset-x-auto sm:top-full sm:right-0 sm:mt-2 sm:w-80 sm:max-w-[calc(100vw-1.5rem)] sm:flex-col gap-3 rounded-xl border bg-popover p-3.5 text-xs shadow-raised"
    >
      <div class="flex items-center justify-between gap-2">
        <span class="flex items-center gap-2 text-sm font-medium">
          <Star class="size-4" aria-hidden="true" />
          {{ $t('today.stars.total', { n: deck.starsTotal }) }}
        </span>
        <StarRow :n="deck.starsToday" />
      </div>

      <p class="text-muted-foreground">
        <template v-if="deck.starsToday === 0">
          {{ $t('today.stars.none', { n: thresholds[0] }) }}
        </template>
        <template v-else-if="toNext === null">{{ $t('today.stars.all') }}</template>
        <template v-else>{{ $t('today.stars.next', { n: toNext }) }}</template>
      </p>

      <div class="flex flex-col gap-1.5">
        <p class="font-medium">{{ $t('today.stars.recent') }}</p>
        <ul class="flex items-end gap-1" role="list">
          <li
            v-for="b in bars"
            :key="b.key"
            class="flex flex-1 flex-col items-center gap-1"
            :title="$t('today.stars.day', { date: b.title, min: b.min, n: b.stars })"
          >
            <div class="flex h-14 w-full items-end overflow-hidden rounded-sm bg-muted">
              <div
                class="w-full rounded-sm bg-primary"
                :style="{ height: `${b.min > 0 ? Math.max(b.pct, 6) : 0}%` }"
                aria-hidden="true"
              />
            </div>
            <span class="flex items-center gap-px tabular-nums text-[10px] leading-none text-muted-foreground">
              <Star class="size-2.5" :class="b.stars > 0 && 'fill-current text-foreground'" aria-hidden="true" />
              {{ b.stars }}
            </span>
          </li>
        </ul>
      </div>

      <p class="tabular-nums text-muted-foreground">
        {{ $t('today.stars.thresholds', { a: thresholds[0], b: thresholds[1], c: thresholds[2] }) }}
      </p>
    </div>
  </div>
</template>
