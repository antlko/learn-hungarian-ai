<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { Check, X } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { useUiStore } from '@/stores/ui'
import type { ExamQuizQuestion } from '@/types'

/**
 * Culture-exam questions one at a time (ADR-096): Hungarian question, four
 * options, instant feedback with the reason, then a score and the questions
 * missed. A translation toggle shows the Russian of the question and options.
 * Nothing here writes anything; the parent saves the score.
 */
const props = defineProps<{ questions: ExamQuizQuestion[]; disabled?: boolean }>()
const emit = defineEmits<{ finish: [result: { score: number; total: number }] }>()

const { t } = useI18n()
const ui = useUiStore()

const at = ref(0)
const picked = ref<number | null>(null)
const answers = ref<(number | null)[]>([])
const showTr = ref(false)
const finished = ref(false)

watch(
  () => props.questions,
  () => restart(),
)

const q = computed(() => props.questions[at.value])
const total = computed(() => props.questions.length)
const score = computed(() => answers.value.filter((a, i) => a === props.questions[i]?.answer).length)
const missed = computed(() =>
  props.questions
    .map((question, i) => ({ question, picked: answers.value[i] ?? null }))
    .filter((m) => m.picked !== m.question.answer),
)
const explain = (e: ExamQuizQuestion['explain']) => (ui.locale === 'en' && e.en ? e.en : e.ru)

function pick(i: number) {
  if (picked.value !== null || props.disabled) return
  picked.value = i
  answers.value[at.value] = i
}
function next() {
  if (at.value + 1 >= total.value) {
    finished.value = true
    emit('finish', { score: score.value, total: total.value })
    return
  }
  at.value++
  picked.value = null
}
function restart() {
  at.value = 0
  picked.value = null
  answers.value = []
  finished.value = false
}

/** Settle the quiz early (the mock's clock ran out): unanswered questions count as missed. */
function settle() {
  if (finished.value) return
  finished.value = true
  emit('finish', { score: score.value, total: total.value })
}
defineExpose({ settle })

function optionClass(i: number): string {
  if (picked.value === null) return 'hover:bg-accent'
  if (i === q.value?.answer) return 'border-known bg-known/15'
  if (i === picked.value) return 'border-error bg-error/15'
  return 'opacity-70'
}
</script>

<template>
  <div class="flex flex-col gap-3">
    <Card v-if="finished" variant="inset" class="flex flex-col gap-4 p-4" role="status">
      <p class="text-lg font-semibold">{{ t('exam.quiz.result', { score, total }) }}</p>
      <div v-if="missed.length" class="flex flex-col gap-3">
        <h3 class="text-sm font-medium">{{ t('exam.quiz.missed') }}</h3>
        <ul class="flex flex-col gap-3">
          <li v-for="(m, i) in missed" :key="i" class="flex flex-col gap-1 text-sm">
            <p lang="hu" class="font-medium">{{ m.question.q.hu }}</p>
            <p v-if="m.picked !== null" class="text-muted-foreground">
              {{ t('exam.quiz.yourAnswer') }}: <span lang="hu">{{ m.question.options[m.picked]?.hu }}</span>
            </p>
            <p v-else class="text-muted-foreground">{{ t('exam.quiz.unanswered') }}</p>
            <p>
              {{ t('exam.quiz.correctAnswer') }}: <span lang="hu" class="font-medium">{{ m.question.options[m.question.answer]?.hu }}</span>
            </p>
            <p class="text-muted-foreground">{{ explain(m.question.explain) }}</p>
          </li>
        </ul>
      </div>
      <p v-else class="text-sm">{{ t('exam.quiz.perfect') }}</p>
      <div><Button variant="outline" @click="restart">{{ t('exam.quiz.again') }}</Button></div>
    </Card>

    <template v-else-if="q">
      <div class="flex items-center justify-between gap-3">
        <p class="text-xs text-muted-foreground tabular-nums">{{ t('exam.quiz.counter', { n: at + 1, total }) }}</p>
        <label class="flex min-h-11 cursor-pointer items-center gap-2 text-sm">
          <input v-model="showTr" type="checkbox" class="size-4" />{{ t('exam.quiz.translate') }}
        </label>
      </div>
      <Card variant="quiet" class="flex flex-col gap-3 p-4">
        <p lang="hu" class="text-lg font-medium">{{ q.q.hu }}</p>
        <p v-if="showTr" lang="ru" class="text-sm text-muted-foreground">{{ q.q.ru }}</p>
        <ul class="flex flex-col gap-2">
          <li v-for="(o, i) in q.options" :key="i">
            <button
              type="button"
              class="flex min-h-11 w-full cursor-pointer items-start gap-2 rounded-lg border border-border px-3 py-2 text-left text-sm transition-colors focus-visible:outline-2 focus-visible:outline-ring disabled:cursor-default"
              :class="optionClass(i)"
              :disabled="picked !== null || disabled"
              @click="pick(i)"
            >
              <span class="min-w-0 flex-1">
                <span lang="hu">{{ o.hu }}</span>
                <span v-if="showTr && o.ru" lang="ru" class="block text-xs text-muted-foreground">{{ o.ru }}</span>
              </span>
              <Check v-if="picked !== null && i === q.answer" class="mt-0.5 size-4 shrink-0 text-known" aria-hidden="true" />
              <X v-else-if="picked === i" class="mt-0.5 size-4 shrink-0 text-error" aria-hidden="true" />
            </button>
          </li>
        </ul>
        <div v-if="picked !== null" class="flex flex-col gap-1 text-sm" role="status">
          <p class="font-medium">{{ picked === q.answer ? t('exam.quiz.correct') : t('exam.quiz.wrong') }}</p>
          <p class="text-muted-foreground">{{ explain(q.explain) }}</p>
        </div>
      </Card>
      <div v-if="picked !== null">
        <Button class="min-h-11" @click="next">{{ at + 1 >= total ? t('exam.quiz.finish') : t('exam.quiz.next') }}</Button>
      </div>
    </template>
  </div>
</template>
