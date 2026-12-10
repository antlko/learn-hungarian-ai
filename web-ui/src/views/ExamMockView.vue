<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { Skeleton } from '@/components/ui/skeleton'
import BackButton from '@/components/common/BackButton.vue'
import Note from '@/components/common/Note.vue'
import CultureQuiz from '@/components/exam/CultureQuiz.vue'
import SpeakButton from '@/components/common/SpeakButton.vue'
import { examApi } from '@/api'
import { describeError } from '@/lib/errors'
import { clock, readLevel, shuffled } from '@/lib/exam'
import { useUiStore } from '@/stores/ui'
import type { ExamLanguageTopic, ExamLevel, ExamMockQuestion, ExamQuestion, ExamTrack } from '@/types'

/**
 * A mock ticket (docs/UX.md §4b, ADR-096). Language: a random topic, three
 * questions of the chosen level, two minutes to prepare, three to speak, then
 * the outline to check yourself against. Culture: twelve questions, two from
 * each topic, against a clock. Both timings are a guide, said so on screen; the
 * clock never ends the attempt for the learner.
 */
const PREP_SECONDS = 120
const SPEAK_SECONDS = 180
const CULTURE_SECONDS = 3600
const QUESTIONS = 3

const { t } = useI18n()
const route = useRoute()
const ui = useUiStore()
const track = computed<ExamTrack>(() => (route.params.track === 'culture' ? 'culture' : 'language'))

const error = ref('')
const loading = ref(true)

// language
type Phase = 'draw' | 'prepare' | 'speak' | 'check'
const topic = ref<ExamLanguageTopic | null>(null)
const level = ref<ExamLevel>(readLevel())
const picked = ref<ExamQuestion[]>([])
const phase = ref<Phase>('draw')

// culture
const mock = ref<ExamMockQuestion[]>([])
const quiz = ref<InstanceType<typeof CultureQuiz> | null>(null)
const cultureDone = ref(false)

// the clock: a deadline, not a counter, so a throttled tab does not lose time
const remaining = ref(0)
const running = ref(false)
const timeUp = computed(() => running.value && remaining.value <= 0)
let deadline = 0
let timer: ReturnType<typeof setInterval> | undefined

function startClock(seconds: number) {
  stopClock()
  deadline = Date.now() + seconds * 1000
  remaining.value = seconds
  running.value = true
  timer = setInterval(() => {
    remaining.value = Math.max(0, Math.round((deadline - Date.now()) / 1000))
  }, 500)
}
function stopClock() {
  if (timer) clearInterval(timer)
  timer = undefined
  running.value = false
}
onBeforeUnmount(stopClock)

async function drawLanguage() {
  stopClock()
  error.value = ''
  loading.value = true
  try {
    const overview = await examApi.overview()
    const codes = overview.language.topics.map((x) => x.code)
    const code = codes[Math.floor(Math.random() * codes.length)]!
    topic.value = (await examApi.language(code)).topic
    level.value = readLevel()
    picked.value = shuffled(topic.value.questions.filter((q) => q.level === level.value)).slice(0, QUESTIONS)
    phase.value = 'draw'
  } catch (e) {
    error.value = describeError(e)
  } finally {
    loading.value = false
  }
}

async function drawCulture() {
  stopClock()
  error.value = ''
  loading.value = true
  cultureDone.value = false
  try {
    mock.value = await examApi.cultureMock()
    startClock(CULTURE_SECONDS)
  } catch (e) {
    error.value = describeError(e)
  } finally {
    loading.value = false
  }
}

function begin(next: Phase, seconds?: number) {
  phase.value = next
  if (seconds) startClock(seconds)
  else stopClock()
}
function finishLanguage() {
  begin('check')
  if (topic.value) void examApi.mark('language', topic.value.code, { rehearsed: true }).catch(() => undefined)
}

function onCultureFinish() {
  stopClock()
  cultureDone.value = true
}

const draw = () => (track.value === 'culture' ? drawCulture() : drawLanguage())
const outline = computed(() => topic.value?.answers.find((a) => a.level === level.value)?.outline ?? [])
const quizQuestions = computed(() => mock.value.map((m) => m.quiz))

onMounted(draw)
</script>

<template>
  <div class="flex flex-col gap-4">
    <BackButton fallback="/exam" />
    <h1 class="page-title">{{ t('exam.mock.title') }}</h1>
    <Note variant="limit">{{ t(`exam.mock.guide.${track}`) }}</Note>
    <Note v-if="error" variant="error">{{ error }}</Note>
    <div v-else-if="loading" class="flex flex-col gap-3">
      <Skeleton class="h-24 w-full" />
      <Skeleton class="h-24 w-full" />
    </div>

    <!-- Culture: one quiz against a clock -->
    <template v-else-if="track === 'culture'">
      <div class="flex items-center justify-between gap-3">
        <p class="text-sm text-muted-foreground">{{ t('exam.mock.cultureIntro') }}</p>
        <p
          class="text-lg font-semibold tabular-nums"
          :class="timeUp ? 'text-error' : ''"
          role="timer"
          :aria-label="t('exam.mock.timeLeft')"
        >
          {{ cultureDone ? '' : clock(remaining) }}
        </p>
      </div>
      <p v-if="timeUp && !cultureDone" class="text-sm text-error" role="status">{{ t('exam.mock.timeUp') }}</p>
      <CultureQuiz ref="quiz" :questions="quizQuestions" @finish="onCultureFinish" />
      <div class="flex flex-wrap gap-2">
        <Button v-if="!cultureDone" variant="outline" @click="quiz?.settle()">{{ t('exam.mock.endNow') }}</Button>
        <Button variant="outline" @click="drawCulture">{{ t('exam.mock.another') }}</Button>
      </div>
    </template>

    <!-- Language: draw → prepare → speak → check -->
    <template v-else-if="topic">
      <Card variant="raised" class="flex flex-col gap-1 p-4">
        <p class="text-xs text-muted-foreground">{{ t('exam.mock.topic') }} · {{ level }}</p>
        <p class="text-lg font-semibold">{{ topic.title[ui.locale] }}</p>
        <p lang="hu" class="text-sm text-muted-foreground">{{ topic.title.hu }}</p>
      </Card>

      <Card variant="quiet" class="flex flex-col gap-3 p-4">
        <h2 class="text-sm font-semibold">{{ t('exam.mock.questions') }}</h2>
        <ol class="flex flex-col gap-2">
          <li v-for="(q, i) in picked" :key="q.hu" class="flex items-start gap-2">
            <span class="w-5 shrink-0 text-xs text-muted-foreground tabular-nums">{{ i + 1 }}</span>
            <div class="min-w-0 flex-1">
              <p lang="hu" class="font-medium">{{ q.hu }}</p>
              <p v-if="phase === 'check'" lang="ru" class="text-sm text-muted-foreground">{{ q.ru }}</p>
            </div>
            <SpeakButton :text="q.hu" />
          </li>
        </ol>
      </Card>

      <div v-if="phase !== 'draw' && phase !== 'check'" class="flex items-center justify-between gap-3">
        <p class="text-sm font-medium">{{ t(phase === 'prepare' ? 'exam.mock.prepare' : 'exam.mock.speak') }}</p>
        <p class="text-lg font-semibold tabular-nums" :class="timeUp ? 'text-error' : ''" role="timer" :aria-label="t('exam.mock.timeLeft')">
          {{ clock(remaining) }}
        </p>
      </div>
      <p v-if="timeUp" class="text-sm text-error" role="status">{{ t('exam.mock.timeUp') }}</p>

      <Card v-if="phase === 'check'" variant="inset" class="flex flex-col gap-2 p-4">
        <h2 class="text-sm font-semibold">{{ t('exam.mock.outline') }}</h2>
        <p class="text-sm text-muted-foreground">{{ t('exam.mock.selfCheck') }}</p>
        <ol class="flex flex-col gap-1 text-sm">
          <li v-for="(o, i) in outline" :key="i" class="flex gap-2">
            <span class="w-5 shrink-0 text-xs text-muted-foreground tabular-nums">{{ i + 1 }}</span>
            <span lang="hu" class="font-medium">{{ o.hu }}</span>
            <span lang="ru" class="text-muted-foreground">— {{ o.ru }}</span>
          </li>
        </ol>
      </Card>

      <div class="flex flex-wrap gap-2">
        <Button v-if="phase === 'draw'" class="min-h-11" @click="begin('prepare', PREP_SECONDS)">{{ t('exam.mock.startPrepare') }}</Button>
        <Button v-else-if="phase === 'prepare'" class="min-h-11" @click="begin('speak', SPEAK_SECONDS)">{{ t('exam.mock.toSpeak') }}</Button>
        <Button v-else-if="phase === 'speak'" class="min-h-11" @click="finishLanguage">{{ t('exam.mock.finish') }}</Button>
        <Button v-if="phase === 'check'" class="min-h-11" variant="outline" @click="begin('prepare', PREP_SECONDS)">{{ t('exam.mock.retry') }}</Button>
        <Button variant="outline" class="min-h-11" @click="drawLanguage">{{ t('exam.mock.another') }}</Button>
      </div>
    </template>
  </div>
</template>
