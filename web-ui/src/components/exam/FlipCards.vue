<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { Check, RotateCcw } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import SpeakButton from '@/components/common/SpeakButton.vue'

/**
 * A deck of flip cards for one sitting (ADR-096). «Знаю» / «Ещё раз» live only
 * in this session — there is no schedule behind them, and the screen says so.
 * Front is Hungarian (or the translation when `reverse`); an optional example
 * shows after the flip.
 */
export interface FlipCard {
  hu: string
  tr: string
  ex?: string
  exTr?: string
}

const props = defineProps<{ cards: FlipCard[]; reverse?: boolean; trLang: 'ru' | 'en' }>()
const { t } = useI18n()

const queue = ref<FlipCard[]>([...props.cards])
const pos = ref(0)
const flipped = ref(false)
const known = ref(0)
const again = ref<FlipCard[]>([])

watch(
  () => props.cards,
  (c) => restart(c),
)

function restart(list: FlipCard[]) {
  queue.value = [...list]
  pos.value = 0
  flipped.value = false
  known.value = 0
  again.value = []
}

const done = computed(() => pos.value >= queue.value.length)
const card = computed(() => queue.value[pos.value])

function mark(ok: boolean) {
  if (!card.value) return
  if (ok) known.value++
  else again.value.push(card.value)
  pos.value++
  flipped.value = false
}
</script>

<template>
  <div class="flex flex-col gap-3">
    <Card v-if="done" variant="inset" class="flex flex-col items-start gap-3 p-4" role="status">
      <p class="font-medium">{{ t('exam.cards.done', { known, again: again.length }) }}</p>
      <div class="flex flex-wrap gap-2">
        <Button v-if="again.length" @click="restart(again)">
          <RotateCcw class="size-4" aria-hidden="true" />{{ t('exam.cards.repeatMissed') }}
        </Button>
        <Button variant="outline" @click="restart(cards)">{{ t('exam.cards.restart') }}</Button>
      </div>
    </Card>
    <template v-else-if="card">
      <p class="text-xs text-muted-foreground tabular-nums">
        {{ t('exam.cards.counter', { n: pos + 1, total: queue.length }) }}
      </p>
      <Card variant="quiet" class="flex min-h-48 flex-col items-center justify-center gap-3 p-6 text-center">
        <p v-if="!reverse" lang="hu" class="text-2xl font-semibold">{{ card.hu }}</p>
        <p v-else :lang="trLang" class="text-2xl font-semibold">{{ card.tr }}</p>
        <template v-if="flipped">
          <p v-if="!reverse" :lang="trLang" class="text-lg text-muted-foreground">{{ card.tr }}</p>
          <p v-else lang="hu" class="text-lg text-muted-foreground">{{ card.hu }}</p>
          <div v-if="card.ex" class="flex items-center gap-1 text-sm">
            <span lang="hu">{{ card.ex }}</span>
            <SpeakButton :text="card.ex" />
          </div>
          <p v-if="card.exTr" :lang="trLang" class="text-xs text-muted-foreground">{{ card.exTr }}</p>
        </template>
        <SpeakButton v-if="!reverse || flipped" :text="card.hu" />
      </Card>
      <div class="flex flex-wrap gap-2">
        <Button v-if="!flipped" class="min-h-11 flex-1" @click="flipped = true">{{ t('exam.cards.flip') }}</Button>
        <template v-else>
          <Button variant="outline" class="min-h-11 flex-1" @click="mark(false)">
            <RotateCcw class="size-4" aria-hidden="true" />{{ t('exam.cards.again') }}
          </Button>
          <Button class="min-h-11 flex-1" @click="mark(true)">
            <Check class="size-4" aria-hidden="true" />{{ t('exam.cards.known') }}
          </Button>
        </template>
      </div>
      <p class="text-xs text-muted-foreground">{{ t('exam.cards.sessionNote') }}</p>
    </template>
  </div>
</template>
