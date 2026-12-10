<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { toast } from 'vue-sonner'
import BackButton from '@/components/common/BackButton.vue'
import Note from '@/components/common/Note.vue'
import CultureTopicBody from '@/components/exam/CultureTopicBody.vue'
import LanguageTopicBody from '@/components/exam/LanguageTopicBody.vue'
import { examApi } from '@/api'
import { describeError } from '@/lib/errors'
import { useUiStore } from '@/stores/ui'
import type { ExamCultureTopic, ExamLanguageTopic, ExamProgress, ExamProgressPatch, ExamTrack } from '@/types'

/**
 * One exam ticket (docs/UX.md §4b, ADR-096). The learner's marks — «Учу» /
 * «Готов», the ladder step, the best quiz score, the last rehearsal — go to the
 * server; nothing here makes a card.
 */
const { t } = useI18n()
const route = useRoute()
const ui = useUiStore()

const track = computed<ExamTrack>(() => (route.params.track === 'culture' ? 'culture' : 'language'))
const code = computed(() => String(route.params.code ?? ''))

const lang = ref<ExamLanguageTopic | null>(null)
const culture = ref<ExamCultureTopic | null>(null)
const progress = ref<ExamProgress | null>(null)
const error = ref('')

const topic = computed(() => lang.value ?? culture.value)
const title = computed(() => (topic.value ? topic.value.title[ui.locale] : ''))
const intro = computed(() => {
  if (lang.value) return lang.value.hint[ui.locale]
  return culture.value ? culture.value.summary[ui.locale] : ''
})

async function load() {
  lang.value = culture.value = progress.value = null
  error.value = ''
  try {
    if (track.value === 'language') {
      const r = await examApi.language(code.value)
      lang.value = r.topic
      progress.value = r.progress
    } else {
      const r = await examApi.culture(code.value)
      culture.value = r.topic
      progress.value = r.progress
    }
  } catch (e) {
    error.value = describeError(e)
    return
  }
  // Opening a ticket is not a rehearsal: a ladder step or a finished quiz is (below).
}

async function save(patch: ExamProgressPatch, report = true) {
  try {
    progress.value = await examApi.mark(track.value, code.value, patch)
  } catch (e) {
    if (report) toast.error(describeError(e))
  }
}

function setState(state: 'learning' | 'ready') {
  void save({ state })
}

onMounted(load)
watch(() => [route.params.track, route.params.code], load)
</script>

<template>
  <div class="flex flex-col gap-4">
    <BackButton fallback="/exam" />
    <Note v-if="error" variant="error">{{ error }}</Note>
    <div v-else-if="!topic" class="flex flex-col gap-3">
      <Skeleton class="h-10 w-2/3" />
      <Skeleton class="h-40 w-full" />
    </div>
    <template v-else>
      <header class="flex flex-col gap-2">
        <div class="flex flex-wrap items-end justify-between gap-x-6 gap-y-2">
          <div class="flex min-w-0 flex-col gap-1">
            <h1 class="page-title">{{ title }}</h1>
            <p v-if="topic.title.hu" lang="hu" class="text-sm text-muted-foreground">{{ topic.title.hu }}</p>
          </div>
          <div v-if="progress" class="flex gap-2" role="group" :aria-label="t('exam.mark.label')">
            <Button
              :variant="progress.state !== 'ready' ? 'default' : 'outline'"
              class="min-h-11"
              :aria-pressed="progress.state !== 'ready'"
              @click="setState('learning')"
            >
              {{ t('exam.mark.learning') }}
            </Button>
            <Button
              :variant="progress.state === 'ready' ? 'default' : 'outline'"
              class="min-h-11"
              :aria-pressed="progress.state === 'ready'"
              @click="setState('ready')"
            >
              {{ t('exam.mark.ready') }}
            </Button>
          </div>
        </div>
        <p class="text-sm text-muted-foreground">{{ intro }}</p>
        <p v-if="progress?.quizBest !== null && progress?.quizTotal != null" class="text-xs text-muted-foreground tabular-nums">
          {{ t('exam.quizBest', { best: progress?.quizBest, total: progress?.quizTotal }) }}
        </p>
      </header>

      <LanguageTopicBody
        v-if="lang"
        :topic="lang"
        :step="progress?.step ?? 1"
        @step="(n) => save({ step: n, rehearsed: true })"
      />
      <CultureTopicBody
        v-else-if="culture"
        :topic="culture"
        @quiz="(r) => save({ quizBest: r.score, quizTotal: r.total, rehearsed: true })"
      />
    </template>
  </div>
</template>
