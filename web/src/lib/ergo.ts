/**
 * Ergo-Sprint (Winterruder-Fünfkampf): pure model of the ergometer mini game. A pointer sweeps
 * back and forth over the timing bar; a stroke is clean when the player pulls while the pointer is
 * in the green catch zone. Kraft widens the zone, the stroke rate rises with every stroke.
 */

/** Centres of the catch zone per stroke (0..1 along the bar), so no two strokes feel alike. */
const ZONE_CENTERS = [0.5, 0.64, 0.38, 0.56, 0.7, 0.42, 0.6];

export interface Zone {
  from: number;
  to: number;
}

/** The catch zone of a stroke: wider with more Kraft. */
export function catchZone(kraft: number, stroke: number): Zone {
  const width = Math.max(0.13, Math.min(0.27, 0.12 + 0.005 * kraft));
  const center = ZONE_CENTERS[stroke % ZONE_CENTERS.length];
  const from = Math.max(0, Math.min(1 - width, center - width / 2));
  return { from, to: from + width };
}

/** Seconds for one full stroke cycle (drive and recovery); the rate rises with every stroke. */
export function cycleSeconds(stroke: number): number {
  return Math.max(1.05, 1.6 - 0.08 * stroke);
}

/** Strokes per minute shown on the monitor. */
export function strokeRate(stroke: number): number {
  return Math.round(60 / cycleSeconds(stroke));
}

/**
 * Pointer position (0..1) and drive phase at time t (seconds since the stroke began): the first
 * half of the cycle is the drive (pointer moves right, seat slides back), the second the recovery.
 */
export function pointerAt(t: number, stroke: number): { pos: number; drive: boolean } {
  const cycle = cycleSeconds(stroke);
  const phase = (((t / cycle) % 1) + 1) % 1;
  return phase < 0.5 ? { pos: phase * 2, drive: true } : { pos: 2 - phase * 2, drive: false };
}

export function inZone(pos: number, zone: Zone): boolean {
  return pos >= zone.from && pos <= zone.to;
}

/** Meters of one stroke on the monitor (cosmetic): clean strokes go further, Kraft helps. */
export function strokeMeters(clean: boolean, kraft: number): number {
  return Math.round((clean ? 9 : 5) + kraft * (clean ? 0.12 : 0.05));
}

/** Split time per 500 m in seconds for the monitor (cosmetic). */
export function splitSeconds(clean: boolean, kraft: number): number {
  return Math.round((clean ? 98 : 124) + Math.max(0, 28 - kraft) * 1.2);
}

export function formatSplit(seconds: number): string {
  const m = Math.floor(seconds / 60);
  const s = Math.round(seconds % 60);
  return `${m}:${String(s).padStart(2, "0")}`;
}
