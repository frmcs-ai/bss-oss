/**
 * Seeded mock fixtures used as graceful fallbacks when an upstream
 * BFF target is not configured (env var unset) or is unreachable.
 * Every fixture is stable across calls — no random IDs, no Date.now()
 * — so the GUI doesn't flicker on refresh.
 *
 * Each persona's BFF route does:
 *   1. Check if the upstream URL is set.
 *   2. If yes, call it; on failure, fall back to the fixture.
 *   3. If no, serve the fixture immediately.
 *
 * The fixture shape mirrors the TMF/CAMARA schemas so the UI works
 * unchanged once real backends land.
 */

export const NOW = "2026-05-25T12:00:00.000Z";

export function isoMinutesAgo(m: number) {
  return new Date(Date.parse(NOW) - m * 60_000).toISOString();
}
export function isoHoursAgo(h: number) {
  return new Date(Date.parse(NOW) - h * 3_600_000).toISOString();
}
export function isoDaysAgo(d: number) {
  return new Date(Date.parse(NOW) - d * 86_400_000).toISOString();
}
