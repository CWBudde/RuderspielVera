import { readStorage, writeStorage } from "@/lib/storage";

/**
 * Saved mini game progress (Korbwurf throws, ergo strokes), so that a reload can neither undo a miss nor lose a hit. There is only
 * one record; it is ignored unless `id` (game, player and phase) matches.
 */
export interface HoopsProgress {
  picked: string[];
  shots: boolean[];
}

const KEY = "ruderspiel.hoops";

export function loadHoops(id: string): HoopsProgress | null {
  const raw = readStorage(KEY);
  if (!raw) return null;
  try {
    const p = JSON.parse(raw) as Partial<HoopsProgress & { id: string }>;
    if (p.id !== id || !Array.isArray(p.picked) || !Array.isArray(p.shots)) return null;
    return { picked: p.picked, shots: p.shots };
  } catch {
    return null;
  }
}

export function saveHoops(id: string, progress: HoopsProgress): void {
  writeStorage(KEY, JSON.stringify({ id, ...progress }));
}
