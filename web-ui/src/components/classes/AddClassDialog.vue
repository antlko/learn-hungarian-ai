<script setup lang="ts">
import { ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import BottomSheet from '@/components/common/BottomSheet.vue'
import Note from '@/components/common/Note.vue'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { classesApi } from '@/api'
import { DURATION_PRESETS, todayYmd } from '@/lib/classes'
import { describeError } from '@/lib/errors'
import type { ClassKind, ClassSession } from '@/types'

/** «Добавить занятие»: the date is prefilled with the selected day; the length is the learner's to set. */
const props = defineProps<{ open: boolean; date: string; item?: ClassSession | null; initialKind?: ClassKind }>()
const emit = defineEmits<{ close: []; created: [c: ClassSession]; saved: [c: ClassSession] }>()
const { t } = useI18n()

const date = ref(props.date)
const startTime = ref('18:00')
const planned = ref<number>(60)
const custom = ref<string | number>('')
const kind = ref<ClassKind>('individual')
const title = ref('')
const timeTouched = ref(false)
const busy = ref(false)
const error = ref('')

watch(
  () => props.open,
  (o) => {
    if (!o) return
    error.value = ''
    custom.value = ''
    const it = props.item
    date.value = it?.date ?? props.date
    title.value = it?.title ?? ''
    startTime.value = it?.startTime ?? startTime.value
    kind.value = it?.kind ?? props.initialKind ?? 'individual'
    timeTouched.value = !!it
    planned.value = it?.plannedMin ?? 60
    if (it && !DURATION_PRESETS.includes(it.plannedMin)) custom.value = String(it.plannedMin)
  },
)

// Self-study is logged after the fact: unless the learner picked a time, it
// ends now, so it counts at once (a class counts once start + length passed).
function endsNowStart(): string {
  const now = new Date()
  const mins = Math.max(0, now.getHours() * 60 + now.getMinutes() - planned.value)
  return `${String(Math.floor(mins / 60)).padStart(2, '0')}:${String(mins % 60).padStart(2, '0')}`
}
function syncSelfTime() {
  if (!props.item && kind.value === 'self' && !timeTouched.value && date.value === todayYmd()) {
    startTime.value = endsNowStart()
  }
}
watch([kind, planned, date, () => props.open], syncSelfTime)

function pickPreset(n: number) {
  planned.value = n
  custom.value = ''
}
function onCustom() {
  const raw = String(custom.value ?? '').trim()
  const n = raw === '' ? NaN : Number(raw)
  if (Number.isFinite(n) && n > 0) planned.value = Math.round(n)
}

async function save() {
  if (busy.value) return
  if (!date.value || !startTime.value) {
    error.value = t('classes.needDateTime')
    return
  }
  busy.value = true
  error.value = ''
  try {
    const body = {
      title: title.value.trim(),
      kind: kind.value,
      date: date.value,
      startTime: startTime.value,
      plannedMin: planned.value,
    }
    if (props.item) emit('saved', await classesApi.patch(props.item.id, body))
    else emit('created', await classesApi.create(body))
  } catch (e) {
    error.value = describeError(e)
  } finally {
    busy.value = false
  }
}

const CHIP =
  'min-h-9 cursor-pointer rounded-full border px-3 text-sm font-medium transition-colors focus-visible:outline-2 focus-visible:outline-ring'
const on = 'border-primary bg-primary text-primary-foreground'
const off = 'border-border hover:bg-accent'
</script>

<template>
  <BottomSheet dialog :open="open" :title="item ? t('classes.edit') : t('classes.add')" @close="emit('close')">
    <form class="flex flex-col gap-4 pb-2" @submit.prevent="save">
      <Note v-if="error" variant="error">{{ error }}</Note>

      <div class="flex flex-col gap-1.5">
        <Label for="class-title">{{ t('classes.titleLabel') }}</Label>
        <Input id="class-title" v-model="title" maxlength="120" :placeholder="t(kind === 'self' ? 'classes.defaultSelfTitle' : 'classes.titlePlaceholder')" />
      </div>

      <p v-if="kind === 'self'" class="text-xs text-muted-foreground">{{ t('classes.selfHint') }}</p>

      <div class="grid grid-cols-2 gap-3">
        <div class="flex flex-col gap-1.5">
          <Label for="class-date">{{ t('classes.date') }}</Label>
          <Input id="class-date" v-model="date" type="date" required />
        </div>
        <div class="flex flex-col gap-1.5">
          <Label for="class-time">{{ t('classes.startTime') }}</Label>
          <Input id="class-time" v-model="startTime" type="time" required @input="timeTouched = true" />
        </div>
      </div>

      <div class="flex flex-col gap-1.5">
        <span class="text-sm font-medium">{{ t('classes.length') }}</span>
        <div role="radiogroup" :aria-label="t('classes.length')" class="flex flex-wrap items-center gap-2">
          <button
            v-for="n in DURATION_PRESETS"
            :key="n"
            type="button"
            role="radio"
            :aria-checked="planned === n && !custom"
            :class="[CHIP, planned === n && !custom ? on : off]"
            @click="pickPreset(n)"
          >
            {{ n }} {{ t('classes.min') }}
          </button>
          <div class="flex items-center gap-1.5">
            <Input
              v-model="custom"
              type="number"
              min="5"
              max="600"
              inputmode="numeric"
              class="w-24"
              :aria-label="t('classes.customMin')"
              :placeholder="t('classes.customMin')"
              @input="onCustom"
            />
            <span class="text-sm text-muted-foreground">{{ t('classes.min') }}</span>
          </div>
        </div>
      </div>

      <div class="flex flex-col gap-1.5">
        <span class="text-sm font-medium">{{ t('classes.kindLabel') }}</span>
        <div role="radiogroup" :aria-label="t('classes.kindLabel')" class="flex flex-wrap gap-2">
          <button
            v-for="k in ['individual', 'group', 'self'] as ClassKind[]"
            :key="k"
            type="button"
            role="radio"
            :aria-checked="kind === k"
            :class="[CHIP, kind === k ? on : off]"
            @click="kind = k"
          >
            {{ t(`classes.kind.${k}`) }}
          </button>
        </div>
      </div>

      <div class="flex justify-end gap-2">
        <Button type="button" variant="outline" @click="emit('close')">{{ t('common.cancel') }}</Button>
        <Button type="submit" :disabled="busy">{{ item ? t('common.save') : t('classes.addSave') }}</Button>
      </div>
    </form>
  </BottomSheet>
</template>
