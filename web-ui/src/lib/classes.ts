/**
 * Small helpers of the «Занятия» screens. Dates are plain zero-padded
 * 'YYYY-MM-DD' strings in the learner's local calendar (no time zone is stored),
 * so string order is date order. The calendar is hand-made: no date library.
 */

export const DURATION_PRESETS = [30, 45, 60, 90, 120]
export const NOTES_MAX = 8000
export const NOTES_MIN_FOR_SUGGEST = 10

const pad = (n: number) => String(n).padStart(2, '0')

export function ymd(d: Date): string {
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`
}

export function parseYmd(s: string): Date {
  const [y, m, d] = s.split('-').map(Number)
  return new Date(y, (m ?? 1) - 1, d ?? 1)
}

export function todayYmd(): string {
  return ymd(new Date())
}

export function nowHm(): string {
  const d = new Date()
  return `${pad(d.getHours())}:${pad(d.getMinutes())}`
}

export function addDays(s: string, n: number): string {
  const d = parseYmd(s)
  d.setDate(d.getDate() + n)
  return ymd(d)
}

/** First day of the month containing `s`, shifted by `delta` months. */
export function shiftMonth(s: string, delta: number): string {
  const d = parseYmd(s)
  return ymd(new Date(d.getFullYear(), d.getMonth() + delta, 1))
}

/** The 6×7 grid of a month, Monday first, as 42 'YYYY-MM-DD' strings. */
export function monthGrid(anchor: string): string[] {
  const first = parseYmd(anchor)
  first.setDate(1)
  const offset = (first.getDay() + 6) % 7 // Monday = 0
  const start = ymd(new Date(first.getFullYear(), first.getMonth(), 1 - offset))
  return Array.from({ length: 42 }, (_, i) => addDays(start, i))
}

/** «3 ч 30 мин» / «3 h 30 min»; zero is «0 мин». `h` and `m` are the localized unit words. */
export function formatMinutes(total: number, h: string, m: string): string {
  const mins = Math.max(0, Math.round(total))
  const hh = Math.floor(mins / 60)
  const mm = mins % 60
  if (!hh) return `${mm} ${m}`
  return mm ? `${hh} ${h} ${mm} ${m}` : `${hh} ${h}`
}

export function intlLocale(ui: string): string {
  return ui === 'ru' ? 'ru-RU' : 'en-GB'
}

/** Whether a planned class has already started (so the learner can be asked how it went). */
export function isPast(date: string, startTime: string): boolean {
  return `${date} ${startTime}` < `${todayYmd()} ${nowHm()}`
}
