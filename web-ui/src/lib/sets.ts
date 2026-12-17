/**
 * The review set size and order — per-device preferences, like sound and the
 * key strip.
 *
 * [R18] A near, visible finish line is one a learner starts and completes; a
 * 70-card queue is neither. The day's queue is dealt in sets of this many
 * cards (ADR-026). It is a WHIM, not a setting: settings are admin-only and
 * policy, and how long a sitting feels comfortable is neither — practice round
 * length already made that call (ADR-024). Stored beside the other device
 * preferences and read by the review screen and by Today, which prints the day
 * in sets from the same number.
 *
 * The server never sees it. The queue it serves is the same as before; sets
 * are how the client deals it out, so every review number (ADR-021) is
 * untouched.
 */
import { ref, watch } from 'vue'

export const SET_SIZES = [10, 15, 20, 30] as const
export type SetSize = (typeof SET_SIZES)[number]
export const DEFAULT_SET_SIZE: SetSize = 15

export type ReviewOrder = 'due' | 'random' | 'fresh'

const SIZE_KEY = 'tanulom.review.setSize'
const ORDER_KEY = 'tanulom.review.order'
const NEW_KEY = 'tanulom.review.newWords'
const PLAIN_KEY = 'tanulom.review.plainForms'

function readSize(): SetSize {
  try {
    const n = Number(localStorage.getItem(SIZE_KEY))
    return (SET_SIZES as readonly number[]).includes(n) ? (n as SetSize) : DEFAULT_SET_SIZE
  } catch {
    return DEFAULT_SET_SIZE
  }
}

function readOrder(): ReviewOrder {
  try {
    const v = localStorage.getItem(ORDER_KEY)
    return v === 'random' || v === 'fresh' ? v : 'due'
  } catch {
    return 'due'
  }
}

/** Module-level and reactive, so the review store and Today read one value. */
export const setSize = ref<SetSize>(readSize())
export const reviewOrder = ref<ReviewOrder>(readOrder())

/**
 * «Учить слова в обычной форме»: the review opens on the plain-word pile
 * (single words in dictionary form) instead of the sentences. Per-device like
 * the order, off by default, and only a CHOICE OF PILE — a filter on the same
 * scheduler, it creates no card and changes no budget (ADR-095).
 */
function readPlain(): boolean {
  try {
    return localStorage.getItem(PLAIN_KEY) === '1'
  } catch {
    return false
  }
}
export const plainForms = ref<boolean>(readPlain())
watch(plainForms, (on) => {
  try {
    localStorage.setItem(PLAIN_KEY, on ? '1' : '0')
  } catch {
    // As below.
  }
})

/**
 * «Новые слова»: off means the queue introduces no new word on this device
 * (`new=0` on the queue request). A filter on one build, like the pile: the
 * daily budget and the schedule are unchanged, and words already started still
 * get their next exercises. On by default.
 */
function readNewWords(): boolean {
  try {
    return localStorage.getItem(NEW_KEY) !== '0'
  } catch {
    return true
  }
}
export const newWords = ref<boolean>(readNewWords())
watch(newWords, (on) => {
  try {
    localStorage.setItem(NEW_KEY, on ? '1' : '0')
  } catch {
    // As below.
  }
})

watch(setSize, (n) => {
  try {
    localStorage.setItem(SIZE_KEY, String(n))
  } catch {
    // Private-mode storage refusals keep the value for this session only.
  }
})
watch(reviewOrder, (o) => {
  try {
    localStorage.setItem(ORDER_KEY, o)
  } catch {
    // As above.
  }
})

/** How many sets a queue of `cards` deals into at the current size. */
export function setsFor(cards: number): number {
  return cards <= 0 ? 0 : Math.ceil(cards / setSize.value)
}
