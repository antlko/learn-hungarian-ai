<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { ChevronLeft, ChevronRight } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import { intlLocale, monthGrid, parseYmd, todayYmd } from '@/lib/classes'
import { useUiStore } from '@/stores/ui'
import type { ClassSession } from '@/types'

/**
 * A small month grid, Monday first (docs/UX.md §7b). Each day is one button: on
 * a phone it shows dots, from sm up it shows a chip per class with its start
 * time. Names of months and weekdays come from Intl in the UI locale.
 */
const props = defineProps<{ anchor: string; selected: string; items: ClassSession[] }>()
const emit = defineEmits<{ select: [date: string]; prev: []; next: []; today: [] }>()
const { t } = useI18n()
const ui = useUiStore()

const today = todayYmd()
const days = computed(() => monthGrid(props.anchor))
const month = computed(() => parseYmd(props.anchor).getMonth())
const loc = computed(() => intlLocale(ui.locale))

const title = computed(() => {
  const s = new Intl.DateTimeFormat(loc.value, { month: 'long', year: 'numeric' }).format(parseYmd(props.anchor))
  return s.charAt(0).toUpperCase() + s.slice(1)
})
const weekdays = computed(() => {
  const f = new Intl.DateTimeFormat(loc.value, { weekday: 'short' })
  // 2024-01-01 is a Monday.
  return Array.from({ length: 7 }, (_, i) => f.format(new Date(2024, 0, 1 + i)))
})
const longDay = (d: string) =>
  new Intl.DateTimeFormat(loc.value, { weekday: 'long', day: 'numeric', month: 'long' }).format(parseYmd(d))

const byDay = computed(() => {
  const m = new Map<string, ClassSession[]>()
  for (const c of props.items) {
    const l = m.get(c.date)
    if (l) l.push(c)
    else m.set(c.date, [c])
  }
  return m
})

// Colour = kind (teal individual, paprika group, sage solo); a held class is
// a solid fill, a planned one a tint, so status stays readable too.
const KIND_TINT: Record<string, string> = {
  individual: 'bg-primary/10 text-primary',
  group: 'bg-paprika/15 text-paprika',
  self: 'bg-known/15 text-known',
}
const KIND_SOLID: Record<string, string> = {
  individual: 'bg-primary text-primary-foreground',
  group: 'bg-paprika text-background',
  self: 'bg-known text-background',
}
const KIND_DOT: Record<string, string> = { individual: 'bg-primary', group: 'bg-paprika', self: 'bg-known' }
function chipClass(c: ClassSession) {
  return (c.status === 'held' ? KIND_SOLID : KIND_TINT)[c.kind] ?? KIND_TINT.individual
}
function dotClass(c: ClassSession) {
  return KIND_DOT[c.kind] ?? KIND_DOT.individual
}
function label(d: string) {
  const n = byDay.value.get(d)?.length ?? 0
  return n ? `${longDay(d)}: ${t('classes.countOnDay', n)}` : longDay(d)
}
</script>

<template>
  <section :aria-label="t('classes.calendar')" class="flex flex-col gap-3">
    <div class="flex items-center justify-between gap-2">
      <h2 class="text-lg font-semibold" aria-live="polite">{{ title }}</h2>
      <div class="flex items-center gap-1">
        <Button variant="outline" size="sm" @click="emit('today')">{{ t('classes.today') }}</Button>
        <Button variant="ghost" size="icon" :aria-label="t('classes.prevMonth')" @click="emit('prev')">
          <ChevronLeft class="size-5" aria-hidden="true" />
        </Button>
        <Button variant="ghost" size="icon" :aria-label="t('classes.nextMonth')" @click="emit('next')">
          <ChevronRight class="size-5" aria-hidden="true" />
        </Button>
      </div>
    </div>

    <div class="grid grid-cols-7 gap-px overflow-hidden rounded-xl border border-border bg-border">
      <div
        v-for="w in weekdays"
        :key="w"
        class="bg-card px-1 py-1.5 text-center text-xs font-medium text-muted-foreground"
      >
        {{ w }}
      </div>
      <button
        v-for="d in days"
        :key="d"
        type="button"
        :aria-label="label(d)"
        :aria-pressed="d === selected"
        class="flex min-h-14 cursor-pointer flex-col items-stretch gap-1 bg-card p-1 text-left transition-colors hover:bg-accent focus-visible:relative focus-visible:outline-2 focus-visible:outline-ring sm:min-h-24 sm:p-1.5"
        :class="[
          parseYmd(d).getMonth() !== month ? 'text-muted-foreground/60' : '',
          d === selected ? 'ring-2 ring-inset ring-primary' : '',
        ]"
        @click="emit('select', d)"
      >
        <span
          class="inline-flex size-6 items-center justify-center self-start rounded-full text-xs tabular-nums sm:self-auto sm:text-sm"
          :class="d === today ? 'bg-primary font-semibold text-primary-foreground' : ''"
        >
          {{ parseYmd(d).getDate() }}
        </span>
        <template v-if="byDay.get(d)">
          <span class="flex flex-wrap gap-0.5 sm:hidden" aria-hidden="true">
            <span v-for="c in byDay.get(d)!.slice(0, 4)" :key="c.id" class="size-1.5 rounded-full" :class="dotClass(c)" />
          </span>
          <span class="hidden flex-col gap-0.5 sm:flex" aria-hidden="true">
            <span
              v-for="c in byDay.get(d)!.slice(0, 3)"
              :key="c.id"
              class="truncate rounded px-1 text-xs tabular-nums"
              :class="chipClass(c)"
            >
              {{ c.startTime }}
            </span>
            <span v-if="byDay.get(d)!.length > 3" class="px-1 text-xs text-muted-foreground">
              +{{ byDay.get(d)!.length - 3 }}
            </span>
          </span>
        </template>
      </button>
    </div>
  </section>
</template>
