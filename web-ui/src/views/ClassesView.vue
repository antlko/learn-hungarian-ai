<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { CalendarDays, Plus } from '@lucide/vue'
import AddClassDialog from '@/components/classes/AddClassDialog.vue'
import ClassCalendar from '@/components/classes/ClassCalendar.vue'
import ClassDetail from '@/components/classes/ClassDetail.vue'
import EmptyState from '@/components/common/EmptyState.vue'
import Note from '@/components/common/Note.vue'
import PageHeader from '@/components/common/PageHeader.vue'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { Skeleton } from '@/components/ui/skeleton'
import { classesApi } from '@/api'
import {
  addDays,
  formatMinutes,
  intlLocale,
  isPast,
  monthGrid,
  parseYmd,
  shiftMonth,
  todayYmd,
} from '@/lib/classes'
import { describeError } from '@/lib/errors'
import { useUiStore } from '@/stores/ui'
import type { ClassSession, ClassStatus } from '@/types'

/**
 * «Занятия» (docs/UX.md §7b): a month calendar of live lessons with a teacher,
 * their real length and the learner's own notes. Hours here are the learner's
 * word, entered by hand — they never feed the streak or the stars.
 */
const { t } = useI18n()
const ui = useUiStore()

const today = todayYmd()
const anchor = ref(shiftMonth(today, 0))
const selected = ref(today)
const items = ref<ClassSession[] | null>(null)
const upcoming = ref<ClassSession[]>([])
const error = ref('')
const adding = ref(false)
const openId = ref<number | null>(null)
const editing = ref<ClassSession | null>(null)

const loc = computed(() => intlLocale(ui.locale))
const fmt = (n: number) => formatMinutes(n, t('classes.hourShort'), t('classes.min'))

let monthSeq = 0
async function loadMonth() {
  const seq = ++monthSeq
  const grid = monthGrid(anchor.value)
  try {
    const r = await classesApi.list(grid[0], grid[grid.length - 1])
    if (seq !== monthSeq) return // a newer month was asked for meanwhile
    items.value = r.items
    error.value = ''
  } catch (e) {
    if (seq !== monthSeq) return
    error.value = describeError(e)
    items.value ??= []
  }
}
let upSeq = 0
async function loadUpcoming() {
  const seq = ++upSeq
  try {
    const r = await classesApi.list(today, addDays(today, 60))
    if (seq === upSeq) upcoming.value = r.items
  } catch {
    // The calendar already reports the failure; the list below it is a convenience.
    if (seq === upSeq) upcoming.value = []
  }
}
onMounted(() => {
  void loadMonth()
  void loadUpcoming()
})
watch(anchor, () => void loadMonth())

function go(delta: number) {
  anchor.value = shiftMonth(anchor.value, delta)
  selected.value = anchor.value
}
function goToday() {
  anchor.value = shiftMonth(today, 0)
  selected.value = today
}
function select(d: string) {
  selected.value = d
  const m = shiftMonth(d, 0)
  if (m !== anchor.value) anchor.value = m
}

const monthPrefix = computed(() => anchor.value.slice(0, 7))
const inMonth = computed(() => (items.value ?? []).filter((c) => c.date.startsWith(monthPrefix.value)))
const totals = computed(() => {
  const held = inMonth.value.filter((c) => c.status === 'held')
  return {
    heldCount: held.length,
    heldMin: held.reduce((a, c) => a + c.effectiveMin, 0),
    plannedMin: inMonth.value.filter((c) => c.status === 'planned').reduce((a, c) => a + c.effectiveMin, 0),
  }
})
const dayItems = computed(() => (items.value ?? []).filter((c) => c.date === selected.value))
const upcomingList = computed(() => upcoming.value.filter((c) => c.status === 'planned').slice(0, 6))
const opened = computed(
  () =>
    (items.value ?? []).find((c) => c.id === openId.value) ??
    upcoming.value.find((c) => c.id === openId.value) ??
    null,
)

const selectedLabel = computed(() =>
  new Intl.DateTimeFormat(loc.value, { weekday: 'long', day: 'numeric', month: 'long' }).format(parseYmd(selected.value)),
)
const shortDay = (d: string) =>
  new Intl.DateTimeFormat(loc.value, { weekday: 'short', day: 'numeric', month: 'short' }).format(parseYmd(d))

function replace(list: ClassSession[], c: ClassSession): ClassSession[] {
  return list.map((x) => (x.id === c.id ? c : x))
}
function onUpdated(c: ClassSession) {
  items.value = replace(items.value ?? [], c)
  upcoming.value = replace(upcoming.value, c)
}
function onDeleted(id: number) {
  openId.value = null
  items.value = (items.value ?? []).filter((c) => c.id !== id)
  upcoming.value = upcoming.value.filter((c) => c.id !== id)
}
function startEdit() {
  editing.value = opened.value
  openId.value = null
}
async function onSaved(c: ClassSession) {
  editing.value = null
  select(c.date)
  await Promise.all([loadMonth(), loadUpcoming()])
  openId.value = c.id
}
function cancelEdit() {
  openId.value = editing.value?.id ?? null
  editing.value = null
}
async function onCreated(c: ClassSession) {
  adding.value = false
  select(c.date)
  await Promise.all([loadMonth(), loadUpcoming()])
  openId.value = c.id
}

const quickBusy = ref<number | null>(null)
async function quickStatus(c: ClassSession, s: ClassStatus) {
  quickBusy.value = c.id
  try {
    onUpdated(await classesApi.patch(c.id, { status: s }))
    error.value = ''
  } catch (e) {
    error.value = describeError(e)
  } finally {
    quickBusy.value = null
  }
}
const statusTone = (s: ClassStatus) => (s === 'held' ? 'known' : s === 'skipped' ? 'neutral' : 'outline')
</script>

<template>
  <div class="flex flex-col gap-6">
    <PageHeader :title="t('classes.title')" :subtitle="t('classes.subtitle')">
      <template #actions>
        <Button @click="adding = true"><Plus class="size-4" aria-hidden="true" />{{ t('classes.add') }}</Button>
      </template>
    </PageHeader>

    <Note v-if="error" variant="error">{{ error }}</Note>

    <div v-if="!items" class="flex flex-col gap-3">
      <Skeleton class="h-10 w-full" />
      <Skeleton class="h-72 w-full" />
    </div>

    <template v-else>
      <dl class="grid grid-cols-3 gap-3 text-center sm:text-left" :aria-label="t('classes.totals')">
        <div class="rounded-xl border border-border bg-card p-3">
          <dt class="text-xs text-muted-foreground">{{ t('classes.heldCount') }}</dt>
          <dd class="text-lg font-semibold tabular-nums">{{ totals.heldCount }}</dd>
        </div>
        <div class="rounded-xl border border-border bg-card p-3">
          <dt class="text-xs text-muted-foreground">{{ t('classes.heldTime') }}</dt>
          <dd class="text-lg font-semibold tabular-nums">{{ fmt(totals.heldMin) }}</dd>
        </div>
        <div class="rounded-xl border border-border bg-card p-3">
          <dt class="text-xs text-muted-foreground">{{ t('classes.plannedTime') }}</dt>
          <dd class="text-lg font-semibold tabular-nums">{{ fmt(totals.plannedMin) }}</dd>
        </div>
      </dl>

      <ClassCalendar
        :anchor="anchor"
        :selected="selected"
        :items="items"
        @select="select"
        @prev="go(-1)"
        @next="go(1)"
        @today="goToday"
      />

      <section class="flex flex-col gap-3" :aria-label="selectedLabel">
        <h2 class="text-base font-semibold">{{ selectedLabel }}</h2>
        <EmptyState
          v-if="!dayItems.length && !upcomingList.length && !inMonth.length"
          :icon="CalendarDays"
          :title="t('classes.emptyTitle')"
          :body="t('classes.emptyBody')"
        >
          <Button @click="adding = true"><Plus class="size-4" aria-hidden="true" />{{ t('classes.add') }}</Button>
        </EmptyState>
        <p v-else-if="!dayItems.length" class="text-sm text-muted-foreground">{{ t('classes.dayEmpty') }}</p>
        <ul v-else class="flex flex-col gap-2">
          <li v-for="c in dayItems" :key="c.id">
            <Card variant="quiet" class="flex flex-col gap-2 p-3">
              <button
                type="button"
                class="flex w-full cursor-pointer flex-wrap items-baseline justify-between gap-x-3 gap-y-1 rounded-md text-left focus-visible:outline-2 focus-visible:outline-ring"
                @click="openId = c.id"
              >
                <span class="font-medium">
                  <span class="tabular-nums">{{ c.startTime }}</span> · {{ c.title || t('classes.defaultTitle') }}
                </span>
                <span class="flex items-center gap-2 text-xs text-muted-foreground">
                  {{ t(`classes.kind.${c.kind}`) }} · {{ fmt(c.effectiveMin) }}
                  <Badge :tone="statusTone(c.status)">{{ t(`classes.statusName.${c.status}`) }}</Badge>
                </span>
              </button>
              <div
                v-if="c.status === 'planned' && isPast(c.date, c.startTime)"
                class="flex flex-wrap items-center gap-2 border-t border-border pt-2"
              >
                <span class="text-sm text-muted-foreground">{{ t('classes.askHeld') }}</span>
                <Button size="sm" variant="outline" :disabled="quickBusy === c.id" @click="quickStatus(c, 'held')">
                  {{ t('classes.statusName.held') }}
                </Button>
                <Button size="sm" variant="ghost" :disabled="quickBusy === c.id" @click="quickStatus(c, 'skipped')">
                  {{ t('classes.statusName.skipped') }}
                </Button>
              </div>
            </Card>
          </li>
        </ul>
      </section>

      <section v-if="upcomingList.length" class="flex flex-col gap-2" :aria-label="t('classes.upcoming')">
        <h2 class="text-base font-semibold">{{ t('classes.upcoming') }}</h2>
        <ul class="flex flex-col gap-1">
          <li v-for="c in upcomingList" :key="c.id">
            <button
              type="button"
              class="flex min-h-11 w-full cursor-pointer items-center justify-between gap-3 rounded-lg px-3 py-2 text-left hover:bg-accent focus-visible:outline-2 focus-visible:outline-ring"
              @click="openId = c.id"
            >
              <span class="text-sm">
                {{ shortDay(c.date) }}, <span class="tabular-nums">{{ c.startTime }}</span>
                · {{ c.title || t('classes.defaultTitle') }}
              </span>
              <span class="text-xs text-muted-foreground tabular-nums">{{ fmt(c.effectiveMin) }}</span>
            </button>
          </li>
        </ul>
      </section>

      <p class="text-xs text-muted-foreground">{{ t('classes.honest') }}</p>
    </template>

    <AddClassDialog :open="adding" :date="selected" @close="adding = false" @created="onCreated" />
    <AddClassDialog :open="!!editing" :date="selected" :item="editing" @close="cancelEdit" @saved="onSaved" />
    <ClassDetail :item="opened" @close="openId = null" @updated="onUpdated" @deleted="onDeleted" @edit="startEdit" />
  </div>
</template>
