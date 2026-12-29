import { readStorage, writeStorage } from "@/lib/storage";

/** A page this young shows nothing worth keeping yet, so it may reload itself. */
const FRESH_MS = 15_000;
const RELOADED_KEY = "ruderspiel.chunkReload";

/**
 * Keeps the page in step with the service worker, which replaces the cached app right after a
 * deploy. A freshly opened page reloads into the new version by itself; a longer open one keeps
 * running, so nobody loses a half-made decision. If such a page then needs a chunk that only the
 * old version had, it reloads too (at most once a minute, in case the file is really missing).
 */
export function watchAppUpdates(): void {
  // Without a controller this is the first visit: the worker taking over is not an update.
  if (navigator.serviceWorker?.controller) {
    navigator.serviceWorker.addEventListener(
      "controllerchange",
      () => {
        if (performance.now() < FRESH_MS) window.location.reload();
      },
      { once: true },
    );
  }
  window.addEventListener("vite:preloadError", (e) => {
    if (Date.now() - Number(readStorage(RELOADED_KEY) ?? 0) < 60_000) return;
    writeStorage(RELOADED_KEY, String(Date.now()));
    e.preventDefault();
    window.location.reload();
  });
}
