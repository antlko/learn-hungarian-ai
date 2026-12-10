<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import CultureQuiz from '@/components/exam/CultureQuiz.vue'
import FlipCards, { type FlipCard } from '@/components/exam/FlipCards.vue'
import SegTabs from '@/components/exam/SegTabs.vue'
import { Card } from '@/components/ui/card'
import type { ExamCultureTopic } from '@/types'

/** One topic of the cultural knowledge exam (ADR-096): facts, quiz, dates, terms. */
const props = defineProps<{ topic: ExamCultureTopic }>()
const emit = defineEmits<{ quiz: [result: { score: number; total: number }] }>()

const { t } = useI18n()
const tab = ref('facts')
const reverse = ref(false)

const tabs = computed(() => [
  { key: 'facts', label: t('exam.tabs.facts') },
  { key: 'quiz', label: t('exam.tabs.quiz') },
  ...(props.topic.timeline.length ? [{ key: 'timeline', label: t('exam.tabs.timeline') }] : []),
  { key: 'terms', label: t('exam.tabs.terms') },
])
const facts = computed<FlipCard[]>(() => props.topic.facts.map((f) => ({ hu: f.hu, tr: f.ru })))
</script>

<template>
  <div class="flex flex-col gap-4">
    <SegTabs v-model="tab" :items="tabs" :label="t('exam.tabs.label')" />

    <template v-if="tab === 'facts'">
      <label class="flex min-h-11 cursor-pointer items-center gap-2 text-sm">
        <input v-model="reverse" type="checkbox" class="size-4" />{{ t('exam.cards.reverse') }}
      </label>
      <FlipCards :cards="facts" :reverse="reverse" tr-lang="ru" />
      <ul v-if="topic.mnemonics.length" class="flex list-disc flex-col gap-1 pl-5 text-sm text-muted-foreground">
        <li v-for="(m, i) in topic.mnemonics" :key="i" lang="ru">{{ m }}</li>
      </ul>
    </template>
    <CultureQuiz v-else-if="tab === 'quiz'" :questions="topic.quiz" @finish="(r) => emit('quiz', r)" />
    <ol v-else-if="tab === 'timeline'" class="flex flex-col gap-2">
      <li v-for="(e, i) in topic.timeline" :key="i">
        <Card variant="quiet" class="flex gap-3 p-3">
          <span class="w-20 shrink-0 font-semibold tabular-nums">{{ e.year }}</span>
          <span class="min-w-0">
            <span lang="hu" class="block">{{ e.hu }}</span>
            <span lang="ru" class="block text-sm text-muted-foreground">{{ e.ru }}</span>
          </span>
        </Card>
      </li>
    </ol>
    <ul v-else class="flex flex-col gap-2">
      <li v-for="(x, i) in topic.terms" :key="i">
        <Card variant="quiet" class="p-3">
          <p lang="hu" class="font-medium">{{ x.hu }}</p>
          <p lang="ru" class="text-sm text-muted-foreground">{{ x.ru }}</p>
        </Card>
      </li>
    </ul>
  </div>
</template>
