<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import SpeakButton from '@/components/common/SpeakButton.vue'
import type { ExamPair, ExamQuestion } from '@/types'

/**
 * The oral questions one by one (ADR-096): read it, answer aloud, open the
 * outline of the model answer as a hint, mark whether it went. The marks are
 * for this sitting only.
 */
const props = defineProps<{ questions: ExamQuestion[]; outline: ExamPair[] }>()
const { t } = useI18n()

const at = ref(0)
const hints = ref(false)
const showTr = ref(false)
const ok = ref(0)
const finished = ref(false)

watch(
  () => props.questions,
  () => restart(),
)

const q = computed(() => props.questions[at.value])

function mark(good: boolean) {
  if (good) ok.value++
  hints.value = false
  if (at.value + 1 >= props.questions.length) finished.value = true
  else at.value++
}
function restart() {
  at.value = 0
  ok.value = 0
  hints.value = false
  finished.value = false
}
</script>

<template>
  <div class="flex flex-col gap-3">
    <Card v-if="finished" variant="inset" class="flex flex-col items-start gap-3 p-4" role="status">
      <p class="font-medium">{{ t('exam.questions.done', { ok, total: questions.length }) }}</p>
      <Button variant="outline" @click="restart">{{ t('exam.questions.restart') }}</Button>
    </Card>
    <template v-else-if="q">
      <div class="flex items-center justify-between gap-3">
        <p class="text-xs text-muted-foreground tabular-nums">{{ t('exam.questions.counter', { n: at + 1, total: questions.length }) }}</p>
        <label class="flex min-h-11 cursor-pointer items-center gap-2 text-sm">
          <input v-model="showTr" type="checkbox" class="size-4" />{{ t('exam.questions.translate') }}
        </label>
      </div>
      <Card variant="quiet" class="flex flex-col gap-3 p-4">
        <div class="flex items-start gap-1">
          <p lang="hu" class="flex-1 text-lg font-medium">{{ q.hu }}</p>
          <SpeakButton :text="q.hu" />
        </div>
        <p v-if="showTr" lang="ru" class="text-sm text-muted-foreground">{{ q.ru }}</p>
        <p class="text-sm text-muted-foreground">{{ t('exam.questions.think') }}</p>
        <Button v-if="!hints" variant="outline" size="sm" class="self-start" @click="hints = true">
          {{ t('exam.questions.showHints') }}
        </Button>
        <ol v-else class="flex flex-col gap-1 text-sm">
          <li v-for="(o, i) in outline" :key="i" class="flex gap-2">
            <span class="w-5 shrink-0 text-xs text-muted-foreground tabular-nums">{{ i + 1 }}</span>
            <span lang="hu">{{ o.hu }}</span>
            <span v-if="showTr" lang="ru" class="text-muted-foreground">— {{ o.ru }}</span>
          </li>
        </ol>
      </Card>
      <div class="flex flex-wrap gap-2">
        <Button variant="outline" class="min-h-11 flex-1" @click="mark(false)">{{ t('exam.questions.again') }}</Button>
        <Button class="min-h-11 flex-1" @click="mark(true)">{{ t('exam.questions.ok') }}</Button>
      </div>
    </template>
  </div>
</template>
