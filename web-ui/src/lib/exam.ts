import type { ExamLevel, ExamTrack } from '@/types'

/**
 * Small pure helpers of the exam-preparation screens (ADR-096). Which track and
 * level the learner last looked at are per-device whims, kept beside the other
 * device preferences; the server never hears of them.
 */
const TRACK_KEY = 'tanulom.exam.track'
const LEVEL_KEY = 'tanulom.exam.level'

export function readTrack(): ExamTrack {
  try {
    return localStorage.getItem(TRACK_KEY) === 'culture' ? 'culture' : 'language'
  } catch {
    return 'language'
  }
}
export function storeTrack(v: ExamTrack) {
  try {
    localStorage.setItem(TRACK_KEY, v)
  } catch {
    /* private mode: the choice just is not remembered */
  }
}

/** B2 is the default: it is the target level (ADR-096). */
export function readLevel(): ExamLevel {
  try {
    return localStorage.getItem(LEVEL_KEY) === 'B1' ? 'B1' : 'B2'
  } catch {
    return 'B2'
  }
}
export function storeLevel(v: ExamLevel) {
  try {
    localStorage.setItem(LEVEL_KEY, v)
  } catch {
    /* see storeTrack */
  }
}

/** Fisher–Yates on a copy. */
export function shuffled<T>(list: readonly T[]): T[] {
  const out = [...list]
  for (let i = out.length - 1; i > 0; i--) {
    const j = Math.floor(Math.random() * (i + 1))
    ;[out[i], out[j]] = [out[j]!, out[i]!]
  }
  return out
}

/** A monologue as sentences, for the player and for the hidden-words ladder. */
export function sentencesOf(text: string): string[] {
  return text
    .split(/(?<=[.!?])\s+/)
    .map((s) => s.trim())
    .filter(Boolean)
}

/** m:ss for a countdown in seconds. */
export function clock(totalSeconds: number): string {
  const s = Math.max(0, Math.round(totalSeconds))
  return `${Math.floor(s / 60)}:${String(s % 60).padStart(2, '0')}`
}

/**
 * Step 2 of the ladder: hide about every third word of at least four letters,
 * deterministically (the same text hides the same words, so a learner who
 * reloads is not shown a different puzzle). Returns tokens in order; a hidden
 * one carries its word.
 */
export interface Token {
  text: string
  hidden: boolean
}
export function hideKeyWords(text: string): Token[] {
  const out: Token[] = []
  let n = 0
  for (const part of text.split(/(\s+)/)) {
    if (!part) continue
    const letters = part.replace(/[^\p{L}]/gu, '')
    if (/^\s+$/.test(part) || letters.length < 4) {
      out.push({ text: part, hidden: false })
      continue
    }
    n++
    out.push({ text: part, hidden: n % 3 === 0 })
  }
  return out
}

/** Whole days from today to an ISO date (YYYY-MM-DD); null when unset, malformed or past. */
export function daysUntil(iso: string | undefined | null, now = new Date()): number | null {
  const m = /^(\d{4})-(\d{2})-(\d{2})$/.exec(iso ?? '')
  if (!m) return null
  const target = Date.UTC(Number(m[1]), Number(m[2]) - 1, Number(m[3]))
  const today = Date.UTC(now.getFullYear(), now.getMonth(), now.getDate())
  const days = Math.round((target - today) / 86_400_000)
  return days < 0 ? null : days
}
