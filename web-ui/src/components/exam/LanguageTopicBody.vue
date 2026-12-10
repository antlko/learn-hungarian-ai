<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import AnswerLadder from '@/components/exam/AnswerLadder.vue'
import FlipCards, { type FlipCard } from '@/components/exam/FlipCards.vue'
import QuestionDrill from '@/components/exam/QuestionDrill.vue'
import SegTabs from '@/components/exam/SegTabs.vue'
import SpeakButton from '@/components/common/SpeakButton.vue'
import { Card } from '@/components/ui/card'
import { readLevel, storeLevel } from '@/lib/exam'
import { useUiStore } from '@/stores/ui'
import type { ExamLanguageTopic, ExamLevel } from '@/types'

/** One oral-exam ticket (ADR-096): answer ladder, questions, words, phrases, tips. */
const props = defineProps<{ topic: ExamLanguageTopic; step: number }>()
const emit = defineEmits<{ step: [n: number] }>()

const { t } = useI18n()
const ui = useUiStore()

const level = ref<ExamLevel>(readLevel())
const tab = ref('answer')

const tabs = computed(() => [
  { key: 'answer', label: t('exam.tabs.answer') },
  { key: 'questions', label: t('exam.tabs.questions') },
  { key: 'words', label: t('exam.tabs.words') },
  { key: 'phrases', label: t('exam.tabs.phrases') },
  { key: 'tips', label: t('exam.tabs.tips') },
])
const levels = [
  { key: 'B1', label: 'B1' },
  { key: 'B2', label: 'B2' },
]
const answer = computed(() => props.topic.answers.find((a) => a.level === level.value) ?? props.topic.answers[0]!)
const questions = computed(() => props.topic.questions.filter((q) => q.level === level.value))
const cards = computed<FlipCard[]>(() =>
  props.topic.vocab
    .filter((v) => level.value === 'B2' || v.level === 'B1')
    .map((v) => ({ hu: v.hu, tr: ui.locale === 'en' ? v.en : v.ru, ex: v.ex, exTr: v.exRu })),
)
const tips = computed(() => (ui.locale === 'en' ? props.topic.tips.en : props.topic.tips.ru))

function setLevel(v: string) {
  level.value = v === 'B1' ? 'B1' : 'B2'
  storeLevel(level.value)
}
</script>

<template>
  <div class="flex flex-col gap-4">
    <div class="flex flex-wrap items-center gap-3">
      <SegTabs
        class="min-w-0 flex-1"
        :model-value="level"
        :items="levels"
        :label="t('exam.level.label')"
        @update:model-value="setLevel"
      />
    </div>
    <SegTabs v-model="tab" :items="tabs" :label="t('exam.tabs.label')" />

    <AnswerLadder
      v-if="tab === 'answer'"
      :key="level"
      :answer="answer"
      :step="step"
      @step="(n) => emit('step', n)"
    />
    <QuestionDrill v-else-if="tab === 'questions'" :key="level" :questions="questions" :outline="answer.outline" />
    <template v-else-if="tab === 'words'">
      <p v-if="level === 'B1'" class="text-xs text-muted-foreground">{{ t('exam.cards.b1Only') }}</p>
      <FlipCards :cards="cards" :tr-lang="ui.locale" />
    </template>
    <ul v-else-if="tab === 'phrases'" class="flex flex-col gap-2">
      <li v-for="p in topic.phrases" :key="p.hu">
        <Card variant="quiet" class="flex items-start gap-1 p-3">
          <div class="min-w-0 flex-1">
            <p lang="hu" class="font-medium">{{ p.hu }}</p>
            <p lang="ru" class="text-sm text-muted-foreground">{{ p.ru }}</p>
          </div>
          <SpeakButton :text="p.hu" />
        </Card>
      </li>
    </ul>
    <ul v-else class="flex list-disc flex-col gap-2 pl-5 text-sm">
      <li v-for="(tip, i) in tips" :key="i">{{ tip }}</li>
    </ul>
  </div>
</template>
