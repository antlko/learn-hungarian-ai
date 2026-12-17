<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { Pencil, Sparkles, Trash2 } from '@lucide/vue'
import BottomSheet from '@/components/common/BottomSheet.vue'
import Note from '@/components/common/Note.vue'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { classesApi } from '@/api'
import { intlLocale, NOTES_MAX, NOTES_MIN_FOR_SUGGEST, parseYmd } from '@/lib/classes'
import { describeError } from '@/lib/errors'
import { useUiStore } from '@/stores/ui'
import type { ClassPatchRequest, ClassSession, ClassStatus, ClassTopicStatus } from '@/types'

/**
 * One class: status, the real length, the learner's own notes (saved on blur)
 * and «Что повторить» — grammar topics suggested from those notes. A suggestion
 * only; nothing is created or scheduled from it.
 */
const props = defineProps<{ item: ClassSession | null }>()
const emit = defineEmits<{ close: []; updated: [c: ClassSession]; deleted: [id: number]; edit: [] }>()
const { t } = useI18n()
const ui = useUiStore()

const STATUSES: ClassStatus[] = ['planned', 'held', 'skipped']
const notes = ref('')
const actual = ref<string | number>('')
const notesState = ref<'idle' | 'saving' | 'saved'>('idle')
const error = ref('')
const suggestBusy = ref(false)
const suggestError = ref('')
const armed = ref(false)
const cancelBtn = ref<InstanceType<typeof Button> | null>(null)
let timer = 0

watch(
  () => props.item?.id,
  () => {
    notes.value = props.item?.notes ?? ''
    actual.value = props.item?.actualMin == null ? '' : String(props.item.actualMin)
    notesState.value = 'idle'
    error.value = ''
    suggestError.value = ''
    armed.value = false
  },
  { immediate: true },
)

const when = computed(() => {
  if (!props.item) return ''
  const d = new Intl.DateTimeFormat(intlLocale(ui.locale), { weekday: 'long', day: 'numeric', month: 'long' }).format(
    parseYmd(props.item.date),
  )
  return `${d}, ${props.item.startTime}`
})
const heading = computed(() => props.item?.title || t('classes.defaultTitle'))
const canSuggest = computed(() => notes.value.trim().length >= NOTES_MIN_FOR_SUGGEST)

async function patch(body: ClassPatchRequest): Promise<ClassSession | null> {
  if (!props.item) return null
  error.value = ''
  try {
    const c = await classesApi.patch(props.item.id, body)
    emit('updated', c)
    return c
  } catch (e) {
    error.value = describeError(e)
    return null
  }
}

function setStatus(s: ClassStatus) {
  if (props.item && props.item.status !== s) void patch({ status: s })
}

async function saveActual() {
  const it = props.item
  if (!it) return
  const raw = String(actual.value ?? '').trim()
  if (raw === '') {
    if (it.actualMin !== null) await resetActual()
    return
  }
  const n = Math.round(Number(raw))
  if (!Number.isFinite(n) || n < 0 || n > 600) {
    error.value = t('errors.classesBadActual')
    return
  }
  if (n !== it.actualMin) {
    const c = await patch({ actualMin: n })
    if (c) actual.value = String(c.actualMin ?? '')
  }
}
async function resetActual() {
  const c = await patch({ clearActualMin: true })
  if (c) actual.value = ''
}

// One save at a time: the blur caused by pressing «Что повторить» and suggest() share it.
let notesSave: Promise<boolean> | null = null
function saveNotes(): Promise<boolean> {
  if (notesSave) return notesSave
  const it = props.item
  if (!it || notes.value === it.notes) return Promise.resolve(true)
  notesState.value = 'saving'
  notesSave = patch({ notes: notes.value })
    .then((c) => {
      notesState.value = c ? 'saved' : 'idle'
      return !!c
    })
    .finally(() => {
      notesSave = null
    })
  return notesSave
}

async function suggest() {
  const it = props.item
  if (!it || !canSuggest.value || suggestBusy.value) return
  suggestBusy.value = true
  suggestError.value = ''
  try {
    if (!(await saveNotes())) return
    const s = await classesApi.suggest(it.id, ui.locale)
    emit('updated', { ...(props.item ?? it), suggestions: s })
  } catch (e) {
    suggestError.value = describeError(e)
  } finally {
    suggestBusy.value = false
  }
}

function holdArm() {
  window.clearTimeout(timer)
}
function disarmLater() {
  window.clearTimeout(timer)
  timer = window.setTimeout(() => (armed.value = false), 5000)
}
async function arm() {
  armed.value = true
  disarmLater()
  await nextTick()
  ;((cancelBtn.value as unknown as { $el?: HTMLElement })?.$el ?? null)?.focus()
}
async function remove() {
  window.clearTimeout(timer)
  const it = props.item
  if (!it) return
  try {
    await classesApi.remove(it.id)
    emit('deleted', it.id)
  } catch (e) {
    armed.value = false
    error.value = describeError(e)
  }
}
onBeforeUnmount(() => window.clearTimeout(timer))

const tone = (s: ClassTopicStatus) => (s === 'done' ? 'known' : s === 'inProgress' ? 'learning' : 'neutral')
const generated = computed(() => {
  const s = props.item?.suggestions
  if (!s) return ''
  const d = new Date(s.generatedAt)
  return Number.isNaN(d.getTime())
    ? ''
    : d.toLocaleString(intlLocale(ui.locale), { day: 'numeric', month: 'short', hour: '2-digit', minute: '2-digit' })
})
</script>

<template>
  <BottomSheet dialog tall :open="!!item" :title="heading" @close="emit('close')">
    <div v-if="item" class="flex flex-col gap-5 pb-2">
      <p class="-mt-1 text-sm text-muted-foreground">
        {{ when }} · {{ t(`classes.kind.${item.kind}`) }} · {{ t('classes.plannedLen', { n: item.plannedMin }) }}
      </p>

      <div>
        <Button variant="outline" size="sm" @click="emit('edit')"><Pencil class="size-4" aria-hidden="true" />{{ t('classes.edit') }}</Button>
      </div>

      <Note v-if="error" variant="error">{{ error }}</Note>

      <div class="flex flex-col gap-1.5">
        <span class="text-sm font-medium">{{ t('classes.status') }}</span>
        <div role="radiogroup" :aria-label="t('classes.status')" class="flex flex-wrap gap-2">
          <button
            v-for="s in STATUSES"
            :key="s"
            type="button"
            role="radio"
            :aria-checked="item.status === s"
            class="min-h-9 cursor-pointer rounded-full border px-3 text-sm font-medium transition-colors focus-visible:outline-2 focus-visible:outline-ring"
            :class="item.status === s ? 'border-primary bg-primary text-primary-foreground' : 'border-border hover:bg-accent'"
            @click="setStatus(s)"
          >
            {{ t(`classes.statusName.${s}`) }}
          </button>
        </div>
      </div>

      <div class="flex flex-col gap-1.5">
        <Label for="class-actual">{{ t('classes.actual') }}</Label>
        <div class="flex flex-wrap items-center gap-2">
          <Input
            id="class-actual"
            v-model="actual"
            type="number"
            min="0"
            max="600"
            inputmode="numeric"
            class="w-28"
            :placeholder="String(item.plannedMin)"
            @blur="saveActual"
            @keydown.enter.prevent="saveActual"
          />
          <span class="text-sm text-muted-foreground">{{ t('classes.min') }}</span>
          <Button v-if="item.actualMin !== null" variant="ghost" size="sm" @click="resetActual">
            {{ t('classes.asPlanned') }}
          </Button>
        </div>
        <p class="text-xs text-muted-foreground">{{ t('classes.actualHint', { n: item.plannedMin }) }}</p>
      </div>

      <div class="flex flex-col gap-1.5">
        <div class="flex items-baseline justify-between gap-2">
          <Label for="class-notes">{{ t('classes.notes') }}</Label>
          <span class="text-xs text-muted-foreground" role="status" aria-live="polite">
            <template v-if="notesState === 'saving'">{{ t('common.saving') }}</template>
            <template v-else-if="notesState === 'saved' && notes === item.notes">{{ t('common.saved') }}</template>
          </span>
        </div>
        <textarea
          id="class-notes"
          v-model="notes"
          :maxlength="NOTES_MAX"
          rows="6"
          :placeholder="t('classes.notesPlaceholder')"
          class="min-h-32 w-full resize-y rounded-md border border-input bg-transparent px-3 py-2 text-sm shadow-xs placeholder:text-muted-foreground focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
          @input="notesState = 'idle'"
          @blur="saveNotes"
        />
        <span class="self-end text-xs text-muted-foreground tabular-nums">{{ notes.length }} / {{ NOTES_MAX }}</span>
      </div>

      <section class="flex flex-col gap-3" :aria-label="t('classes.review')">
        <div class="flex flex-wrap items-center gap-3">
          <Button variant="outline" :disabled="!canSuggest || suggestBusy" @click="suggest">
            <Sparkles class="size-4" aria-hidden="true" />{{ suggestBusy ? t('classes.thinking') : t('classes.review') }}
          </Button>
          <span v-if="!canSuggest" class="text-xs text-muted-foreground">{{ t('classes.reviewNeedsNotes') }}</span>
        </div>
        <Note v-if="suggestError" variant="error">{{ suggestError }}</Note>

        <div v-if="item.suggestions" class="flex flex-col gap-2 rounded-xl border border-border bg-card p-3">
          <p class="text-xs text-muted-foreground">
            {{ t('classes.suggestionNote') }}
            <span class="font-medium">
              {{
                item.suggestions.source === 'model'
                  ? t('classes.byModel', { model: item.suggestions.model })
                  : t('classes.byKeywords')
              }}
            </span>
            <template v-if="generated"> · {{ generated }}</template>
          </p>
          <p v-if="!item.suggestions.items.length" class="text-sm text-muted-foreground">{{ t('classes.noTopics') }}</p>
          <ul v-else class="flex flex-col gap-2">
            <li v-for="s in item.suggestions.items" :key="s.code" class="flex flex-col gap-0.5">
              <div class="flex flex-wrap items-center gap-2">
                <RouterLink
                  :to="{ path: '/grammar', query: { topic: s.code } }"
                  class="font-medium text-primary underline-offset-4 hover:underline focus-visible:outline-2 focus-visible:outline-ring"
                >
                  {{ s.title }}
                </RouterLink>
                <Badge :tone="tone(s.status)">{{ t(`classes.topicStatus.${s.status}`) }}</Badge>
              </div>
              <span v-if="s.reason" class="text-sm text-muted-foreground">{{ s.reason }}</span>
            </li>
          </ul>
        </div>
      </section>

      <div class="border-t border-border pt-3">
        <div
          v-if="armed"
          role="group"
          :aria-label="t('classes.delete')"
          class="flex flex-wrap items-center gap-2 rounded-xl border border-destructive/50 bg-card p-3"
          @focusin="holdArm"
          @focusout="disarmLater"
        >
          <span class="min-w-0 flex-1 text-sm">{{ t('classes.deleteAsk') }}</span>
          <Button variant="destructive" size="sm" class="min-h-11" @click="remove">{{ t('classes.deleteYes') }}</Button>
          <Button ref="cancelBtn" variant="outline" size="sm" class="min-h-11" @click="armed = false">
            {{ t('common.cancel') }}
          </Button>
        </div>
        <Button v-else variant="ghost" size="sm" class="text-muted-foreground hover:text-destructive" @click="arm">
          <Trash2 class="size-4" aria-hidden="true" />{{ t('classes.delete') }}
        </Button>
      </div>
    </div>
  </BottomSheet>
</template>
