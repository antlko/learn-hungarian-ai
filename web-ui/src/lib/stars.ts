/**
 * The day's star thresholds in minutes — mirror of stats.StarThresholds
 * (ADR-102): 1 star at the streak minutes, 3 at the daily goal, 2 at the
 * midpoint rounded up. If the streak minutes are not below the goal the three
 * collapse onto the goal. The server computes `stars`; this only labels them.
 */
export function starThresholds(streakMinutes: number, goalMinutes: number): [number, number, number] {
  const t1 = Math.min(streakMinutes, goalMinutes)
  return [t1, Math.floor((t1 + goalMinutes + 1) / 2), goalMinutes]
}
