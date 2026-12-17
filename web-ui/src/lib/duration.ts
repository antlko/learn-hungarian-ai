/**
 * All time worked as one short phrase: «45 мин», «12 ч 30 мин», «3 дн 4 ч».
 * `t` is vue-i18n's translate function; keys live under `today.stats.total*`.
 */
export function formatWorked(ms: number, t: (key: string, named: Record<string, number>) => string): string {
  const mins = Math.floor(Math.max(0, ms) / 60000)
  const d = Math.floor(mins / 1440)
  const h = Math.floor((mins % 1440) / 60)
  const m = mins % 60
  if (d > 0) return t('today.stats.totalDH', { d, h })
  if (h > 0) return t('today.stats.totalHM', { h, m })
  return t('today.stats.totalM', { m })
}
