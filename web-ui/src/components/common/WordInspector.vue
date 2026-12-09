<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { Info, Sparkles, X } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import Note from '@/components/common/Note.vue'
import SpeakButton from '@/components/common/SpeakButton.vue'
import SentenceCrib from '@/components/review/SentenceCrib.vue'
import AiWordPanel from '@/components/common/AiWordPanel.vue'
import SavedGloss from '@/components/common/SavedGloss.vue'
import WordProgress from '@/components/common/WordProgress.vue'
import { untilInterval } from '@/lib/interval'
import { useI18n } from 'vue-i18n'
import { pickGloss, pickGlossList } from '@/lib/gloss'
import { api } from '@/api'
import { useCapabilitiesStore } from '@/stores/capabilities'
import { useFeaturesStore } from '@/stores/features'
import { useUiStore } from '@/stores/ui'
import type { Breakdown, Example, LemmaDetail, Translation, UserGloss } from '@/types'

/**
 * Everything knowable about one word, in a panel beside whatever you clicked.
 *
 * Three questions, in the order a learner asks them:
 *
 *   1. What does it mean?            — the dictionary entry
 *   2. What SHAPE is it in?          — the morpheme breakdown of this exact
 *                                      form, with every feature named
 *   3. Where would I meet it?        — attested sentences, with translations
 *
 * Question 2 is the one no other tool answers, and it is why the panel exists:
 * `hoztunk` is not a word to memorise, it is `hoz` + past + first person plural
 * + indefinite, and a learner who can see that will decompose the next one
 * themselves.
 *
 * Everything shown here is looked up, never generated. An unresolvable form
 * says so; a form with no examples in the pack says that too.
 */
const props = defineProps<{ word: string; embedded?: boolean }>()
const emit = defineEmits<{ close: [] }>()

const ui = useUiStore()
const { t } = useI18n()
const catalogue = useFeaturesStore()
const caps = useCapabilitiesStore()

const breakdown = ref<Breakdown | null>(null)
const lemma = ref<LemmaDetail | null>(null)
const examples = ref<Example[]>([])
/** The learner's own meaning for this form — typed, or kept from the AI entry. */
const saved = ref<UserGloss | null>(null)
const memoryOpen = ref(false)
/** The word's AI panel (one per branch below) and whether its model is reachable. */
const aiPanel = ref<InstanceType<typeof AiWordPanel> | null>(null)
const aiAvailable = ref(false)
const loading = ref(false)
const failed = ref(false)

/**
 * One click, three requests, and the panel opens on the first of them.
 *
 * The breakdown is what the learner is waiting for; the entry and the examples
 * fill in behind it. Sequencing them would make the panel feel slow for no
 * reason, and a failure in the examples must not blank out the analysis.
 */
watch(
  () => props.word,
  async (word) => {
    breakdown.value = null
    lemma.value = null
    examples.value = []
    saved.value = null
    failed.value = false
    if (!word) return

    // The learner's own dictionary, for any word. Without this a meaning kept
    // from the AI entry vanished on the next click: the save worked, and this
    // panel simply never looked.
    void api
      .gloss(word)
      .then((g) => {
        if (props.word === word && g.gloss) saved.value = g
      })
      .catch(() => {})

    loading.value = true
    void catalogue.ensure()
    try {
      const b = await api.breakdown(word)
      breakdown.value = b
      const id = b.analysis?.lemmaId
      if (id) {
        void api
          .lemma(id)
          .then((l) => (lemma.value = l))
          .catch(() => {})
        void api
          .lemmaExamples(id, 3)
          .then((r) => (examples.value = r.examples))
          .catch(() => {})
      }
    } catch {
      failed.value = true
    } finally {
      loading.value = false
    }
  },
  { immediate: true },
)

const analysis = computed(() => breakdown.value?.analysis ?? null)

/**
 * Machine translations for the examples that lack the learner's language,
 * fetched in ONE request however many there are (ADR-067). Silent on failure:
 * each crib keeps its own button.
 */
const machine = ref<Record<string, Translation>>({})
watch(
  [examples, () => caps.available('mt')],
  async () => {
    if (!caps.available('mt')) return
    const batch = examples.value
      .filter((e) => {
        const p = examplePick(e)
        return (!p.text || p.isFallback) && !machine.value[e.hu]
      })
      .map((e) => e.hu)
    if (!batch.length) return
    const word = props.word
    try {
      const res = await api.translate(batch, ui.locale === 'ru' ? 'ru' : 'en')
      if (props.word !== word) return
      const next = { ...machine.value }
      batch.forEach((hu, i) => {
        const t = res.translations[i]
        if (t?.text) next[hu] = t
      })
      machine.value = next
    } catch {
      // not now; the cribs still offer the button
    }
  },
)

/** The entry's glosses in the locale, else the other language, labelled (ADR-035). */
const glosses = computed(() => pickGlossList(lemma.value?.glosses?.ru, lemma.value?.glosses?.en, ui.locale))

/** An example's own translation, the same way; the crib shows it and offers the translator. */
const examplePick = (e: Example) => pickGloss(e.ru, e.en, ui.locale)

/** The morpheme lines, with the pack's label for each piece. */
const parts = computed(() =>
  (breakdown.value?.explain ?? []).map((line) => ({
    surface: line.surface,
    kind: line.kind,
    label: ui.locale === 'ru' ? line.labelRu : line.labelEn,
    rule: ui.locale === 'ru' ? line.ruleRu : line.ruleEn,
  })),
)

/**
 * The word's own memory, when it is in the deck (ADR-070): where it is now, when
 * it comes back, how it has gone. Absent for a word with no card. The chance of
 * recall lives here and not on the Words row: two percentages on one row read
 * as one thing.
 */
const memory = computed(() => lemma.value?.memory ?? null)
const memoryChip = computed(() => {
  switch (memory.value?.stage) {
    case 'young':
    case 'mature':
      return 'border-tint-sage-edge bg-tint-sage'
    case 'new':
      return 'border-tint-mist-edge bg-tint-mist'
    default:
      return 'border-tint-cream-edge bg-tint-cream'
  }
})
const returnsLine = computed(() => {
  const iso = memory.value?.nextDue
  if (!iso) return ''
  const at = new Date(iso).getTime()
  if (Number.isNaN(at)) return ''
  if (at <= Date.now()) return t('inspector.memory.dueNow')
  const i = untilInterval(iso)
  return t('inspector.memory.returnsIn', { when: t(`review.units.${i.unit}`, { n: i.n }) })
})

const uncertain = computed(
  () => analysis.value?.certainty === 'uncertain' || analysis.value?.certainty === 'derived',
)
</script>

<template>
  <aside
    class="flex w-full shrink-0 flex-col gap-4"
    :class="embedded ? '' : 'overflow-y-auto rounded-xl border border-border-subtle bg-card p-5 lg:w-80'"
  >
    <div class="flex items-start justify-between gap-2">
      <div class="flex min-w-0 items-center gap-1">
        <p class="text-xl font-medium" lang="hu">{{ word }}</p>
        <SpeakButton :text="word" />
      </div>
      <div class="flex shrink-0 items-center gap-1">
        <!-- The ask-about-this-word flow is far down a long sheet: reach it from the top. Same condition as its own button. -->
        <button
          v-if="aiAvailable && !loading"
          type="button"
          class="inline-flex h-11 min-w-11 cursor-pointer items-center justify-center gap-1.5 rounded-full border border-border bg-transparent px-3 text-sm font-medium hover:bg-accent hover:text-accent-foreground focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring md:h-9"
          :aria-label="$t('inspector.ai.teacherAria')"
          :title="$t('inspector.ai.teacherAria')"
          @click="aiPanel?.reveal()"
        >
          <Sparkles class="size-4" aria-hidden="true" />
          <span class="max-[359px]:hidden">{{ $t('inspector.ai.teacher') }}</span>
        </button>
      <Button v-if="!embedded" variant="ghost" size="icon" :aria-label="$t('common.close')" @click="emit('close')">
        <X class="size-4" aria-hidden="true" />
      </Button>
      </div>
    </div>

    <p v-if="loading" class="text-sm text-muted-foreground">{{ $t('common.loading') }}</p>

    <!--
      A word the pack cannot analyse is a gap in the pack, said plainly — and
      no longer a dead end: the model can write an entry, labelled as its own
      and checked word by word against the dictionary. ADR-042.
    -->
    <template v-else-if="failed || !analysis?.lemmaId">
      <Note variant="limit" bare class="text-xs">{{ $t('reader.noAnalysis') }}</Note>
      <SavedGloss v-if="saved" :form="word" :gloss="saved" @change="saved = $event" />
      <AiWordPanel
        ref="aiPanel"
        :word="word"
        :has-pack-entry="false"
        :has-saved="!!saved"
        @available="aiAvailable = $event"
        @saved="saved = $event"
      />
    </template>

    <template v-else>
      <!-- 1 · the dictionary entry -->
      <div class="flex flex-col gap-1">
        <p class="text-sm">
          <span class="text-muted-foreground">{{ $t('inspector.dictionaryForm') }}</span>
          <span class="ml-1.5 font-medium" lang="hu">{{ analysis.lemma }}</span>
          <span class="ml-1.5 font-mono text-xs text-muted-foreground">{{ analysis.upos }}</span>
        </p>
        <ol v-if="glosses.list.length" class="list-inside list-decimal text-sm leading-relaxed">
          <li v-for="(g, i) in glosses.list.slice(0, 4)" :key="i">{{ g }}</li>
        </ol>
        <p v-if="lemma?.glossFallback || glosses.isFallback" class="text-xs text-uncertain">
          {{ $t('review.glossFallback') }}
        </p>
      </div>

      <!-- A meaning the learner kept for this form, beside the pack's own. -->
      <SavedGloss v-if="saved" :form="word" :gloss="saved" @change="saved = $event" />

      <!-- An analysis we are not sure of says so, here as everywhere. ADR-002 -->
      <Note v-if="uncertain" variant="limit" bare class="text-[11px]">
        {{ $t(`reader.certainty.${analysis.certainty}`) }}
      </Note>

      <!-- Where this word stands in memory: a small «how well I know it» toggle,
           closed by default, so the panel is about the word itself. -->
      <button
        v-if="memory"
        type="button"
        class="inline-flex w-fit items-center gap-1.5 rounded-full border border-border-subtle px-2.5 py-1 text-xs text-muted-foreground transition-colors hover:bg-muted hover:text-foreground focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
        :aria-expanded="memoryOpen"
        aria-controls="inspector-memory"
        data-testid="inspector-memory-toggle"
        @click="memoryOpen = !memoryOpen"
      >
        <Info class="size-3.5" aria-hidden="true" />
        {{ $t('inspector.memory.toggle') }}
      </button>
      <div
        v-if="memory && memoryOpen"
        id="inspector-memory"
        class="flex flex-col gap-2 rounded-lg border border-border-subtle bg-background px-3 py-2.5"
        data-testid="inspector-memory"
      >
        <div class="flex flex-wrap items-center justify-between gap-2">
          <p class="text-xs font-medium tracking-wide text-muted-foreground uppercase">
            {{ $t('inspector.memory.title') }}
          </p>
          <span
            class="inline-flex items-center rounded-md border px-2 py-0.5 text-xs font-medium text-foreground"
            :class="memoryChip"
          >
            {{ $t(`review.memory.chip.${memory.stage}`) }}
          </span>
        </div>
        <WordProgress
          :value="memory.progress"
          :stage="memory.stage"
          size="detail"
          :label="$t('inspector.memory.bestCard')"
        />
        <!-- A label, not an action: nothing is suspended or rescheduled (ADR-093). -->
        <div v-if="memory.leech" class="flex flex-col gap-1" data-testid="leech-note">
          <span class="inline-flex w-fit items-center rounded-md border border-tint-cream-edge bg-tint-cream px-2 py-0.5 text-xs font-medium text-foreground">
            {{ $t('leech.chip') }}
          </span>
          <p class="text-xs text-muted-foreground">{{ $t('leech.hint', { n: memory.lapses }) }}</p>
        </div>
        <p v-if="returnsLine" class="text-xs text-muted-foreground">{{ returnsLine }}</p>
        <p class="text-xs tabular-nums text-muted-foreground">
          {{ $t('inspector.memory.counts', { reps: memory.reps, lapses: memory.lapses }) }}
        </p>
        <p v-if="memory.retrievability > 0" class="text-xs tabular-nums text-muted-foreground">
          {{ $t('inspector.memory.recall', { n: Math.round(memory.retrievability * 100) }) }}
        </p>
        <!-- The last answers, oldest to newest: filled = right, hollow = a mistake. -->
        <div v-if="memory.history?.length" class="flex items-center gap-2">
          <span class="text-xs text-muted-foreground">{{ $t('inspector.memory.history') }}</span>
          <ol class="flex items-center gap-1">
            <li
              v-for="(ok, i) in memory.history"
              :key="i"
              class="size-2.5 rounded-full border"
              :class="ok ? 'border-known bg-known' : 'border-muted-foreground bg-transparent'"
            >
              <span class="sr-only">{{ ok ? $t('inspector.memory.right') : $t('inspector.memory.wrong') }}</span>
            </li>
          </ol>
        </div>
        <!-- More than one card (translate, recall, listen…): each on its own bar. -->
        <ul v-if="memory.cards.length > 1" class="flex flex-col gap-1 border-t border-border-subtle pt-2">
          <li v-for="c in memory.cards" :key="c.direction" class="flex items-center gap-2 text-xs">
            <span class="w-28 shrink-0 truncate text-muted-foreground">{{ $t(`review.directions.${c.direction}`) }}</span>
            <WordProgress :value="c.progress" :stage="c.stage" size="row" />
          </li>
        </ul>
      </div>

      <!-- 2 · the shape THIS form is in -->
      <div v-if="parts.length" class="flex flex-col gap-1.5">
        <p class="text-xs font-medium tracking-wide text-muted-foreground uppercase">
          {{ $t('inspector.thisForm') }}
        </p>
        <ul class="flex flex-col gap-1">
          <li
            v-for="(p, i) in parts"
            :key="i"
            class="flex flex-wrap items-baseline gap-x-2 rounded-md bg-background px-2 py-1.5 text-xs"
          >
            <span class="font-mono text-sm" lang="hu">{{ p.surface }}</span>
            <span v-if="p.label" class="text-muted-foreground">{{ p.label }}</span>
            <span v-if="p.rule" class="w-full text-[11px] text-muted-foreground">{{ p.rule }}</span>
          </li>
        </ul>
      </div>

      <!-- The features carried, named. Not every one has a visible exponent. -->
      <div v-if="analysis.featureIds?.length" class="flex flex-wrap gap-1">
        <span
          v-for="f in analysis.featureIds"
          :key="f"
          :title="f"
          class="rounded border border-border-subtle bg-background px-1.5 py-0.5 text-[11px]"
        >
          {{ catalogue.label(f) }}
        </span>
      </div>

      <!-- 3 · where you would meet it -->
      <div class="flex flex-col gap-1.5">
        <p class="text-xs font-medium tracking-wide text-muted-foreground uppercase">
          {{ $t('inspector.examples') }}
        </p>
        <ul v-if="examples.length" class="flex flex-col gap-2">
          <li v-for="(e, i) in examples" :key="i" class="flex flex-col gap-0.5">
            <span class="flex items-start gap-1">
              <span class="min-w-0 flex-1 text-sm leading-snug" lang="hu">{{ e.hu }}</span>
              <SpeakButton :text="e.hu" class="-my-1.5 shrink-0" />
            </span>
            <!-- The example's translation, labelled when it is in the other
                 language, with «Перевести» when the learner's is missing. ADR-035 -->
            <SentenceCrib
              :key="e.hu"
              size="inline"
              :hu="e.hu"
              :text="examplePick(e).text"
              :is-fallback="examplePick(e).isFallback"
              :auto="false"
              :machine="machine[e.hu] ?? null"
            />
          </li>
        </ul>
        <!-- No example is information about the pack, not a blank space. -->
        <p v-else class="text-xs leading-relaxed text-muted-foreground">
          {{ $t('inspector.noExamples') }}
        </p>
      </div>

      <p v-if="lemma?.freqRank" class="text-xs text-muted-foreground">
        {{ $t('reader.frequency', { rank: lemma.freqRank }) }}
        <span v-if="lemma.cefr" class="ml-1 font-mono">{{ lemma.cefr }}</span>
      </p>

      <!--
        A question about THIS word, on a word the pack does have too. The
        entry above is looked up and complete; what a learner still wants is
        «ещё примеры» and «объясни», in the moment, without leaving the panel.
        `hasPackEntry` keeps the AI ENTRY off this branch — the pack's own is
        better and the model must not compete with it. ADR-042.
      -->
      <AiWordPanel ref="aiPanel" :word="word" :has-pack-entry="true" @available="aiAvailable = $event" />
    </template>
  </aside>
</template>
