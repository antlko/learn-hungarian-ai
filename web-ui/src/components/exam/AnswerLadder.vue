<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { ArrowRight, Square, Volume2 } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { hideKeyWords, sentencesOf } from '@/lib/exam'
import { useSpeechStore } from '@/stores/speech'
import { useTtsStore } from '@/stores/tts'
import type { ExamAnswer } from '@/types'

/**
 * The four-step memorising ladder for one model answer (ADR-096):
 * 1 read and listen · 2 some key words hidden · 3 only the outline cues ·
 * 4 from memory. Moving to a step is reported (`step`), so the parent can note
 * the rehearsal; nothing else is stored.
 */
const props = defineProps<{ answer: ExamAnswer; step: number }>()
const emit = defineEmits<{ step: [n: number] }>()

const { t } = useI18n()
const tts = useTtsStore()
const speech = useSpeechStore()

const STEPS = [1, 2, 3, 4] as const
const current = ref(Math.min(4, Math.max(1, props.step || 1)))
const showTr = ref(false)
const revealedAnswer = ref(false)
const revealedPlan = ref(false)
const peeked = ref<Set<number>>(new Set())

const tokens = computed(() => hideKeyWords(props.answer.hu))
const listening = computed(() => tts.status === 'playing')
const canListen = computed(() => tts.piperReady || speech.usable)

// A different level is a different text: start the ladder over for it.
watch(
  () => props.answer.level,
  () => reset(),
)

function reset() {
  tts.stop()
  revealedAnswer.value = false
  revealedPlan.value = false
  peeked.value = new Set()
}

function go(n: number) {
  if (n === current.value) return
  reset()
  current.value = n
  emit('step', n)
}

function peek(i: number) {
  peeked.value = new Set(peeked.value).add(i)
}

async function listen() {
  if (listening.value) {
    tts.stop()
    return
  }
  await tts.load()
  await tts.play(sentencesOf(props.answer.hu).map((text, sentIdx) => ({ sentIdx, text })))
}

onBeforeUnmount(() => tts.stop())
</script>

<template>
  <div class="flex flex-col gap-4">
    <ol class="grid grid-cols-4 gap-1 rounded-full bg-muted p-1" :aria-label="t('exam.ladder.title')">
      <li v-for="n in STEPS" :key="n">
        <button
          type="button"
          class="min-h-11 w-full cursor-pointer rounded-full px-1 text-sm font-medium transition-colors focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
          :class="current === n ? 'bg-card text-foreground shadow-sm' : 'text-muted-foreground hover:text-foreground'"
          :aria-current="current === n ? 'step' : undefined"
          @click="go(n)"
        >
          {{ n }}
        </button>
      </li>
    </ol>

    <div class="flex flex-col gap-1">
      <h3 class="font-medium">{{ t(`exam.ladder.step${current}.title`) }}</h3>
      <p class="text-sm text-muted-foreground">{{ t(`exam.ladder.step${current}.body`) }}</p>
    </div>

    <Card variant="quiet" class="flex flex-col gap-3 p-4">
      <!-- 1: the whole text, with a player -->
      <template v-if="current === 1">
        <div class="flex flex-wrap items-center gap-2">
          <Button variant="outline" size="sm" :disabled="!canListen" :title="canListen ? undefined : t('speech.noVoice')" @click="listen">
            <Square v-if="listening" class="size-4" aria-hidden="true" />
            <Volume2 v-else class="size-4" aria-hidden="true" />
            {{ listening ? t('exam.ladder.stop') : t('exam.ladder.listen') }}
          </Button>
        </div>
        <p lang="hu" class="leading-relaxed whitespace-pre-line">{{ answer.hu }}</p>
        <p v-if="showTr" lang="ru" class="leading-relaxed whitespace-pre-line text-muted-foreground">{{ answer.ru }}</p>
      </template>

      <!-- 2: about every third longer word hidden; tap to peek -->
      <template v-else-if="current === 2">
        <p lang="hu" class="leading-relaxed whitespace-pre-line">
          <template v-for="(tok, i) in tokens" :key="i">
            <button
              v-if="tok.hidden && !peeked.has(i)"
              type="button"
              class="mx-0.5 inline-block min-h-6 min-w-12 cursor-pointer rounded bg-muted px-1 align-baseline text-muted-foreground hover:bg-accent focus-visible:outline-2 focus-visible:outline-ring"
              :aria-label="t('exam.ladder.peek')"
              @click="peek(i)"
            >
              ····
            </button>
            <template v-else>{{ tok.text }}</template>
          </template>
        </p>
        <p v-if="showTr" lang="ru" class="leading-relaxed whitespace-pre-line text-muted-foreground">{{ answer.ru }}</p>
      </template>

      <!-- 3: the outline only -->
      <template v-else-if="current === 3">
        <ol class="flex flex-col gap-2">
          <li v-for="(o, i) in answer.outline" :key="i" class="flex items-baseline gap-2">
            <span class="w-5 shrink-0 text-xs text-muted-foreground tabular-nums">{{ i + 1 }}</span>
            <span class="min-w-0">
              <span lang="hu" class="font-medium">{{ o.hu }}</span>
              <span v-if="showTr" lang="ru" class="block text-sm text-muted-foreground">{{ o.ru }}</span>
            </span>
          </li>
        </ol>
      </template>

      <!-- 4: nothing shown; reveal on demand -->
      <template v-else>
        <p v-if="!revealedAnswer && !revealedPlan" class="py-6 text-center text-muted-foreground">
          {{ t('exam.ladder.fromMemory') }}
        </p>
        <ol v-if="revealedPlan" class="flex flex-col gap-2">
          <li v-for="(o, i) in answer.outline" :key="i" class="flex items-baseline gap-2">
            <span class="w-5 shrink-0 text-xs text-muted-foreground tabular-nums">{{ i + 1 }}</span>
            <span lang="hu" class="font-medium">{{ o.hu }}</span>
          </li>
        </ol>
        <template v-if="revealedAnswer">
          <p lang="hu" class="leading-relaxed whitespace-pre-line">{{ answer.hu }}</p>
          <p v-if="showTr" lang="ru" class="leading-relaxed whitespace-pre-line text-muted-foreground">{{ answer.ru }}</p>
        </template>
        <div class="flex flex-wrap gap-2">
          <Button v-if="!revealedPlan" variant="outline" size="sm" @click="revealedPlan = true">{{ t('exam.ladder.showPlan') }}</Button>
          <Button v-if="!revealedAnswer" variant="outline" size="sm" @click="revealedAnswer = true">{{ t('exam.ladder.showAnswer') }}</Button>
        </div>
      </template>
    </Card>

    <div class="flex flex-wrap items-center justify-between gap-2">
      <label class="flex min-h-11 cursor-pointer items-center gap-2 text-sm">
        <input v-model="showTr" type="checkbox" class="size-4" />{{ t('exam.ladder.translation') }}
      </label>
      <Button v-if="current < 4" class="min-h-11" @click="go(current + 1)">
        {{ t('exam.ladder.next') }}<ArrowRight class="size-4" aria-hidden="true" />
      </Button>
      <Button v-else variant="outline" class="min-h-11" @click="go(1)">{{ t('exam.ladder.restart') }}</Button>
    </div>
  </div>
</template>
