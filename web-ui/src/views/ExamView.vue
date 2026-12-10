<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { CalendarClock, ChevronDown, Shuffle } from '@lucide/vue'
import { Badge } from '@/components/ui/badge'
import { Card } from '@/components/ui/card'
import { Skeleton } from '@/components/ui/skeleton'
import Note from '@/components/common/Note.vue'
import PageHeader from '@/components/common/PageHeader.vue'
import SegTabs from '@/components/exam/SegTabs.vue'
import { examApi } from '@/api'
import { describeError } from '@/lib/errors'
import { readTrack, storeTrack } from '@/lib/exam'
import { useUiStore } from '@/stores/ui'
import type { ExamOverview, ExamState, ExamTopicSummary, ExamTrack } from '@/types'

/**
 * «Подготовка к экзамену» (docs/UX.md §4b, ADR-096): days left, which tickets
 * are ready, what to repeat today, and a mock ticket. No points, no streak:
 * a plain list the learner works down.
 */
const { t } = useI18n()
const ui = useUiStore()

const data = ref<ExamOverview | null>(null)
const error = ref('')
const track = ref<ExamTrack>(readTrack())
watch(track, storeTrack)

onMounted(async () => {
  try {
    data.value = await examApi.overview()
  } catch (e) {
    error.value = describeError(e)
  }
})

const tracks = computed(() => [
  { key: 'language', label: t('exam.track.language') },
  { key: 'culture', label: t('exam.track.culture') },
])
const current = computed(() => data.value?.[track.value])
const format = computed(() => data.value?.formats[track.value])
const byCode = computed(() => new Map((current.value?.topics ?? []).map((x) => [x.code, x])))
const today = computed(() => (current.value?.today ?? []).map((c) => byCode.value.get(c)).filter((x): x is ExamTopicSummary => !!x))

const STATE_TONE: Record<ExamState, 'neutral' | 'learning' | 'known'> = { new: 'neutral', learning: 'learning', ready: 'known' }
</script>

<template>
  <div class="flex flex-col gap-5">
    <PageHeader :title="t('exam.title')" :subtitle="t('exam.subtitle')" />

    <Note v-if="error" variant="error">{{ error }}</Note>
    <div v-else-if="!data" class="flex flex-col gap-3">
      <Skeleton class="h-20 w-full" />
      <Skeleton class="h-40 w-full" />
    </div>
    <template v-else>
      <!-- Days left: a calm fact, never a pressure bar. -->
      <Card variant="raised" class="flex flex-wrap items-center gap-3 p-4">
        <CalendarClock class="size-6 shrink-0 text-primary" aria-hidden="true" />
        <div class="min-w-0 flex-1">
          <p v-if="data.daysLeft === 0" class="text-lg font-semibold">{{ t('exam.countdown.today') }}</p>
          <p v-else-if="data.daysLeft !== null" class="text-lg font-semibold">{{ t('exam.countdown.days', data.daysLeft) }}</p>
          <p v-else-if="data.past" class="font-medium">{{ t('exam.countdown.past') }}</p>
          <p v-else class="text-sm text-muted-foreground">{{ t('exam.countdown.unset') }}</p>
        </div>
        <RouterLink
          to="/settings"
          class="min-h-11 content-center text-sm text-primary underline-offset-4 hover:underline focus-visible:outline-2 focus-visible:outline-ring"
        >
          {{ data.examDate ? t('exam.countdown.change') : t('exam.countdown.set') }}
        </RouterLink>
      </Card>

      <SegTabs v-model="track" :items="tracks" :label="t('exam.track.label')" />

      <template v-if="current">
        <div class="flex flex-wrap items-center justify-between gap-3">
          <p class="font-medium tabular-nums">{{ t(`exam.summary.${track}`, { ready: current.ready, total: current.total }) }}</p>
          <RouterLink
            :to="{ name: 'exam-mock', params: { track } }"
            class="inline-flex min-h-11 items-center gap-2 rounded-md bg-primary px-5 text-sm font-medium text-primary-foreground hover:bg-primary/90 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
          >
            <Shuffle class="size-4" aria-hidden="true" />{{ t('exam.draw.button') }}
          </RouterLink>
        </div>
        <p class="-mt-3 text-xs text-muted-foreground">{{ t(`exam.draw.hint.${track}`) }}</p>

        <section class="flex flex-col gap-2" :aria-label="t('exam.today.title')">
          <h2 class="text-sm font-semibold">{{ t('exam.today.title') }}</h2>
          <p v-if="!today.length" class="text-sm text-muted-foreground">{{ t('exam.today.empty') }}</p>
          <ul v-else class="flex flex-wrap gap-2">
            <li v-for="x in today" :key="x.code">
              <RouterLink
                :to="{ name: 'exam-topic', params: { track, code: x.code } }"
                class="inline-flex min-h-11 items-center rounded-full border border-border px-4 text-sm hover:bg-accent focus-visible:outline-2 focus-visible:outline-ring"
              >
                {{ x.title[ui.locale] }}
              </RouterLink>
            </li>
          </ul>
          <p class="text-xs text-muted-foreground">{{ t('exam.today.hint') }}</p>
        </section>

        <section class="flex flex-col gap-2" :aria-label="t(`exam.topics.${track}`)">
          <h2 class="text-sm font-semibold">{{ t(`exam.topics.${track}`) }}</h2>
          <ul class="grid grid-cols-1 gap-2 sm:grid-cols-2">
            <li v-for="x in current.topics" :key="x.code">
              <RouterLink
                :to="{ name: 'exam-topic', params: { track, code: x.code } }"
                class="block rounded-xl focus-visible:outline-2 focus-visible:outline-ring"
              >
                <Card variant="default" interactive class="flex h-full flex-col gap-1 p-3">
                  <div class="flex items-start justify-between gap-2">
                    <span class="font-medium">{{ x.title[ui.locale] }}</span>
                    <Badge :tone="STATE_TONE[x.progress.state]">{{ t(`exam.state.${x.progress.state}`) }}</Badge>
                  </div>
                  <span v-if="x.title.hu" lang="hu" class="text-xs text-muted-foreground">{{ x.title.hu }}</span>
                  <span
                    v-if="track === 'culture' && x.progress.quizBest !== null && x.progress.quizTotal !== null"
                    class="text-xs text-muted-foreground tabular-nums"
                  >
                    {{ t('exam.quizBest', { best: x.progress.quizBest, total: x.progress.quizTotal }) }}
                  </span>
                </Card>
              </RouterLink>
            </li>
          </ul>
        </section>
      </template>

      <details v-if="format" class="group rounded-xl border border-border-subtle p-3">
        <summary class="flex min-h-11 cursor-pointer list-none items-center justify-between gap-2 font-medium focus-visible:outline-2 focus-visible:outline-ring">
          {{ t('exam.format.title') }}
          <ChevronDown class="size-4 transition-transform group-open:rotate-180" aria-hidden="true" />
        </summary>
        <div class="flex flex-col gap-3 pt-2 text-sm">
          <ul class="flex flex-col gap-2">
            <li v-for="(p, i) in format.points" :key="i" class="flex flex-wrap items-baseline gap-x-2">
              <span>{{ p[ui.locale] }}</span>
              <Badge v-if="!p.verified" tone="uncertain">{{ t('exam.format.unverified') }}</Badge>
            </li>
          </ul>
          <p class="text-muted-foreground">{{ format.note[ui.locale] }}</p>
          <ul class="flex flex-col gap-1">
            <li v-for="l in format.links" :key="l.url">
              <a :href="l.url" target="_blank" rel="noopener noreferrer" class="text-primary underline underline-offset-4">{{ l.label }}</a>
            </li>
          </ul>
        </div>
      </details>

      <p class="text-xs text-muted-foreground">{{ t(`exam.honesty.${track}`) }}</p>
    </template>
  </div>
</template>
